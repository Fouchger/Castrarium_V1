package cardigann

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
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
	body, err := FetchDownloadPage(context.Background(), def, server.URL+"/details/1")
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
