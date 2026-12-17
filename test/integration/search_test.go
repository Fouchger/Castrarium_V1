//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

func TestSearchHandler_RequiresAuth(t *testing.T) {
	users, svc, _ := newAuthTestDeps(t)
	_ = users

	fakeTMDB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`))
	}))
	defer fakeTMDB.Close()

	searchHandler := &api.SearchHandler{TMDB: metadata.NewTMDBClientWithBaseURL(fakeTMDB.URL, "test-key")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search", api.RequireAuth(svc, searchHandler.Search))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/search?query=anything")
	if err != nil {
		t.Fatalf("GET /search: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /search without a session = %d, want 401", resp.StatusCode)
	}
}

func TestSearchHandler_AuthenticatedReturnsResults(t *testing.T) {
	users, svc, generalSettings := newAuthTestDeps(t)

	email := uniqueEmail("search-user")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(context.Background(), email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	fakeTMDB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/multi" {
			t.Errorf("path = %q, want /search/multi", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":1,"media_type":"movie","title":"Found Movie"}]}`))
	}))
	defer fakeTMDB.Close()

	authHandler := &api.AuthHandler{Auth: svc, Settings: generalSettings}
	searchHandler := &api.SearchHandler{TMDB: metadata.NewTMDBClientWithBaseURL(fakeTMDB.URL, "test-key")}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/local", authHandler.Login)
	mux.HandleFunc("GET /search", api.RequireAuth(svc, searchHandler.Search))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New() returned error: %v", err)
	}
	client := srv.Client()
	client.Jar = jar

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "hunter22"})
	loginResp, err := client.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /auth/local status = %d, want 200", loginResp.StatusCode)
	}

	searchResp, err := client.Get(srv.URL + "/search?query=found")
	if err != nil {
		t.Fatalf("GET /search: %v", err)
	}
	defer searchResp.Body.Close()

	if searchResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /search status = %d, want 200", searchResp.StatusCode)
	}

	var result metadata.SearchResponse
	if err := json.NewDecoder(searchResp.Body).Decode(&result); err != nil {
		t.Fatalf("decoding search response: %v", err)
	}
	if result.TotalResults != 1 || result.Results[0].Title != "Found Movie" {
		t.Errorf("unexpected search response: %+v", result)
	}
}
