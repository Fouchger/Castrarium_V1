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
	client, err := NewSessionClient(nil)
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
	client, err := NewSessionClient(nil)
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
	results, err := ParseJSONResults(def, []byte(jsonRowsFixture), nil)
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
	data, err := FetchAuthenticated(context.Background(), def, map[string]string{"username": "gooduser", "password": "goodpass"}, server.URL+"/download/123/some.movie.torrent", nil)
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
	if _, err := FetchAuthenticated(context.Background(), def, map[string]string{"username": "nope", "password": "nope"}, server.URL+"/download/123/some.movie.torrent", nil); err == nil {
		t.Fatal("expected error for bad credentials, got nil")
	}
}

func TestParseJSONResultsRowsSelectorNotArray(t *testing.T) {
	def := jsonTestDefinition("https://example.invalid")
	if _, err := ParseJSONResults(def, []byte(`{"torrentList": "not an array"}`), nil); err == nil {
		t.Fatal("expected error when rows selector doesn't select an array, got nil")
	}
}

// Some trackers (e.g. booktracker.yml) embed a per-request hidden field in
// the login form itself -- a CSRF-style token -- that must be echoed back
// on the POST alongside the static username/password. login.selectorinputs
// is this engine's way to scrape that value off the GET'd login page.
func TestLoginSelectorInputs(t *testing.T) {
	var gotToken string
	mux := http.NewServeMux()
	mux.HandleFunc("/login.php", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`<html><body><form action="/login.php" method="post">
				<input type="hidden" name="csrf_token" value="tok-abc123">
				<input type="text" name="username">
				<input type="password" name="password">
			</form></body></html>`))
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		gotToken = r.FormValue("csrf_token")
		if r.FormValue("username") != "gooduser" || r.FormValue("password") != "goodpass" || gotToken != "tok-abc123" {
			w.Write([]byte(`<html><body><form><p class="error">denied</p></form></body></html>`))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "valid"})
		w.Write([]byte("ok"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testselectorinput",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:   "login.php",
			Method: "form",
			Form:   "form",
			Inputs: map[string]string{
				"username": "{{ .Config.username }}",
				"password": "{{ .Config.password }}",
			},
			SelectorInputs: map[string]LoginSelectorInput{
				"csrf_token": {Selector: `input[name="csrf_token"]`, Attribute: "value"},
			},
			Error: []LoginError{{Selector: "p.error"}},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"username": "gooduser", "password": "goodpass"}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if gotToken != "tok-abc123" {
		t.Errorf("csrf_token sent = %q, want %q", gotToken, "tok-abc123")
	}
}

// A site that randomizes/obfuscates its login form's field names (#436)
// keys login.inputs by CSS selector instead of a literal field name --
// login.selectors: true changes what each key means: resolve it against
// the login form, and submit under the matched element's own `name`
// attribute, not the key itself.
func TestLoginSelectorKeyedInputs(t *testing.T) {
	var gotUsernameField, gotPasswordField string
	mux := http.NewServeMux()
	mux.HandleFunc("/login.php", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`<html><body><form action="/login.php" method="post">
				<input type="text" placeholder="Username" name="field_a7f3">
				<input type="password" placeholder="Password" name="field_9c21">
			</form></body></html>`))
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		for name, vals := range r.Form {
			if len(vals) > 0 && vals[0] == "gooduser" {
				gotUsernameField = name
			}
			if len(vals) > 0 && vals[0] == "goodpass" {
				gotPasswordField = name
			}
		}
		if gotUsernameField != "field_a7f3" || gotPasswordField != "field_9c21" {
			w.Write([]byte(`<html><body><form><p class="error">denied</p></form></body></html>`))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "valid"})
		w.Write([]byte("ok"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testselectorkeyed",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:   "login.php",
			Method: "form",
			Form:   "form",
			Inputs: map[string]string{
				`input[placeholder="Username"]`: "{{ .Config.username }}",
				`input[placeholder="Password"]`: "{{ .Config.password }}",
			},
			Selectors: true,
			Error:     []LoginError{{Selector: "p.error"}},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"username": "gooduser", "password": "goodpass"}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if gotUsernameField != "field_a7f3" {
		t.Errorf("username posted under field %q, want field_a7f3", gotUsernameField)
	}
	if gotPasswordField != "field_9c21" {
		t.Errorf("password posted under field %q, want field_9c21", gotPasswordField)
	}
}

func TestLoginSelectorKeyedInputsMissingSelectorFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body><form action="/login.php" method="post"></form></body></html>`))
	}))
	defer server.Close()

	def := &Definition{
		ID:    "testselectorkeyed",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:      "login.php",
			Method:    "form",
			Form:      "form",
			Inputs:    map[string]string{`input[name="nonexistent"]`: "{{ .Config.username }}"},
			Selectors: true,
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"username": "gooduser"}); err == nil {
		t.Fatal("expected an error when the selector matches nothing, got nil")
	}
}

// UNIT3D-based private trackers (e.g. aither-api.yml, #352 batch 8) don't
// POST credentials at all: login.path is just a GET probe, authenticated by
// a header (typically "Authorization: Bearer <apikey>") that must then be
// attached to every later request too -- login, search, and an
// authenticated download fetch alike.
func TestLoginViaAPIKeyHeader(t *testing.T) {
	var loginAuth, searchAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/torrents", func(w http.ResponseWriter, r *http.Request) {
		loginAuth = r.Header.Get("Authorization")
		if loginAuth != "Bearer sekret" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`<a href="/login">log in</a>`))
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/torrents/filter", func(w http.ResponseWriter, r *http.Request) {
		searchAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{"data": [{"type": "torrent", "attributes": {"name": "Some.Release.2024", "size": "123", "seeders": "4", "leechers": "1"}}]}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testapikey",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:   "api/torrents",
			Method: "get",
			Headers: map[string][]string{
				"Authorization": {"Bearer {{ .Config.apikey }}"},
			},
			Error: []LoginError{{Selector: `a[href*="/login"]`}},
		},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "api/torrents/filter", Response: &ResponseBlock{Type: "json"}}},
			Rows:  RowsBlock{Selector: "data", Attribute: "attributes"},
			Fields: map[string]Field{
				"title":    {Selector: "name"},
				"details":  {Selector: "name"},
				"download": {Selector: "name"},
				"size":     {Selector: "size"},
				"seeders":  {Selector: "seeders"},
				"leechers": {Selector: "leechers"},
			},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	results, err := SearchWithLogin(context.Background(), def, Query{}, map[string]string{"apikey": "sekret"}, client)
	if err != nil {
		t.Fatalf("SearchWithLogin: %v", err)
	}
	if loginAuth != "Bearer sekret" {
		t.Errorf("login Authorization header = %q, want %q", loginAuth, "Bearer sekret")
	}
	if searchAuth != "Bearer sekret" {
		t.Errorf("search Authorization header = %q, want %q", searchAuth, "Bearer sekret")
	}
	if len(results) != 1 || results[0].Title != "Some.Release.2024" {
		t.Fatalf("unexpected results: %+v", results)
	}
}

func TestLoginViaAPIKeyHeaderFailsWithWrongKey(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/torrents", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer right" {
			w.Write([]byte(`<a href="/login">log in</a>`))
			return
		}
		w.Write([]byte("ok"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testapikeywrong",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:   "api/torrents",
			Method: "get",
			Headers: map[string][]string{
				"Authorization": {"Bearer {{ .Config.apikey }}"},
			},
			Error: []LoginError{{Selector: `a[href*="/login"]`}},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"apikey": "wrong"}); err == nil {
		t.Fatal("expected Login to fail with the wrong API key, got nil")
	}
}

// Some TSUE-engine trackers (e.g. bitturk.yml, #352 batch 10) submit their
// login form via AJAX to a different URL than the form's own `action`
// attribute (or have none at all) -- login.submitpath names the real POST
// target. Their security token is also embedded in a <script> tag's text,
// extracted with a selectorinput's own filters rather than a plain
// attribute/text read.
func TestLoginSubmitPathAndSelectorInputFilters(t *testing.T) {
	var gotPath, gotToken string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body>
			<form id="loginbox_form"><input type="text" name="loginbox_membername"></form>
			<script>var x = {stKey: "tok-xyz789", other: 1};</script>
		</body></html>`))
	})
	mux.HandleFunc("/ajax/login.php", func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		gotToken = r.FormValue("securitytoken")
		if r.FormValue("loginbox_membername") != "gooduser" || gotToken != "tok-xyz789" {
			w.Write([]byte(`<html><body><div class="error">denied</div></body></html>`))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "valid"})
		w.Write([]byte("ok"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testsubmitpath",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:       "/",
			Method:     "form",
			Form:       "form#loginbox_form",
			SubmitPath: "ajax/login.php",
			Inputs: map[string]string{
				"loginbox_membername": "{{ .Config.username }}",
			},
			SelectorInputs: map[string]LoginSelectorInput{
				"securitytoken": {
					Selector: `script:contains("stKey: ")`,
					Filters: []Filter{
						{Name: "regexp", Args: []string{`stKey: "(.+?)",`}},
					},
				},
			},
			Error: []LoginError{{Selector: "div.error"}},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"username": "gooduser"}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if gotPath != "/ajax/login.php" {
		t.Errorf("login POSTed to %q, want /ajax/login.php", gotPath)
	}
	if gotToken != "tok-xyz789" {
		t.Errorf("securitytoken sent = %q, want %q", gotToken, "tok-xyz789")
	}
}

// Some trackers (e.g. coastalcrew.yml, #352 batch 11) redirect the login
// page away from the form entirely unless a specific cookie -- one a real
// browser's own JS would set -- is already present; login.cookies presets
// it on the jar before the login page is even fetched.
func TestLoginCookies(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/login.php", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("JAVA")
		if err != nil || cookie.Value != "OK" {
			http.Redirect(w, r, "/jscheck.php", http.StatusFound)
			return
		}
		w.Write([]byte(`<html><body><form action="/takelogin.php"></form></body></html>`))
	})
	mux.HandleFunc("/takelogin.php", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/jscheck.php", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("blocked"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testcookies",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:    "login.php",
			Method:  "form",
			Form:    "form",
			Cookies: []string{"JAVA=OK"},
			Inputs:  map[string]string{},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{}); err != nil {
		t.Fatalf("Login: %v", err)
	}
}

// Some API-key trackers pass the key as a query parameter on a plain GET,
// not a header (e.g. czteam-api.yml's `passkey`, #352 batch 12) --
// login.inputs, rendered against config, are appended to login.path's own
// query string.
func TestLoginViaGetWithInputs(t *testing.T) {
	var gotPasskey string
	mux := http.NewServeMux()
	mux.HandleFunc("/api.php", func(w http.ResponseWriter, r *http.Request) {
		gotPasskey = r.URL.Query().Get("passkey")
		if gotPasskey != "right" {
			w.Write([]byte(`{"error":"bad key"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testgetinputs",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Path:   "api.php",
			Method: "get",
			Inputs: map[string]string{
				"action":  "latest-torrents",
				"passkey": "{{ .Config.passkey }}",
			},
			Error: []LoginError{{Selector: `:root:contains("error")`}},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"passkey": "right"}); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if gotPasskey != "right" {
		t.Errorf("passkey sent = %q, want %q", gotPasskey, "right")
	}
	if err := Login(context.Background(), def, client, map[string]string{"passkey": "wrong"}); err == nil {
		t.Fatal("expected Login to fail with the wrong passkey, got nil")
	}
}

// Some trackers' session is just a raw cookie string the user captures from
// their own browser and pastes into a settings field -- no login request is
// ever made (e.g. 1ptbar.yml: "using cookie method because site does a JS
// call to API/Challenge via JQuery to load response parm required for
// takelogin.php"). login.method: cookie parses login.inputs as a raw Cookie
// header and sets it on the session jar directly.
func TestLoginViaCookie(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/index.php", func(w http.ResponseWriter, r *http.Request) {
		session, _ := r.Cookie("session")
		uid, _ := r.Cookie("uid")
		if session == nil || session.Value != "abc123" || uid == nil || uid.Value != "42" {
			w.Write([]byte(`<html><body>not logged in</body></html>`))
			return
		}
		w.Write([]byte(`<html><body><a href="logout.php">Logout</a></body></html>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testcookielogin",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Method: "cookie",
			Inputs: map[string]string{
				"cookie": "{{ .Config.cookie }}",
			},
			Test: &LoginTest{
				Path:     "index.php",
				Selector: `a[href="logout.php"]`,
			},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"cookie": "session=abc123; uid=42"}); err != nil {
		t.Fatalf("Login: %v", err)
	}
}

func TestLoginViaCookieFailsWithoutTestSelector(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/index.php", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body>not logged in</body></html>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	def := &Definition{
		ID:    "testcookieloginbad",
		Links: []string{server.URL},
		Login: &LoginBlock{
			Method: "cookie",
			Inputs: map[string]string{
				"cookie": "{{ .Config.cookie }}",
			},
			Test: &LoginTest{
				Path:     "index.php",
				Selector: `a[href="logout.php"]`,
			},
		},
	}
	client, err := NewSessionClient(nil)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	if err := Login(context.Background(), def, client, map[string]string{"cookie": "session=wrong"}); err == nil {
		t.Fatal("expected Login to fail when the pasted cookie doesn't produce a signed-in session, got nil")
	}
}

// A "$" rows selector (Jackett's convention, e.g. zamundalife.yml) means
// the response body's own top-level array, for an API with no wrapper
// object around the result list.
func TestParseJSONResultsRootArraySelector(t *testing.T) {
	def := jsonTestDefinition("https://example.invalid")
	def.Search.Rows.Selector = "$"
	const body = `[{"fid": "1", "filename": "a.torrent", "name": "A", "size": 100, "seeders": 1, "leechers": 0, "addedTimestamp": "2024-05-01 12:00:00"}]`
	results, err := ParseJSONResults(def, []byte(body), nil)
	if err != nil {
		t.Fatalf("ParseJSONResults: %v", err)
	}
	if len(results) != 1 || results[0].Title != "A" {
		t.Fatalf("results = %+v", results)
	}
}
