package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPlexServerClient_GetLibraries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/library/sections" {
			t.Errorf("path = %q, want /library/sections", r.URL.Path)
		}
		if got := r.Header.Get("X-Plex-Token"); got != "server-token" {
			t.Errorf("X-Plex-Token = %q, want server-token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[
			{"key":"1","title":"Movies","type":"movie","agent":"tv.plex.agents.movie"},
			{"key":"2","title":"Home Videos","type":"movie","agent":"com.plexapp.agents.none"}
		]}}`))
	}))
	defer srv.Close()

	client := NewPlexServerClient(srv.URL, "server-token")
	libraries, err := client.GetLibraries(context.Background())
	if err != nil {
		t.Fatalf("GetLibraries() returned error: %v", err)
	}
	if len(libraries) != 2 {
		t.Fatalf("GetLibraries() = %d libraries, want 2", len(libraries))
	}
	if libraries[0].Key != "1" || libraries[0].Title != "Movies" || libraries[0].Agent != "tv.plex.agents.movie" {
		t.Errorf("libraries[0] = %+v", libraries[0])
	}
	if libraries[1].Agent != "com.plexapp.agents.none" {
		t.Errorf("libraries[1].Agent = %q, want com.plexapp.agents.none (caller's job to skip it)", libraries[1].Agent)
	}
}

func TestPlexServerClient_GetRecentlyAdded(t *testing.T) {
	var gotQuery map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/library/sections/1/all" {
			t.Errorf("path = %q, want /library/sections/1/all", r.URL.Path)
		}
		q := r.URL.Query()
		gotQuery = map[string]string{
			"type":         q.Get("type"),
			"includeGuids": q.Get("includeGuids"),
			"sort":         q.Get("sort"),
			"addedAt>>":    q.Get("addedAt>>"),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[
			{"ratingKey":"100","type":"movie","title":"A Movie","addedAt":1700000000,"Guid":[{"id":"tmdb://42"}]},
			{"ratingKey":"101","type":"movie","title":"No TMDB ID","addedAt":1700000001,"Guid":[{"id":"tvdb://99"}]}
		]}}`))
	}))
	defer srv.Close()

	addedAfter := time.Unix(1699999999, 0)
	client := NewPlexServerClient(srv.URL, "server-token")
	items, err := client.GetRecentlyAdded(context.Background(), "1", "movie", addedAfter)
	if err != nil {
		t.Fatalf("GetRecentlyAdded() returned error: %v", err)
	}
	if gotQuery["type"] != "1" || gotQuery["includeGuids"] != "1" || gotQuery["sort"] != "addedAt:desc" {
		t.Errorf("query = %+v", gotQuery)
	}
	if gotQuery["addedAt>>"] != "1699999999" {
		t.Errorf("addedAt>> = %q, want 1699999999", gotQuery["addedAt>>"])
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1 (the no-tmdb item dropped)", len(items))
	}
	if items[0].TMDBID != 42 || items[0].Title != "A Movie" || !items[0].AddedAt.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("items[0] = %+v", items[0])
	}
}

func TestPlexServerClient_GetRecentlyAdded_UnknownMediaTypeReturnsNil(t *testing.T) {
	client := NewPlexServerClient("http://unused.invalid", "token")
	items, err := client.GetRecentlyAdded(context.Background(), "1", "person", time.Now())
	if err != nil {
		t.Fatalf("GetRecentlyAdded() returned error: %v", err)
	}
	if items != nil {
		t.Errorf("GetRecentlyAdded() for an unsupported media type = %+v, want nil", items)
	}
}
