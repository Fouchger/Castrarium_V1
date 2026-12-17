package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTMDBClient_GetMovieGenres(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/genre/movie/list" {
			t.Errorf("path = %q, want /genre/movie/list", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"genres":[{"id":28,"name":"Action"},{"id":35,"name":"Comedy"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	genres, err := client.GetMovieGenres(context.Background(), "")
	if err != nil {
		t.Fatalf("GetMovieGenres() returned error: %v", err)
	}
	if len(genres) != 2 || genres[0].Name != "Action" {
		t.Errorf("GetMovieGenres() = %+v", genres)
	}
}

func TestTMDBClient_GetDiscoverMovies(t *testing.T) {
	var gotParams map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/discover/movie" {
			t.Errorf("path = %q, want /discover/movie", r.URL.Path)
		}
		q := r.URL.Query()
		gotParams = map[string]string{
			"with_genres":              q.Get("with_genres"),
			"primary_release_date.gte": q.Get("primary_release_date.gte"),
			"page":                     q.Get("page"),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":2,"total_pages":10,"total_results":200,"results":[{"id":1,"title":"A Movie"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := client.GetDiscoverMovies(context.Background(), DiscoverMoviesOptions{
		Page: 2, Genre: "28,35", PrimaryReleaseDateGte: "2024-01-01",
	})
	if err != nil {
		t.Fatalf("GetDiscoverMovies() returned error: %v", err)
	}
	if gotParams["with_genres"] != "28,35" || gotParams["primary_release_date.gte"] != "2024-01-01" || gotParams["page"] != "2" {
		t.Errorf("params = %+v", gotParams)
	}
	if resp.Page != 2 || len(resp.Results) != 1 || resp.Results[0].MediaType != MediaTypeMovie {
		t.Errorf("GetDiscoverMovies() = %+v", resp)
	}
}

func TestTMDBClient_GetDiscoverMovies_Company(t *testing.T) {
	var gotCompany string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCompany = r.URL.Query().Get("with_companies")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":1,"title":"A Movie"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := client.GetDiscoverMovies(context.Background(), DiscoverMoviesOptions{Company: 2}); err != nil {
		t.Fatalf("GetDiscoverMovies() returned error: %v", err)
	}
	if gotCompany != "2" {
		t.Errorf("with_companies = %q, want 2", gotCompany)
	}
}

func TestTMDBClient_GetDiscoverMovies_Keyword(t *testing.T) {
	var gotKeyword string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKeyword = r.URL.Query().Get("with_keywords")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":1,"title":"A Movie"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := client.GetDiscoverMovies(context.Background(), DiscoverMoviesOptions{Keyword: 818}); err != nil {
		t.Fatalf("GetDiscoverMovies() returned error: %v", err)
	}
	if gotKeyword != "818" {
		t.Errorf("with_keywords = %q, want 818", gotKeyword)
	}
}

func TestTMDBClient_GetDiscoverTV_Keyword(t *testing.T) {
	var gotKeyword string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKeyword = r.URL.Query().Get("with_keywords")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":5,"name":"A Show"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := client.GetDiscoverTV(context.Background(), DiscoverTVOptions{Keyword: 818}); err != nil {
		t.Fatalf("GetDiscoverTV() returned error: %v", err)
	}
	if gotKeyword != "818" {
		t.Errorf("with_keywords = %q, want 818", gotKeyword)
	}
}

func TestTMDBClient_GetDiscoverTV(t *testing.T) {
	var gotNetwork string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/discover/tv" {
			t.Errorf("path = %q, want /discover/tv", r.URL.Path)
		}
		gotNetwork = r.URL.Query().Get("with_networks")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":5,"name":"A Show"}]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	resp, err := client.GetDiscoverTV(context.Background(), DiscoverTVOptions{Network: 213})
	if err != nil {
		t.Fatalf("GetDiscoverTV() returned error: %v", err)
	}
	if gotNetwork != "213" {
		t.Errorf("with_networks = %q, want 213", gotNetwork)
	}
	if len(resp.Results) != 1 || resp.Results[0].MediaType != MediaTypeTV {
		t.Errorf("GetDiscoverTV() = %+v", resp)
	}
}

func TestTMDBClient_GetTrending(t *testing.T) {
	tests := []struct {
		mediaType, timeWindow, wantPath string
		wantForcedType                  MediaType
	}{
		{"movie", "week", "/trending/movie/week", MediaTypeMovie},
		{"tv", "day", "/trending/tv/day", MediaTypeTV},
		{"all", "day", "/trending/all/day", ""},
		{"garbage", "garbage", "/trending/all/day", ""}, // invalid inputs fall back to defaults
	}
	for _, tt := range tests {
		t.Run(tt.wantPath, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tt.wantPath {
					t.Errorf("path = %q, want %q", r.URL.Path, tt.wantPath)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[{"id":1,"title":"X","media_type":"movie"}]}`))
			}))
			defer srv.Close()

			client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
			resp, err := client.GetTrending(context.Background(), tt.mediaType, tt.timeWindow, 1, "")
			if err != nil {
				t.Fatalf("GetTrending() returned error: %v", err)
			}
			if tt.wantForcedType != "" && resp.Results[0].MediaType != tt.wantForcedType {
				t.Errorf("MediaType = %q, want forced %q", resp.Results[0].MediaType, tt.wantForcedType)
			}
		})
	}
}

func TestTMDBClient_GetUpcomingMovies(t *testing.T) {
	var gotDate string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotDate = r.URL.Query().Get("primary_release_date.gte")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	if _, err := client.GetUpcomingMovies(context.Background(), 1, "", "2026-12-15"); err != nil {
		t.Fatalf("GetUpcomingMovies() returned error: %v", err)
	}
	if gotDate != "2026-12-15" {
		t.Errorf("primary_release_date.gte = %q, want 2026-12-15", gotDate)
	}
}
