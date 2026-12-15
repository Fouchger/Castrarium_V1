package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTMDBClient_GetMovieDetails(t *testing.T) {
	var gotAppend string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/42" {
			t.Errorf("path = %q, want /movie/42", r.URL.Path)
		}
		gotAppend = r.URL.Query().Get("append_to_response")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": 42, "imdb_id": "tt1234567", "title": "Test Movie", "overview": "An overview",
			"release_date": "2020-05-01", "runtime": 120, "vote_average": 7.5,
			"genres": [{"id": 28, "name": "Action"}],
			"credits": {
				"cast": [{"id": 1, "name": "Actor One", "character": "Hero", "profile_path": "/p1.jpg"}],
				"crew": [{"id": 2, "name": "Director One", "job": "Director"}]
			},
			"videos": {"results": [{"key": "abc123", "site": "YouTube", "type": "Trailer", "official": true}]}
		}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	detail, err := client.GetMovieDetails(context.Background(), 42, "")
	if err != nil {
		t.Fatalf("GetMovieDetails() returned error: %v", err)
	}
	if gotAppend != "credits,videos" {
		t.Errorf("append_to_response = %q, want credits,videos", gotAppend)
	}
	if detail.Title != "Test Movie" || detail.IMDBID != "tt1234567" || detail.Runtime != 120 {
		t.Errorf("GetMovieDetails() = %+v", detail)
	}
	if len(detail.Genres) != 1 || detail.Genres[0].Name != "Action" {
		t.Errorf("Genres = %+v", detail.Genres)
	}
	if len(detail.Cast) != 1 || detail.Cast[0].Character != "Hero" {
		t.Errorf("Cast = %+v", detail.Cast)
	}
	if len(detail.Crew) != 1 || detail.Crew[0].Job != "Director" {
		t.Errorf("Crew = %+v", detail.Crew)
	}
	if len(detail.Videos) != 1 || detail.Videos[0].Key != "abc123" {
		t.Errorf("Videos = %+v", detail.Videos)
	}
}

func TestTMDBClient_GetMovieDetails_CastTruncatedToTen(t *testing.T) {
	cast := `[`
	for i := 0; i < 15; i++ {
		if i > 0 {
			cast += ","
		}
		cast += `{"id":1,"name":"Actor","character":"Role"}`
	}
	cast += `]`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"title":"X","credits":{"cast":` + cast + `,"crew":[]},"videos":{"results":[]}}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	detail, err := client.GetMovieDetails(context.Background(), 1, "")
	if err != nil {
		t.Fatalf("GetMovieDetails() returned error: %v", err)
	}
	if len(detail.Cast) != 10 {
		t.Errorf("Cast length = %d, want 10 (truncated from 15)", len(detail.Cast))
	}
}

func TestTMDBClient_GetTVShowDetails_FullPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tv/100" {
			t.Errorf("path = %q, want /tv/100", r.URL.Path)
		}
		appendParam := r.URL.Query().Get("append_to_response")
		if appendParam != "external_ids,credits,videos" {
			t.Errorf("append_to_response = %q, want external_ids,credits,videos", appendParam)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": 100, "name": "Test Show", "overview": "A show", "first_air_date": "2019-01-01",
			"vote_average": 8.1, "number_of_seasons": 3, "number_of_episodes": 30,
			"genres": [{"id": 18, "name": "Drama"}],
			"networks": [{"name": "Test Network"}],
			"seasons": [{"season_number": 1, "episode_count": 10, "name": "Season 1"}],
			"external_ids": {"tvdb_id": 9999, "imdb_id": "tt9999999"},
			"credits": {"cast": [], "crew": []},
			"videos": {"results": []}
		}`))
	}))
	defer srv.Close()

	client := NewTMDBClientWithBaseURL(srv.URL, "test-key")
	detail, err := client.GetTVShowDetails(context.Background(), 100, "")
	if err != nil {
		t.Fatalf("GetTVShowDetails() returned error: %v", err)
	}
	if detail.Name != "Test Show" || detail.TVDBID != 9999 || detail.IMDBID != "tt9999999" {
		t.Errorf("GetTVShowDetails() = %+v", detail)
	}
	if detail.NumberOfSeasons != 3 || detail.NumberOfEpisodes != 30 {
		t.Errorf("season/episode counts = %d/%d, want 3/30", detail.NumberOfSeasons, detail.NumberOfEpisodes)
	}
	if len(detail.Networks) != 1 || detail.Networks[0] != "Test Network" {
		t.Errorf("Networks = %+v", detail.Networks)
	}
	if len(detail.Seasons) != 1 || detail.Seasons[0].Name != "Season 1" {
		t.Errorf("Seasons = %+v", detail.Seasons)
	}
}
