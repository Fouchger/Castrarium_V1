package definition

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/indexers/challengesolver"
)

const publicSearchYAML = `
id: testsite
name: Test Site
description: a test site
language: en-US
type: public
links:
  - %s
caps:
  categorymappings:
    - {id: "movies", cat: Movies, desc: Movies}
search:
  paths:
    - path: /search
      inputs:
        q: "{{ .Query.Keywords }}"
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name a"
    download:
      selector: "td a.dl"
      attribute: href
    info:
      selector: "td.name a"
      attribute: href
    size:
      selector: "td.size"
    seeders:
      selector: "td.seeders"
    leechers:
      selector: "td.leechers"
    date:
      selector: "td.added"
    category:
      selector: "td.cat"
`

const searchResponseHTML = `
<html><body><table>
<tr class="torrent">
  <td class="name"><a href="/details/1">Example Movie 2024</a></td>
  <td class="size">1.5 GB</td>
  <td class="seeders">42</td>
  <td class="leechers">3</td>
  <td class="added">2024-01-15</td>
  <td class="cat">movies</td>
  <td><a class="dl" href="/download/1.torrent">DL</a></td>
</tr>
<tr class="torrent">
  <td class="name"><a href="/details/2">Another Movie 2023</a></td>
  <td class="size">750 MiB</td>
  <td class="seeders">7</td>
  <td class="leechers">1</td>
  <td class="added">2023-06-01</td>
  <td class="cat">movies</td>
  <td><a class="dl" href="/download/2.torrent">DL</a></td>
</tr>
</table></body></html>
`

func TestClient_Search_PublicNoLogin(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("unexpected request path %q", r.URL.Path)
		}
		gotQuery = r.URL.Query().Get("q")
		w.Write([]byte(searchResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(publicSearchYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "example"})
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}

	if gotQuery != "example" {
		t.Errorf("server saw q=%q, want %q", gotQuery, "example")
	}
	if len(results) != 2 {
		t.Fatalf("Search() returned %d results, want 2", len(results))
	}

	first := results[0]
	if first.Title != "Example Movie 2024" {
		t.Errorf("Title = %q, want %q", first.Title, "Example Movie 2024")
	}
	if first.DownloadURL != srv.URL+"/download/1.torrent" {
		t.Errorf("DownloadURL = %q, want %q", first.DownloadURL, srv.URL+"/download/1.torrent")
	}
	if first.InfoURL != srv.URL+"/details/1" {
		t.Errorf("InfoURL = %q, want %q", first.InfoURL, srv.URL+"/details/1")
	}
	if first.SizeBytes != int64(1.5*(1<<30)) {
		t.Errorf("SizeBytes = %d, want %d", first.SizeBytes, int64(1.5*(1<<30)))
	}
	if first.Seeders != 42 || first.Leechers != 3 {
		t.Errorf("Seeders/Leechers = %d/%d, want 42/3", first.Seeders, first.Leechers)
	}
	if len(first.Categories) != 1 || first.Categories[0] != 2000 {
		t.Errorf("Categories = %v, want [2000]", first.Categories)
	}
}

const loginYAML = `
id: privatesite
name: Private Site
description: a private test site
language: en-US
type: private
links:
  - %s
caps:
  categorymappings: []
login:
  path: /login
  method: post
  inputs:
    username: "{{ .Config.username }}"
    password: "{{ .Config.password }}"
  error:
    - selector: ".error"
  errorMessage:
    selector: ".error"
  test:
    path: /
    selector: "a.logout"
search:
  paths:
    - path: /search
      inputs:
        q: "{{ .Query.Keywords }}"
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name a"
`

func newLoginTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	const sessionCookie = "session"
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parsing login form: %v", err)
		}
		if r.FormValue("username") == "alice" && r.FormValue("password") == "correct-horse" {
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "abc123"})
			w.Write([]byte(`<html><body>welcome</body></html>`))
			return
		}
		w.Write([]byte(`<html><body><div class="error">Invalid username or password</div></body></html>`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value == "abc123" {
			w.Write([]byte(`<html><body><a class="logout" href="/logout">Logout</a></body></html>`))
			return
		}
		w.Write([]byte(`<html><body>please sign in</body></html>`))
	})
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err != nil || c.Value != "abc123" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(searchResponseHTML))
	})
	return httptest.NewServer(mux)
}

const headersAndConditionalPathYAML = `
id: headerstest
name: Headers Test
description: a test site exercising a templated path and a custom request header
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: "{{ if .Query.Keywords }}search.html{{ else }}browse.html{{ end }}"
      inputs:
        q: "{{ .Query.Keywords }}"
      headers:
        Referer: "{{ .Config.sitelink }}"
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name"
`

const headersAndConditionalPathResponseHTML = `
<html><body><table>
<tr class="torrent"><td class="name">A Result</td></tr>
</table></body></html>
`

func TestClient_Search_TemplatedPathAndHeaders(t *testing.T) {
	var gotPath, gotReferer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotReferer = r.Header.Get("Referer")
		w.Write([]byte(headersAndConditionalPathResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(headersAndConditionalPathYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	if _, err := client.Search(context.Background(), Query{Keywords: "example"}); err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if gotPath != "/search.html" {
		t.Errorf("server saw path %q, want %q (templated path with keywords present)", gotPath, "/search.html")
	}
	if gotReferer != srv.URL {
		t.Errorf("server saw Referer %q, want %q (.Config.sitelink auto-populated)", gotReferer, srv.URL)
	}

	if _, err := client.Search(context.Background(), Query{}); err != nil {
		t.Fatalf("Search() with no keywords returned error: %v", err)
	}
	if gotPath != "/browse.html" {
		t.Errorf("server saw path %q, want %q (templated path with no keywords)", gotPath, "/browse.html")
	}
}

const keywordsFiltersYAML = `
id: keywordsfilterstest
name: Keywords Filters Test
description: a test site that transforms keywords before building the request
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /search
      inputs:
        q: "{{ .Query.Keywords }}"
  keywordsfilters:
    - name: replace
      args: ["-", " "]
    - name: trim
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name"
`

func TestClient_Search_KeywordsFilters(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		w.Write([]byte(`<html><body><table></table></body></html>`))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(keywordsFiltersYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	if _, err := client.Search(context.Background(), Query{Keywords: " foo-bar-baz "}); err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if gotQuery != "foo bar baz" {
		t.Errorf("server saw q=%q, want %q (keywordsfilters should have run before the request was built)", gotQuery, "foo bar baz")
	}
}

func TestClient_Login_Success(t *testing.T) {
	srv := newLoginTestServer(t)
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(loginYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, map[string]string{"username": "alice", "password": "correct-horse"}, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	if err := client.Login(context.Background()); err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}
}

func TestClient_Login_WrongCredentials(t *testing.T) {
	srv := newLoginTestServer(t)
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(loginYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, map[string]string{"username": "alice", "password": "wrong"}, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	err = client.Login(context.Background())
	if err == nil {
		t.Fatal("Login() with wrong credentials: want an error, got nil")
	}
	loginErr, ok := err.(*ErrLoginFailed)
	if !ok {
		t.Fatalf("Login() error type = %T, want *ErrLoginFailed", err)
	}
	if loginErr.Reason != "Invalid username or password" {
		t.Errorf("ErrLoginFailed.Reason = %q, want %q", loginErr.Reason, "Invalid username or password")
	}
}

func TestClient_Search_RequiresLoginFirst(t *testing.T) {
	srv := newLoginTestServer(t)
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(loginYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, map[string]string{"username": "alice", "password": "correct-horse"}, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	// Searching before logging in must fail -- the server returns 403 with no session cookie set.
	if _, err := client.Search(context.Background(), Query{Keywords: "example"}); err == nil {
		t.Fatal("Search() before Login(): want an error, got nil")
	}

	if err := client.Login(context.Background()); err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "example"})
	if err != nil {
		t.Fatalf("Search() after Login() returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Search() after Login() returned %d results, want 2 (cookie jar should carry the session)", len(results))
	}
}

func renderFixture(tmpl, url string) string {
	return strings.ReplaceAll(tmpl, "%s", url)
}

// crossRefYAML mirrors the real pattern found translating 1337x.yml (#239/#246): "title" isn't
// extracted directly, it's built from two other fields (title_optional, a value-only-present-
// sometimes helper field; title_default, always present) via a Text template with a fallback, and
// then has its own filter chain applied on top of whichever one won.
const crossRefYAML = `
id: crossref
name: Cross-Reference Test
description: a test site for cross-referencing Text fields
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /search
  rows:
    selector: "tr.torrent"
  fields:
    title_optional:
      selector: "td.name a.full-title"
      optional: true
    title_default:
      selector: "td.name a.short-title"
    title:
      text: "{{ if .Result.title_optional }}{{ .Result.title_optional }}{{ else }}{{ .Result.title_default }}{{ end }}"
      filters:
        - name: replace
          args: ["_", " "]
`

const crossRefResponseHTML = `
<html><body><table>
<tr class="torrent">
  <td class="name">
    <a class="short-title" href="/d/1">Short_Title_1</a>
  </td>
</tr>
<tr class="torrent">
  <td class="name">
    <a class="short-title" href="/d/2">Short_Title_2</a>
    <a class="full-title" href="/d/2">Full_Title_Two_Unabridged</a>
  </td>
</tr>
</table></body></html>
`

func TestClient_Search_CrossReferencingTextField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(crossRefResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(crossRefYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "x"})
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Search() returned %d results, want 2", len(results))
	}
	// Row 1 has no title_optional, so title falls back to title_default.
	if results[0].Title != "Short Title 1" {
		t.Errorf("results[0].Title = %q, want %q", results[0].Title, "Short Title 1")
	}
	// Row 2 has title_optional, which wins over title_default.
	if results[1].Title != "Full Title Two Unabridged" {
		t.Errorf("results[1].Title = %q, want %q", results[1].Title, "Full Title Two Unabridged")
	}
}

// defaultAfterEmptyFilterYAML is a regression test for a real bug found live against
// limetorrents.fun (#239): its category field's regexp filter simply doesn't match the site's
// current markup at all, reducing the value to "" -- Default is supposed to cover exactly this,
// not just "the selector itself matched nothing," which is all it originally did.
const defaultAfterEmptyFilterYAML = `
id: defaultaftertest
name: Default After Empty Filter Test
description: a test site whose category regex never matches, exercising the Default fallback
language: en-US
type: public
links:
  - %s
caps:
  categorymappings:
    - {id: "fallback-category", cat: Other, desc: "Other"}
search:
  paths:
    - path: /search
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name"
    category:
      selector: "td.name"
      optional: true
      default: "fallback-category"
      filters:
        - name: regexp
          args: "this pattern will never match anything in the cell"
`

const defaultAfterEmptyFilterResponseHTML = `
<html><body><table>
<tr class="torrent"><td class="name">Some Result</td></tr>
</table></body></html>
`

func TestClient_Search_DefaultAppliesAfterFilterProducesEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(defaultAfterEmptyFilterResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(defaultAfterEmptyFilterYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "x"})
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Search() returned %d results, want 1", len(results))
	}
	if len(results[0].Categories) != 1 || results[0].Categories[0] != 0 {
		t.Errorf("Categories = %v, want [0] (Other, via the Default fallback)", results[0].Categories)
	}
}

const rowsAfterYAML = `
id: rowsaftertest
name: Rows After Test
description: a test site whose row selector also matches a leading header row
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /search
  rows:
    selector: "dl.results > dt"
    after: 1
  fields:
    title:
      selector: a
`

const rowsAfterResponseHTML = `
<html><body>
<dl class="results">
  <dt>Header (not a real result)</dt>
  <dt><a href="/1">Real Result 1</a></dt>
  <dt><a href="/2">Real Result 2</a></dt>
</dl>
</body></html>
`

// malformedRowYAML is a regression test for a real bug found live against tokyotosho.info
// (#239): its row selector legitimately matches two <tr> elements per actual result (a rowspan
// splits the title/category cell from a stats-continuation row with neither) -- the second kind
// has no title at all, by the site's own design, not by mistake. The original implementation
// treated any row's missing required field as a fatal error for the *entire* search; the fix is
// to skip just that one row and keep the rest.
const malformedRowYAML = `
id: malformedrowtest
name: Malformed Row Test
description: a test site whose row selector also matches stats-only continuation rows
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /search
  rows:
    selector: "tr.entry"
  fields:
    title:
      selector: "td.title"
`

const malformedRowResponseHTML = `
<html><body><table>
<tr class="entry"><td class="title">Real Result 1</td></tr>
<tr class="entry"><td class="stats">no title here, same as tokyotosho's continuation row</td></tr>
<tr class="entry"><td class="title">Real Result 2</td></tr>
</table></body></html>
`

func TestClient_Search_SkipsRowsMissingRequiredField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(malformedRowResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(malformedRowYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "x"})
	if err != nil {
		t.Fatalf("Search() returned error: %v (a bad row should be skipped, not fail the search)", err)
	}
	if len(results) != 2 {
		t.Fatalf("Search() returned %d results, want 2 (the title-less row skipped)", len(results))
	}
	if results[0].Title != "Real Result 1" || results[1].Title != "Real Result 2" {
		t.Errorf("results = %+v, want the two real rows, continuation row excluded", results)
	}
}

func TestClient_Search_RowsAfterSkipsLeadingMatches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(rowsAfterResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(rowsAfterYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "x"})
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Search() returned %d results, want 2 (header row skipped)", len(results))
	}
	if results[0].Title != "Real Result 1" || results[1].Title != "Real Result 2" {
		t.Errorf("results = %+v, want the two real rows in order, header excluded", results)
	}
}

const templatedSelectorYAML = `
id: templatedselectortest
name: Templated Selector Test
description: a test site whose seeders column index depends on whether keywords were given
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /search
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name"
    seeders:
      selector: "{{ if .Query.Keywords }}td.seeders-search{{ else }}td.seeders-browse{{ end }}"
`

const templatedSelectorResponseHTML = `
<html><body><table>
<tr class="torrent">
  <td class="name">A Result</td>
  <td class="seeders-search">42</td>
  <td class="seeders-browse">7</td>
</tr>
</table></body></html>
`

func TestClient_Search_TemplatedFieldSelector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(templatedSelectorResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(templatedSelectorYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	withKeywords, err := client.Search(context.Background(), Query{Keywords: "example"})
	if err != nil {
		t.Fatalf("Search() with keywords returned error: %v", err)
	}
	if len(withKeywords) != 1 || withKeywords[0].Seeders != 42 {
		t.Errorf("Search() with keywords = %+v, want Seeders=42 (the search-mode column)", withKeywords)
	}

	withoutKeywords, err := client.Search(context.Background(), Query{})
	if err != nil {
		t.Fatalf("Search() with no keywords returned error: %v", err)
	}
	if len(withoutKeywords) != 1 || withoutKeywords[0].Seeders != 7 {
		t.Errorf("Search() with no keywords = %+v, want Seeders=7 (the browse-mode column)", withoutKeywords)
	}
}

const andMatchYAML = `
id: andmatchtest
name: Andmatch Test
description: a test site with no server-side search, filtered client-side
language: en-US
type: public
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /browse
  rows:
    selector: "tr.torrent"
    filters:
      - name: andmatch
  fields:
    title:
      selector: "td.name"
`

const andMatchResponseHTML = `
<html><body><table>
<tr class="torrent"><td class="name">Ubuntu Linux 24.04 Desktop</td></tr>
<tr class="torrent"><td class="name">Debian Linux 12 Server</td></tr>
<tr class="torrent"><td class="name">Fedora Workstation 40</td></tr>
</table></body></html>
`

func TestClient_Search_AndMatchFiltersRowsByKeyword(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The server ignores the query entirely -- it always returns the same unfiltered listing,
		// exactly the real-world case andmatch exists for.
		w.Write([]byte(andMatchResponseHTML))
	}))
	defer srv.Close()

	def, err := Load(strings.NewReader(renderFixture(andMatchYAML, srv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	results, err := client.Search(context.Background(), Query{Keywords: "linux"})
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Search() with keywords=\"linux\" returned %d results, want 2 (Ubuntu + Debian, not Fedora)", len(results))
	}

	all, err := client.Search(context.Background(), Query{Keywords: ""})
	if err != nil {
		t.Fatalf("Search() with no keywords returned error: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("Search() with no keywords returned %d results, want 3 (no filtering applied)", len(all))
	}
}

// cloudflareBypassYAML is a minimal site flagged Definition.CloudflareBypass, used to test that
// Client routes through a configured challenge solver instead of its own http.Client (#238).
const cloudflareBypassYAML = `
id: cfbypasstest
name: Cloudflare Bypass Test
description: a test site that requires a challenge solver
language: en-US
type: public
cloudflareBypass: true
links:
  - %s
caps:
  categorymappings: []
search:
  paths:
    - path: /search
  rows:
    selector: "div.row"
  fields:
    title:
      selector: ".title"
`

func TestClient_Search_RequiresChallengeSolverWhenFlaggedButNotConfigured(t *testing.T) {
	def, err := Load(strings.NewReader(renderFixture(cloudflareBypassYAML, "https://example.invalid")))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}

	_, err = client.Search(context.Background(), Query{Keywords: "x"})
	if err == nil {
		t.Fatal("Search() returned no error, want ErrChallengeSolverRequired")
	}
	if !strings.Contains(err.Error(), "requires a Cloudflare challenge solver") {
		t.Errorf("error = %v, want a clear challenge-solver-required message", err)
	}
}

func TestClient_Search_RoutesThroughChallengeSolverWhenConfigured(t *testing.T) {
	solverSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Cmd string `json:"cmd"`
			URL string `json:"url"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.Cmd != "request.get" || !strings.Contains(req.URL, "/search") {
			t.Errorf("solver received cmd=%q url=%q, want request.get for /search", req.Cmd, req.URL)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "ok",
			"solution": map[string]interface{}{
				"url":    req.URL,
				"status": 200,
				"response": `<html><body>
					<div class="row"><span class="title">Solved Result</span></div>
				</body></html>`,
				"cookies": []map[string]string{{"name": "cf_clearance", "value": "abc"}},
			},
		})
	}))
	defer solverSrv.Close()

	// siteSrv never needs to actually be reached by Search (the whole point is the request goes
	// through the solver instead) -- only its URL is used as the definition's own base link.
	siteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("site received a direct request %s %s; want it routed through the solver instead", r.Method, r.URL)
	}))
	defer siteSrv.Close()

	def, err := Load(strings.NewReader(renderFixture(cloudflareBypassYAML, siteSrv.URL)))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	client, err := NewClient(def, nil, "")
	if err != nil {
		t.Fatalf("NewClient() returned error: %v", err)
	}
	client.SetChallengeSolver(challengesolver.NewClient(solverSrv.URL, nil))

	results, err := client.Search(context.Background(), Query{Keywords: "x"})
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if len(results) != 1 || results[0].Title != "Solved Result" {
		t.Fatalf("results = %+v, want one result titled \"Solved Result\"", results)
	}
}
