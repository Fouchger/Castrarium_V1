package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const loginPageHTML = `
<html><body>
<form name="login-form" action="/user/account/login/" method="post">
  <input type="text" name="username">
  <input type="password" name="password">
</form>
</body></html>`

const loggedInHomeHTML = `
<html><body>
<a href="/user/account/logout">Logout</a>
</body></html>`

const loginFailedHTML = `
<html><body>
<form name="login-form" action="/user/account/login/" method="post">
  <p class="text-danger">Invalid username or password</p>
</form>
</body></html>`

const jsonRowsFixture = `{
  "numFound": 2,
  "torrentList": [
    {"fid": "123", "filename": "some.movie.torrent", "name": "Some.Movie.2024.1080p", "size": 1500000000, "seeders": 12, "leechers": 3, "addedTimestamp": "2024-05-01 12:00:00"},
    {"fid": "456", "filename": "another.show.torrent", "name": "Another.Show.S01E01", "size": 400000000, "seeders": 4, "leechers": 1, "addedTimestamp": "2024-05-02 08:30:00"}
  ]
}`

func jsonTestDefinition(baseURL string) *Definition {
	return &Definition{
		ID:    "testjsonsite",
		Links: []string{baseURL},
		Login: &LoginBlock{
			Path:   "user/account/login/",
			Method: "form",
			Form:   `form[name="login-form"]`,
			Inputs: map[string]string{
				"username": "{{ .Config.username }}",
				"password": "{{ .Config.password }}",
			},
			Error: []LoginError{
				{Selector: "p.text-danger"},
			},
			Test: &LoginTest{
				Path:     "/",
				Selector: `a[href="/user/account/logout"]`,
			},
		},
		Search: SearchBlock{
			Paths: []SearchPath{{
				Path:     "torrents/browse/list/query/{{ .Keywords }}/",
				Response: &ResponseBlock{Type: "json"},
			}},
			Rows: RowsBlock{Selector: "torrentList"},
			Fields: map[string]Field{
				"title":    {Selector: "name"},
				"_id":      {Selector: "fid"},
				"_file":    {Selector: "filename"},
				"details":  {Text: "/torrent/{{ .Result._id }}"},
				"download": {Text: "/download/{{ .Result._id }}/{{ .Result._file }}"},
				"size":     {Selector: "size"},
				"seeders":  {Selector: "seeders"},
				"leechers": {Selector: "leechers"},
				"date":     {Selector: "addedTimestamp"},
			},
		},
	}
}

// loginTestServer simulates a private tracker: GET the login page, POST
// credentials, and gate /torrents and / behind a session cookie set only
// on a successful login POST with username=gooduser&password=goodpass.
func loginTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	const sessionCookie = "tlsession"
	mux := http.NewServeMux()
	mux.HandleFunc("/user/account/login/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(loginPageHTML))
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("username") == "gooduser" && r.FormValue("password") == "goodpass" {
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "valid", Path: "/"})
			w.Write([]byte(`ok`))
			return
		}
		w.Write([]byte(loginFailedHTML))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value == "valid" {
			w.Write([]byte(loggedInHomeHTML))
			return
		}
		w.Write([]byte(`<html><body>not logged in</body></html>`))
	})
	mux.HandleFunc("/torrents/browse/list/query/", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err != nil || c.Value != "valid" {
			http.Error(w, "not logged in", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(jsonRowsFixture))
	})
	return httptest.NewServer(mux)
}

func TestLoginSucceeds(t *testing.T) {
	server := loginTestServer(t)
	defer server.Close()

	def := jsonTestDefinition(server.URL)
	client, err := NewSessionClient()
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"username": "gooduser", "password": "goodpass"}); err != nil {
		t.Fatalf("Login: %v", err)
	}
}

func TestLoginFailsWithWrongCredentials(t *testing.T) {
	server := loginTestServer(t)
	defer server.Close()

	def := jsonTestDefinition(server.URL)
	client, err := NewSessionClient()
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	err = Login(context.Background(), def, client, map[string]string{"username": "gooduser", "password": "wrongpass"})
	if err == nil {
		t.Fatal("expected login error for wrong password, got nil")
	}
	if !strings.Contains(err.Error(), "Invalid username or password") {
		t.Errorf("error = %v, want it to contain the site's own message", err)
	}
}

func TestSearchWithLoginEndToEnd(t *testing.T) {
	server := loginTestServer(t)
	defer server.Close()

	def := jsonTestDefinition(server.URL)
	results, err := SearchWithLogin(context.Background(), def, Query{Keywords: "test"}, map[string]string{"username": "gooduser", "password": "goodpass"}, nil)
	if err != nil {
		t.Fatalf("SearchWithLogin: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(results), results)
	}
	first := results[0]
	if first.Title != "Some.Movie.2024.1080p" {
		t.Errorf("title = %q", first.Title)
	}
	if first.Details != "/torrent/123" {
		t.Errorf("details = %q", first.Details)
	}
	if first.Download != "/download/123/some.movie.torrent" {
		t.Errorf("download = %q", first.Download)
	}
	if first.Size != "1500000000" {
		t.Errorf("size = %q", first.Size)
	}
	if first.Seeders != 12 {
		t.Errorf("seeders = %d", first.Seeders)
	}
	if first.Leechers != 3 {
		t.Errorf("leechers = %d", first.Leechers)
	}
}

func TestSearchWithLoginFailsWithoutCredentials(t *testing.T) {
	server := loginTestServer(t)
	defer server.Close()

	def := jsonTestDefinition(server.URL)
	if _, err := SearchWithLogin(context.Background(), def, Query{Keywords: "test"}, map[string]string{"username": "nope", "password": "nope"}, nil); err == nil {
		t.Fatal("expected error for bad credentials, got nil")
	}
}

func TestParseJSONResults(t *testing.T) {
	def := jsonTestDefinition("https://example.invalid")
	results, err := ParseJSONResults(def, []byte(jsonRowsFixture))
	if err != nil {
		t.Fatalf("ParseJSONResults: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[1].Title != "Another.Show.S01E01" {
		t.Errorf("results[1].Title = %q", results[1].Title)
	}
	if results[1].Seeders != 4 || results[1].Leechers != 1 {
		t.Errorf("results[1] seeders/leechers = %d/%d", results[1].Seeders, results[1].Leechers)
	}
}

func TestFetchAuthenticated(t *testing.T) {
	const fileBody = "d8:announce..." // stand-in for real .torrent bytes
	server := loginTestServer(t)
	mux, ok := server.Config.Handler.(*http.ServeMux)
	if !ok {
		t.Fatalf("test server handler is %T, want *http.ServeMux", server.Config.Handler)
	}
	mux.HandleFunc("/download/123/some.movie.torrent", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("tlsession"); err != nil || c.Value != "valid" {
			http.Error(w, "not logged in", http.StatusForbidden)
			return
		}
		w.Write([]byte(fileBody))
	})
	defer server.Close()

	def := jsonTestDefinition(server.URL)
	data, err := FetchAuthenticated(context.Background(), def, map[string]string{"username": "gooduser", "password": "goodpass"}, server.URL+"/download/123/some.movie.torrent")
	if err != nil {
		t.Fatalf("FetchAuthenticated: %v", err)
	}
	if string(data) != fileBody {
		t.Errorf("data = %q, want %q", data, fileBody)
	}
}

func TestFetchAuthenticatedFailsWithoutSession(t *testing.T) {
	server := loginTestServer(t)
	mux, ok := server.Config.Handler.(*http.ServeMux)
	if !ok {
		t.Fatalf("test server handler is %T, want *http.ServeMux", server.Config.Handler)
	}
	mux.HandleFunc("/download/123/some.movie.torrent", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("tlsession"); err != nil || c.Value != "valid" {
			http.Error(w, "not logged in", http.StatusForbidden)
			return
		}
		w.Write([]byte("ok"))
	})
	defer server.Close()

	def := jsonTestDefinition(server.URL)
	if _, err := FetchAuthenticated(context.Background(), def, map[string]string{"username": "nope", "password": "nope"}, server.URL+"/download/123/some.movie.torrent"); err == nil {
		t.Fatal("expected error for bad credentials, got nil")
	}
}

func TestParseJSONResultsRowsSelectorNotArray(t *testing.T) {
	def := jsonTestDefinition("https://example.invalid")
	if _, err := ParseJSONResults(def, []byte(`{"torrentList": "not an array"}`)); err == nil {
		t.Fatal("expected error when rows selector doesn't select an array, got nil")
	}
}

// A "$" rows selector (Jackett's convention, e.g. zamundalife.yml) means
// the response body's own top-level array, for an API with no wrapper
// object around the result list.
func TestParseJSONResultsRootArraySelector(t *testing.T) {
	def := jsonTestDefinition("https://example.invalid")
	def.Search.Rows.Selector = "$"
	const body = `[{"fid": "1", "filename": "a.torrent", "name": "A", "size": 100, "seeders": 1, "leechers": 0, "addedTimestamp": "2024-05-01 12:00:00"}]`
	results, err := ParseJSONResults(def, []byte(body))
	if err != nil {
		t.Fatalf("ParseJSONResults: %v", err)
	}
	if len(results) != 1 || results[0].Title != "A" {
		t.Fatalf("results = %+v", results)
	}
}
