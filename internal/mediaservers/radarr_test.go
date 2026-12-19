package mediaservers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRadarrClient_GetSystemStatus(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Api-Key")
		if r.URL.Path != "/api/v3/system/status" {
			t.Errorf("path = %q, want /api/v3/system/status", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"4.0.0"}`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	if err := client.GetSystemStatus(context.Background()); err != nil {
		t.Fatalf("GetSystemStatus() returned error: %v", err)
	}
	if gotKey != "test-api-key" {
		t.Errorf("X-Api-Key = %q, want test-api-key", gotKey)
	}
}

func TestRadarrClient_GetSystemStatus_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "wrong-key")
	if err := client.GetSystemStatus(context.Background()); err == nil {
		t.Fatal("GetSystemStatus() with a 401 response: expected error, got nil")
	}
}

func TestRadarrClient_GetQualityProfiles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/qualityProfile" {
			t.Errorf("path = %q, want /api/v3/qualityProfile", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"name":"HD-1080p"},{"id":2,"name":"Ultra-HD"}]`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	profiles, err := client.GetQualityProfiles(context.Background())
	if err != nil {
		t.Fatalf("GetQualityProfiles() returned error: %v", err)
	}
	if len(profiles) != 2 || profiles[0].Name != "HD-1080p" {
		t.Errorf("GetQualityProfiles() = %+v", profiles)
	}
}

func TestRadarrClient_GetRootFolders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"path":"/movies"}]`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	folders, err := client.GetRootFolders(context.Background())
	if err != nil {
		t.Fatalf("GetRootFolders() returned error: %v", err)
	}
	if len(folders) != 1 || folders[0].Path != "/movies" {
		t.Errorf("GetRootFolders() = %+v", folders)
	}
}

func TestRadarrClient_GetTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/tag" {
			t.Errorf("path = %q, want /api/v3/tag", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":5,"label":"4k"}]`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	tags, err := client.GetTags(context.Background())
	if err != nil {
		t.Fatalf("GetTags() returned error: %v", err)
	}
	if len(tags) != 1 || tags[0].Label != "4k" {
		t.Errorf("GetTags() = %+v", tags)
	}
}

func TestRadarrClient_CreateTag(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":7,"label":"42-jane"}`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	tag, err := client.CreateTag(context.Background(), "42-jane")
	if err != nil {
		t.Fatalf("CreateTag() returned error: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/v3/tag" {
		t.Errorf("request = %s %s, want POST /api/v3/tag", gotMethod, gotPath)
	}
	if gotBody["label"] != "42-jane" {
		t.Errorf("request body label = %v, want %q", gotBody["label"], "42-jane")
	}
	if tag.ID != 7 || tag.Label != "42-jane" {
		t.Errorf("CreateTag() = %+v", tag)
	}
}

func TestRadarrClient_GetMovieByTMDBID(t *testing.T) {
	var gotTerm string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/movie/lookup" {
			t.Errorf("path = %q, want /api/v3/movie/lookup", r.URL.Path)
		}
		gotTerm = r.URL.Query().Get("term")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":0,"title":"Some Movie","tmdbId":42}]`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	movie, err := client.GetMovieByTMDBID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetMovieByTMDBID() returned error: %v", err)
	}
	if gotTerm != "tmdb:42" {
		t.Errorf("term = %q, want tmdb:42", gotTerm)
	}
	if movie.TMDBID != 42 || movie.Title != "Some Movie" {
		t.Errorf("GetMovieByTMDBID() = %+v", movie)
	}
}

func TestRadarrClient_GetMovieByTMDBID_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	if _, err := client.GetMovieByTMDBID(context.Background(), 999); err == nil {
		t.Fatal("GetMovieByTMDBID() with an empty lookup result: expected error, got nil")
	}
}

func TestRadarrClient_AddMovie_AlreadyExists(t *testing.T) {
	posted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/movie/lookup":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":55,"title":"Already Here","tmdbId":42,"hasFile":true}]`))
		case r.URL.Path == "/api/v3/movie" && r.Method == http.MethodPost:
			posted = true
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	movie, err := client.AddMovie(context.Background(), AddMovieOptions{TMDBID: 42, Title: "Already Here"})
	if err != nil {
		t.Fatalf("AddMovie() returned error: %v", err)
	}
	if movie.ID != 55 {
		t.Errorf("AddMovie() returned id %d, want the existing movie's id 55", movie.ID)
	}
	if posted {
		t.Error("AddMovie() POSTed a new movie even though one already existed")
	}
}

func TestRadarrClient_AddMovie_New(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/movie/lookup":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":0,"title":"New Movie","tmdbId":77}]`))
		case r.URL.Path == "/api/v3/movie" && r.Method == http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":99,"title":"New Movie","tmdbId":77}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	movie, err := client.AddMovie(context.Background(), AddMovieOptions{
		TMDBID: 77, Title: "New Movie", QualityProfileID: 3, RootFolderPath: "/movies",
		MinimumAvailability: "released", Monitored: true, SearchNow: true,
	})
	if err != nil {
		t.Fatalf("AddMovie() returned error: %v", err)
	}
	if movie.ID != 99 {
		t.Errorf("AddMovie() = %+v, want id 99", movie)
	}
	if gotBody["tmdbId"] != float64(77) {
		t.Errorf("posted body tmdbId = %v, want 77", gotBody["tmdbId"])
	}
	addOptions, _ := gotBody["addOptions"].(map[string]any)
	if addOptions["searchForMovie"] != true {
		t.Errorf("posted addOptions.searchForMovie = %v, want true", addOptions["searchForMovie"])
	}
}

func TestRadarrClient_GetAllMovies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/movie" {
			t.Errorf("path = %q, want /api/v3/movie", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("query = %q, want empty (a full library listing, not a tmdbId filter)", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":1,"title":"Movie A","tmdbId":100,"hasFile":true,"monitored":true},
			{"id":2,"title":"Movie B","tmdbId":200,"hasFile":false,"monitored":true}
		]`))
	}))
	defer srv.Close()

	client := NewRadarrClient(srv.URL, "test-api-key")
	movies, err := client.GetAllMovies(context.Background())
	if err != nil {
		t.Fatalf("GetAllMovies() returned error: %v", err)
	}
	if len(movies) != 2 || movies[0].TMDBID != 100 || movies[1].TMDBID != 200 {
		t.Errorf("GetAllMovies() = %+v", movies)
	}
}
