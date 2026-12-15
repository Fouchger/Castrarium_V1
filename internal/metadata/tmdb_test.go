package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTMDBClient_SearchMulti(t *testing.T) {
	var gotPath, gotAPIKey, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.URL.Query().Get("api_key")
		gotQuery = r.URL.Query().Get("query")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"page": 1, "total_pages": 1, "total_results": 2,
			"results": [
				{"id": 1, "media_type": "movie", "title": "A Movie", "release_date": "2020-01-01"},
				{"id": 2, "media_type": "person", "name": "Someone"}
			]
		}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := client.SearchMulti(context.Background(), "test query", 1, "")
	if err != nil {
		t.Fatalf("SearchMulti() returned error: %v", err)
	}

	if gotPath != "/search/multi" {
		t.Errorf("path = %q, want /search/multi", gotPath)
	}
	if gotAPIKey != "test-key" {
		t.Errorf("api_key = %q, want test-key", gotAPIKey)
	}
	if gotQuery != "test query" {
		t.Errorf("query = %q, want %q", gotQuery, "test query")
	}

	if resp.TotalResults != 2 || len(resp.Results) != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Results[0].MediaType != MediaTypeMovie || resp.Results[0].Title != "A Movie" {
		t.Errorf("results[0] = %+v, want movie 'A Movie'", resp.Results[0])
	}
	if resp.Results[1].MediaType != MediaTypePerson || resp.Results[1].Name != "Someone" {
		t.Errorf("results[1] = %+v, want person 'Someone'", resp.Results[1])
	}
}

func TestTMDBClient_SearchMovies_ForcesMediaTypeAndYear(t *testing.T) {
	var gotYear string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/movie" {
			t.Errorf("path = %q, want /search/movie", r.URL.Path)
		}
		gotYear = r.URL.Query().Get("primary_release_year")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":5,"title":"Old Movie"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := client.SearchMovies(context.Background(), "old movie", 1, 1999, "")
	if err != nil {
		t.Fatalf("SearchMovies() returned error: %v", err)
	}

	if gotYear != "1999" {
		t.Errorf("primary_release_year = %q, want 1999", gotYear)
	}
	if len(resp.Results) != 1 || resp.Results[0].MediaType != MediaTypeMovie {
		t.Errorf("result media type not forced to movie: %+v", resp.Results)
	}
}

func TestTMDBClient_SearchTVShows_ForcesMediaTypeAndYear(t *testing.T) {
	var gotYear string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/tv" {
			t.Errorf("path = %q, want /search/tv", r.URL.Path)
		}
		gotYear = r.URL.Query().Get("first_air_date_year")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":6,"name":"Old Show"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := client.SearchTVShows(context.Background(), "old show", 1, 1999, "")
	if err != nil {
		t.Fatalf("SearchTVShows() returned error: %v", err)
	}

	if gotYear != "1999" {
		t.Errorf("first_air_date_year = %q, want 1999", gotYear)
	}
	if len(resp.Results) != 1 || resp.Results[0].MediaType != MediaTypeTV {
		t.Errorf("result media type not forced to tv: %+v", resp.Results)
	}
}

func TestTMDBClient_GetMovie(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/42" {
			t.Errorf("path = %q, want /movie/42", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":42,"title":"The Movie","overview":"A great movie","release_date":"2021-05-01"}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	result, err := client.GetMovie(context.Background(), 42, "")
	if err != nil {
		t.Fatalf("GetMovie() returned error: %v", err)
	}
	if result.MediaType != MediaTypeMovie || result.Title != "The Movie" {
		t.Errorf("GetMovie() = %+v", result)
	}
}

func TestTMDBClient_GetMovie_NotFoundReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := client.GetMovie(context.Background(), 999, ""); err == nil {
		t.Fatal("GetMovie() for a 404: expected error, got nil")
	}
}

func TestTMDBClient_FindByExternalID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/find/tt1234567" {
			t.Errorf("path = %q, want /find/tt1234567", r.URL.Path)
		}
		if got := r.URL.Query().Get("external_source"); got != "imdb_id" {
			t.Errorf("external_source = %q, want imdb_id", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"movie_results": [{"id": 1, "title": "Found Movie"}],
			"tv_results": [],
			"person_results": [{"id": 3, "name": "Found Person"}]
		}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := client.FindByExternalID(context.Background(), "tt1234567", "imdb_id", "")
	if err != nil {
		t.Fatalf("FindByExternalID() returned error: %v", err)
	}

	if resp.TotalResults != 2 {
		t.Fatalf("TotalResults = %d, want 2", resp.TotalResults)
	}
	if resp.Results[0].MediaType != MediaTypeMovie {
		t.Errorf("results[0] media type = %q, want movie (manually tagged)", resp.Results[0].MediaType)
	}
	if resp.Results[1].MediaType != MediaTypePerson {
		t.Errorf("results[1] media type = %q, want person (manually tagged)", resp.Results[1].MediaType)
	}
}
