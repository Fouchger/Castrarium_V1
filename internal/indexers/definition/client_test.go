package definition

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
    - {id: "movies", cat: 2000, desc: Movies}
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
