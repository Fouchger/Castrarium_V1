package cardigann

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/text/encoding/htmlindex"
)

const fixtureHTML = `
<html><body><table>
<tr class="header"><td>Name</td></tr>
<tr>
  <td><a href="/torrent/123/some-movie">Some.Movie.2024.1080p</a></td>
  <td class="seeds">42</td>
  <td class="leechers">7</td>
  <td class="size">1.4 GB</td>
</tr>
<tr>
  <td><a href="/torrent/456/another-show">Another.Show.S01E01</a></td>
  <td class="seeds">10</td>
  <td class="leechers">2</td>
  <td class="size">350 MB</td>
</tr>
</table></body></html>`

func testDefinition(baseURL string) *Definition {
	return &Definition{
		ID:    "testsite",
		Links: []string{baseURL},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "search/{{ .Keywords }}/"}},
			Rows:  RowsBlock{Selector: "tr:has(a[href^=\"/torrent/\"])"},
			Fields: map[string]Field{
				"title": {
					Selector: "a",
				},
				"details": {
					Selector:  "a",
					Attribute: "href",
				},
				"seeders": {
					Selector: "td.seeds",
				},
				"leechers": {
					Selector: "td.leechers",
				},
				"size": {
					Selector: "td.size",
				},
				"download": {
					Text: "{{ .Result.details }}",
					Filters: []Filter{
						{Name: "prepend", Args: []string{"magnet-stub:"}},
					},
				},
			},
		},
	}
}

func TestSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fixtureHTML))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	results, err := Search(context.Background(), def, Query{Keywords: "test"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(results), results)
	}

	first := results[0]
	if first.Title != "Some.Movie.2024.1080p" {
		t.Errorf("title = %q", first.Title)
	}
	if first.Details != "/torrent/123/some-movie" {
		t.Errorf("details = %q", first.Details)
	}
	if first.Download != "magnet-stub:/torrent/123/some-movie" {
		t.Errorf("download = %q", first.Download)
	}
	if first.Seeders != 42 {
		t.Errorf("seeders = %d", first.Seeders)
	}
	if first.Leechers != 7 {
		t.Errorf("leechers = %d", first.Leechers)
	}
	if first.Size != "1.4 GB" {
		t.Errorf("size = %q", first.Size)
	}
}

func TestSearchMissingRequiredFieldFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body><table><tr><td><a href="/torrent/1/x">X</a></td></tr></table></body></html>`))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Search.Rows.Selector = "tr"
	if _, err := Search(context.Background(), def, Query{Keywords: "x"}, nil, server.Client()); err == nil {
		t.Fatal("expected error for missing required field (seeders has no match), got nil")
	}
}

// An optional field with no match falls back to Default rather than an
// empty string -- Jackett's own `default:` key, used throughout this
// catalog for a field (seeders, size, ...) a site sometimes omits.
func TestSearchOptionalFieldUsesDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body><table><tr><td><a href="/torrent/1/x">X</a></td></tr></table></body></html>`))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Search.Rows.Selector = "tr"
	def.Search.Fields["seeders"] = Field{Selector: "td.seeds", Optional: true, Default: "0"}
	def.Search.Fields["leechers"] = Field{Selector: "td.leechers", Optional: true, Default: "0"}
	def.Search.Fields["size"] = Field{Selector: "td.size", Optional: true, Default: "0 B"}

	results, err := Search(context.Background(), def, Query{Keywords: "x"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Seeders != 0 || results[0].Leechers != 0 || results[0].Size != "0 B" {
		t.Errorf("unexpected result: %+v", results[0])
	}
}

// A public tracker (no login block at all) can still need a fixed header
// on its search request -- an anti-scraping Referer/X-Requested-With
// check, typically (#435). Unlike a private tracker's Login.Headers (see
// TestLoginViaAPIKeyHeader in login_test.go), there's no Login call to
// apply it, so Search itself has to.
func TestSearchAppliesSearchHeadersWithNoLogin(t *testing.T) {
	var gotReferer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReferer = r.Header.Get("Referer")
		w.Write([]byte(fixtureHTML))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Search.Headers = map[string][]string{
		"Referer": {server.URL + "/"},
	}
	results, err := Search(context.Background(), def, Query{Keywords: "test"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if gotReferer != server.URL+"/" {
		t.Errorf("Referer header = %q, want %q", gotReferer, server.URL+"/")
	}
}

// A field's own text: template can reference .Config, not just .Result --
// a tracker whose download link embeds the user's own passkey/API key
// directly in a field, rather than in the search path (#432).
func TestSearchFieldTextTemplateCanReferenceConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fixtureHTML))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Search.Fields["download"] = Field{Text: "{{ .Result.details }}?passkey={{ .Config.passkey }}"}

	results, err := Search(context.Background(), def, Query{Keywords: "test"}, map[string]string{"passkey": "abc123"}, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, r := range results {
		if !strings.HasSuffix(r.Download, "?passkey=abc123") {
			t.Errorf("Download = %q, want suffix ?passkey=abc123", r.Download)
		}
	}
}

// A tracker's search results page sometimes carries no direct download
// link at all, only a details-page one -- the real link only appears on
// that second page (#433). ResolveDownload re-runs a second selector pass
// against that already-fetched details document.
func TestResolveDownload(t *testing.T) {
	def := &Definition{
		ID: "testsite",
		Download: &DownloadBlock{
			Selectors: []DownloadSelector{
				{Selector: `a[href^="magnet:?xt="]`, Attribute: "href"},
			},
		},
	}
	html := `<html><body><a class="other" href="/other">other</a><a href="magnet:?xt=urn:btih:ABC123">magnet</a></body></html>`
	got, err := ResolveDownload(def, html)
	if err != nil {
		t.Fatalf("ResolveDownload: %v", err)
	}
	if got != "magnet:?xt=urn:btih:ABC123" {
		t.Errorf("ResolveDownload = %q, want the magnet link", got)
	}
}

// The first selector that finds nothing is skipped in favor of the next
// one -- Jackett's own fallback chain for a details page whose markup
// varies (e.g. a magnet link some rows lack, a script tag otherwise).
func TestResolveDownloadFallsThroughSelectors(t *testing.T) {
	def := &Definition{
		ID: "testsite",
		Download: &DownloadBlock{
			Selectors: []DownloadSelector{
				{Selector: `a[href^="magnet:?xt="]`, Attribute: "href"},
				{Selector: `a.torrent`, Attribute: "href"},
			},
		},
	}
	html := `<html><body><a class="torrent" href="/dl/123.torrent">download</a></body></html>`
	got, err := ResolveDownload(def, html)
	if err != nil {
		t.Fatalf("ResolveDownload: %v", err)
	}
	if got != "/dl/123.torrent" {
		t.Errorf("ResolveDownload = %q, want /dl/123.torrent", got)
	}
}

func TestResolveDownloadNoMatchFails(t *testing.T) {
	def := &Definition{
		ID:       "testsite",
		Download: &DownloadBlock{Selectors: []DownloadSelector{{Selector: "a.nonexistent", Attribute: "href"}}},
	}
	if _, err := ResolveDownload(def, "<html><body></body></html>"); err == nil {
		t.Fatal("expected an error when no selector matches, got nil")
	}
}

func TestFetchDownloadPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><body>details page</body></html>"))
	}))
	defer server.Close()

	def := &Definition{ID: "testsite"}
	body, err := FetchDownloadPage(context.Background(), def, server.URL+"/details/1", nil)
	if err != nil {
		t.Fatalf("FetchDownloadPage: %v", err)
	}
	if !strings.Contains(string(body), "details page") {
		t.Errorf("unexpected body: %s", body)
	}
}

// search.inputs (#434) are appended as query parameters for a plain GET
// search -- a tracker whose query needs more than one field (a sort
// toggle, a category filter) alongside the templated path itself.
func TestBuildSearchURLAppliesGETInputs(t *testing.T) {
	def := &Definition{
		ID:    "testsite",
		Links: []string{"https://example.invalid/"},
		Search: SearchBlock{
			Paths:  []SearchPath{{Path: "browse.php"}},
			Inputs: map[string]string{"s": "{{ .Keywords }}", "sort": "{{ .Config.sort }}"},
		},
	}
	got, err := BuildSearchURL(def, Query{Keywords: "a movie"}, map[string]string{"sort": "seeders"})
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse result: %v", err)
	}
	if u.Query().Get("s") != "a movie" || u.Query().Get("sort") != "seeders" {
		t.Errorf("BuildSearchURL = %q, want s=a movie and sort=seeders", got)
	}
}

// A search path with `method: post` (#434) sends search.inputs as a
// form-encoded POST body instead of a query string, and the URL itself
// carries none of them.
func TestSearchSendsInputsAsPostBody(t *testing.T) {
	var gotMethod, gotContentType, gotBody, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotQuery = r.URL.RawQuery
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Write([]byte(fixtureHTML))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Search.Paths[0] = SearchPath{Path: "search/", Method: "post"}
	def.Search.Inputs = map[string]string{"nm": "{{ .Keywords }}"}

	results, err := Search(context.Background(), def, Query{Keywords: "a movie"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotContentType != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", gotContentType)
	}
	if gotQuery != "" {
		t.Errorf("expected no query string, got %q", gotQuery)
	}
	form, err := url.ParseQuery(gotBody)
	if err != nil {
		t.Fatalf("parse posted body: %v", err)
	}
	if form.Get("nm") != "a movie" {
		t.Errorf("posted nm = %q, want \"a movie\"", form.Get("nm"))
	}
}

// A row with no direct download/magnet link at all, only a raw infohash
// (#437), gets a magnet URI synthesized from it -- Jackett's own
// fallback, used by several DHT-crawler-style public indexers.
func TestSearchSynthesizesMagnetFromInfohash(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body><table>
			<tr><td><a href="/x/1">Some Movie</a></td><td class="hash">ABCDEF0123456789ABCDEF0123456789ABCDEF01</td></tr>
		</table></body></html>`))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Search.Rows.Selector = "tr"
	delete(def.Search.Fields, "download")
	delete(def.Search.Fields, "seeders")
	delete(def.Search.Fields, "leechers")
	delete(def.Search.Fields, "size")
	def.Search.Fields["infohash"] = Field{Selector: "td.hash"}

	results, err := Search(context.Background(), def, Query{Keywords: "x"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	want := "magnet:?xt=urn:btih:ABCDEF0123456789ABCDEF0123456789ABCDEF01&dn=Some+Movie"
	if results[0].Download != want {
		t.Errorf("Download = %q, want %q", results[0].Download, want)
	}
}

// A row that DOES carry its own direct download/magnet link keeps it --
// infohash synthesis is only a fallback for when there's nothing else.
func TestSearchKeepsDirectDownloadOverInfohash(t *testing.T) {
	got := resultFromValues(map[string]string{
		"title":    "Some Movie",
		"download": "magnet:?xt=urn:btih:REALHASH",
		"infohash": "DEADBEEF",
	})
	if got.Download != "magnet:?xt=urn:btih:REALHASH" {
		t.Errorf("Download = %q, want the direct link kept", got.Download)
	}
}

// A login-gated indexer that also sits behind Cloudflare (#438) needs the
// challenge-solve cookies and the login-set session cookie to end up on
// the same client -- this proves SearchWithLoginViaCfsolver does that,
// against a fake cfsolver-py sidecar and a fake tracker that each demand
// their own cookie be present before letting the request through.
func TestSearchWithLoginViaCfsolver(t *testing.T) {
	var siteURL string

	mux := http.NewServeMux()
	mux.HandleFunc("/login.php", func(w http.ResponseWriter, r *http.Request) {
		clearance, _ := r.Cookie("cf_clearance")
		if clearance == nil || clearance.Value != "solved-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet {
			w.Write([]byte(`<html><body><form action="/login.php" method="post">
				<input type="text" name="username">
				<input type="password" name="password">
			</form></body></html>`))
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("username") != "gooduser" || r.FormValue("password") != "goodpass" {
			w.Write([]byte(`<html><body><form><p class="error">denied</p></form></body></html>`))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "valid"})
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/search.php", func(w http.ResponseWriter, r *http.Request) {
		clearance, _ := r.Cookie("cf_clearance")
		session, _ := r.Cookie("session")
		if clearance == nil || clearance.Value != "solved-token" || session == nil || session.Value != "valid" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`<html><body><table><tr><td><a href="/x/1">Some Movie</a></td></tr></table></body></html>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	siteURL = server.URL

	fakeSolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","solution":{"url":"` + siteURL + `","status":200,"response":"","cookies":[{"name":"cf_clearance","value":"solved-token","domain":"","path":"/"}],"userAgent":"TestBrowser/1.0"}}`))
	}))
	defer fakeSolver.Close()

	t.Setenv("CFSOLVER_URL", fakeSolver.URL)

	def := &Definition{
		ID:    "testcfsolverlogin",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:   "login.php",
			Method: "form",
			Form:   "form",
			Inputs: map[string]string{
				"username": "{{ .Config.username }}",
				"password": "{{ .Config.password }}",
			},
			Error: []LoginError{{Selector: "p.error"}},
		},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "search.php"}},
			Rows:  RowsBlock{Selector: "tr"},
			Fields: map[string]Field{
				"title":   {Selector: "a"},
				"details": {Selector: "a", Attribute: "href"},
			},
		},
	}

	results, err := SearchWithLoginViaCfsolver(context.Background(), def, Query{Keywords: "x"}, map[string]string{"username": "gooduser", "password": "goodpass"}, nil)
	if err != nil {
		t.Fatalf("SearchWithLoginViaCfsolver: %v", err)
	}
	if len(results) != 1 || results[0].Title != "Some Movie" {
		t.Fatalf("expected 1 result titled %q, got %+v", "Some Movie", results)
	}
}

// A site that declares a non-UTF8 encoding (#441) has its response body
// transcoded to UTF-8 before parsing, rather than coming through as
// mojibake.
func TestSearchTranscodesNonUTF8Encoding(t *testing.T) {
	const title = "Фильм" // "Film" in Russian, deliberately non-ASCII
	win1251, err := htmlindex.Get("windows-1251")
	if err != nil {
		t.Fatalf("htmlindex.Get: %v", err)
	}
	encodedTitle, err := win1251.NewEncoder().String(title)
	if err != nil {
		t.Fatalf("encode title: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body><table><tr><td><a href="/x/1">` + encodedTitle + `</a></td></tr></table></body></html>`))
	}))
	defer server.Close()

	def := testDefinition(server.URL)
	def.Encoding = "windows-1251"
	def.Search.Rows.Selector = "tr"
	delete(def.Search.Fields, "seeders")
	delete(def.Search.Fields, "leechers")
	delete(def.Search.Fields, "size")
	delete(def.Search.Fields, "download")

	results, err := Search(context.Background(), def, Query{Keywords: "x"}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 || results[0].Title != title {
		t.Fatalf("Title = %q, want %q (got %+v)", results[0].Title, title, results)
	}
}

// rows.multiple (#442, yts.yml) fans a single JSON row out into one
// Result per item of a nested array attribute, each still able to read a
// field that only exists on the outer row via a `..`-prefixed selector
// (Jackett's own parent-selector syntax).
func TestParseJSONResultsRowsMultipleWithParentSelector(t *testing.T) {
	def := &Definition{
		ID: "test",
		Search: SearchBlock{
			Rows: RowsBlock{Selector: "movies", Attribute: "torrents", Multiple: true},
			Fields: map[string]Field{
				"title":   {Selector: "..title"},
				"details": {Selector: "..url"},
				"download": {
					Selector: "url",
				},
			},
		},
	}
	body := `{"movies":[{"title":"Some Movie","url":"https://x/movie","torrents":[
		{"quality":"720p","url":"https://x/t1"},
		{"quality":"1080p","url":"https://x/t2"}
	]}]}`
	results, err := ParseJSONResults(def, []byte(body), nil)
	if err != nil {
		t.Fatalf("ParseJSONResults: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(results), results)
	}
	for _, r := range results {
		if r.Title != "Some Movie" || r.Details != "https://x/movie" {
			t.Errorf("parent-selector fields not inherited: %+v", r)
		}
	}
	if results[0].Download != "https://x/t1" || results[1].Download != "https://x/t2" {
		t.Errorf("row-level fields not per-item: %+v", results)
	}
}

func TestParentSelectorOutsideMultipleExpansionFails(t *testing.T) {
	def := &Definition{
		ID: "test",
		Search: SearchBlock{
			Rows:   RowsBlock{Selector: "rows"},
			Fields: map[string]Field{"title": {Selector: "..title"}},
		},
	}
	_, err := ParseJSONResults(def, []byte(`{"rows":[{"a":1}]}`), nil)
	if err == nil {
		t.Fatal("expected an error using a parent-selector with no parent row")
	}
}

func TestApplyCase(t *testing.T) {
	cases := map[string]string{"720p": "45", "1080p": "44", "*": "0"}
	if got := applyCase("1080p", cases); got != "44" {
		t.Errorf("applyCase(1080p) = %q, want 44", got)
	}
	if got := applyCase("4k", cases); got != "0" {
		t.Errorf("applyCase(4k) = %q, want fallback 0", got)
	}
	if got := applyCase("x", nil); got != "x" {
		t.Errorf("applyCase with no case table should pass through, got %q", got)
	}
}

// search.inputs' "$raw" key (#442, opensharing.yml) is appended to the
// query string unescaped, rather than URL-encoded as one key=value pair
// -- the only way to repeat a key, here built with a `{{ range
// .Categories }}` loop over the caller's selected categories.
func TestBuildSearchURLAppliesRawInput(t *testing.T) {
	def := &Definition{
		ID:    "test",
		Links: []string{"https://example.com"},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "search.php"}},
			Inputs: map[string]string{
				"keywords": "{{ .Keywords }}",
				"$raw":     "{{ range .Categories }}&fid[]={{.}}{{end}}",
			},
		},
	}
	u, err := BuildSearchURL(def, Query{Keywords: "x", Categories: []int{3, 18}}, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("parse %q: %v", u, err)
	}
	if got := parsed.Query()["fid[]"]; len(got) != 2 || got[0] != "3" || got[1] != "18" {
		t.Errorf("fid[] = %v, want [3 18] (full query: %q)", got, parsed.RawQuery)
	}
	if parsed.Query().Get("keywords") != "x" {
		t.Errorf("keywords = %q, want x", parsed.Query().Get("keywords"))
	}
}

func TestSearchSendsRawInputInPostBody(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotQuery = string(body)
		w.Write([]byte("<html><body></body></html>"))
	}))
	defer server.Close()

	def := &Definition{
		ID:    "test",
		Links: []string{server.URL},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "search.php", Method: "post"}},
			Inputs: map[string]string{
				"nm":   "{{ .Keywords }}",
				"$raw": "{{ range .Categories }}&c[]={{.}}{{end}}",
			},
			Rows: RowsBlock{Selector: "tr"},
		},
	}
	_, err := Search(context.Background(), def, Query{Keywords: "x", Categories: []int{5}}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	form, err := url.ParseQuery(gotQuery)
	if err != nil {
		t.Fatalf("parse posted body %q: %v", gotQuery, err)
	}
	if form.Get("c[]") != "5" {
		t.Errorf("posted c[] = %q, want 5 (body: %q)", form.Get("c[]"), gotQuery)
	}
}

// #531: a field's own Default fills in config only when the caller's own
// config has nothing (not even "") for that name; a plain text field with
// no Default at all is left alone, same as before DefaultedConfig existed.
func TestDefaultedConfig(t *testing.T) {
	def := &Definition{Settings: []SettingField{
		{Name: "sort", Default: "seeders"},
		{Name: "order", Default: "desc"},
		{Name: "username"},
	}}
	got := DefaultedConfig(def, map[string]string{"sort": "size", "username": "bob"})
	want := map[string]string{"sort": "size", "order": "desc", "username": "bob"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("got[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestDecodeBodyLeavesUTF8Untouched(t *testing.T) {
	def := &Definition{ID: "test"}
	body := []byte("plain utf-8 text")
	got, err := decodeBody(def, body)
	if err != nil {
		t.Fatalf("decodeBody: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("decodeBody changed a UTF-8/unset-encoding body")
	}
}
