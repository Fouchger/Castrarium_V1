package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearch_PlainTextFallsThroughToMulti(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := Search(context.Background(), client, "breaking bad", 1, ""); err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if gotPath != "/search/multi" {
		t.Errorf("path = %q, want /search/multi for a plain-text query", gotPath)
	}
}

func TestSearch_TMDBProvider_KeepsOnlyFulfilled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/movie/42":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":42,"title":"The Movie"}`))
		case "/tv/42":
			w.WriteHeader(http.StatusNotFound) // not fulfilled -- should be dropped
		case "/person/42":
			w.WriteHeader(http.StatusNotFound) // not fulfilled -- should be dropped
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := Search(context.Background(), client, "tmdb:42", 1, "")
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}

	if resp.TotalResults != 1 {
		t.Fatalf("TotalResults = %d, want 1 (only the movie lookup succeeded)", resp.TotalResults)
	}
	if resp.Results[0].MediaType != MediaTypeMovie || resp.Results[0].ID != 42 {
		t.Errorf("unexpected result: %+v", resp.Results[0])
	}
}

func TestSearch_TMDBProvider_CaseInsensitive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/movie/7" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7,"title":"Seven"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := Search(context.Background(), client, "TMDB:7", 1, "")
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if resp.TotalResults != 1 {
		t.Fatalf("Search() with uppercase provider prefix found %d results, want 1", resp.TotalResults)
	}
}

func TestSearch_IMDBProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/find/tt9999999" {
			t.Errorf("path = %q, want /find/tt9999999", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"movie_results":[{"id":1,"title":"Found"}],"tv_results":[],"person_results":[]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := Search(context.Background(), client, "imdb:tt9999999", 1, "")
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if resp.TotalResults != 1 {
		t.Fatalf("TotalResults = %d, want 1", resp.TotalResults)
	}
}

func TestSearch_TVDBProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/find/12345" {
			t.Errorf("path = %q, want /find/12345", r.URL.Path)
		}
		if got := r.URL.Query().Get("external_source"); got != "tvdb_id" {
			t.Errorf("external_source = %q, want tvdb_id", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"movie_results":[],"tv_results":[{"id":2,"name":"Found Show"}],"person_results":[]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := Search(context.Background(), client, "tvdb:12345", 1, "")
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if resp.TotalResults != 1 || resp.Results[0].MediaType != MediaTypeTV {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestSearch_YearProvider_StripsSubstringAndSearchesBoth(t *testing.T) {
	var movieQuery, tvQuery, movieYear, tvYear string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/movie":
			movieQuery = r.URL.Query().Get("query")
			movieYear = r.URL.Query().Get("primary_release_year")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":1,"title":"M"}]}`))
		case "/search/tv":
			tvQuery = r.URL.Query().Get("query")
			tvYear = r.URL.Query().Get("first_air_date_year")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":2,"name":"T"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := Search(context.Background(), client, "dune year:1984", 1, "")
	if err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}

	if movieQuery != "dune" || tvQuery != "dune" {
		t.Errorf("query sent to movie/tv search = %q/%q, want %q/%q (year: substring stripped)", movieQuery, tvQuery, "dune", "dune")
	}
	if movieYear != "1984" || tvYear != "1984" {
		t.Errorf("year sent to movie/tv search = %q/%q, want 1984/1984", movieYear, tvYear)
	}
	if resp.TotalResults != 2 {
		t.Fatalf("TotalResults = %d, want 2 (one movie + one tv result)", resp.TotalResults)
	}
}

func TestSearch_EveryResponsePathCarriesTMDBAttribution(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/multi":
			_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`))
		case "/movie/1":
			_, _ = w.Write([]byte(`{"id":1,"title":"X"}`))
		case "/tv/1", "/person/1":
			w.WriteHeader(http.StatusNotFound)
		case "/find/tt1":
			_, _ = w.Write([]byte(`{"movie_results":[],"tv_results":[],"person_results":[]}`))
		case "/search/movie", "/search/tv":
			_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	queries := []string{"plain text query", "tmdb:1", "imdb:tt1", "year:1999 title"}
	for _, q := range queries {
		resp, err := Search(context.Background(), client, q, 1, "")
		if err != nil {
			t.Fatalf("Search(%q) returned error: %v", q, err)
		}
		if resp.Attribution != TMDBAttributionNotice {
			t.Errorf("Search(%q) response Attribution = %q, want %q", q, resp.Attribution, TMDBAttributionNotice)
		}
	}
}

func TestSearch_ProviderPrecedence_TMDBBeforeOthers(t *testing.T) {
	// A query that could arguably match more than one pattern -- tmdb: must win since it's
	// checked first, matching upstream's push order.
	called := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"title":"X"}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := Search(context.Background(), client, "tmdb:1 imdb:tt1", 1, ""); err != nil {
		t.Fatalf("Search() returned error: %v", err)
	}
	if called != "/movie/1" && called != "/tv/1" && called != "/person/1" {
		t.Errorf("expected a tmdb: lookup to win precedence, got call to %q", called)
	}
}
