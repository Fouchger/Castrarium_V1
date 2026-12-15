package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlexClient_GetWatchlist(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/library/sections/watchlist/all":
			if got := r.Header.Get("X-Plex-Token"); got != "test-token" {
				t.Errorf("X-Plex-Token = %q, want test-token", got)
			}
			_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":2,"Metadata":[{"ratingKey":"1001"},{"ratingKey":"1002"}]}}`))
		case r.URL.Path == "/library/metadata/1001":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"1001","type":"movie","title":"Movie One","Guid":[{"id":"tmdb://42"}]}]}}`))
		case r.URL.Path == "/library/metadata/1002":
			// No tmdb guid at all -- must be dropped from the results, matching upstream.
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"1002","type":"show","title":"No TMDB ID","Guid":[{"id":"tvdb://99"}]}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURLs(DefaultPlexBaseURL, srv.URL, "test-token")
	page, err := client.GetWatchlist(context.Background(), 0, 20)
	if err != nil {
		t.Fatalf("GetWatchlist() returned error: %v", err)
	}
	if page.TotalSize != 2 {
		t.Errorf("TotalSize = %d, want 2", page.TotalSize)
	}
	if len(page.Items) != 1 {
		t.Fatalf("Items = %d, want 1 (the no-tmdb item dropped)", len(page.Items))
	}
	if page.Items[0].TMDBID != 42 || page.Items[0].Title != "Movie One" {
		t.Errorf("Items[0] = %+v", page.Items[0])
	}
}

func TestPlexClient_GetWatchlist_ItemRemovedIsSkipped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/library/sections/watchlist/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":1,"Metadata":[{"ratingKey":"gone"}]}}`))
		case "/library/metadata/gone":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURLs(DefaultPlexBaseURL, srv.URL, "test-token")
	page, err := client.GetWatchlist(context.Background(), 0, 20)
	if err != nil {
		t.Fatalf("GetWatchlist() returned error: %v", err)
	}
	if len(page.Items) != 0 {
		t.Errorf("Items = %+v, want empty (removed item skipped, not an error)", page.Items)
	}
}

func TestPlexClient_GetWatchlist_DefaultsOffsetAndSize(t *testing.T) {
	var gotStart, gotSize string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/library/sections/watchlist/all" {
			gotStart = r.URL.Query().Get("X-Plex-Container-Start")
			gotSize = r.URL.Query().Get("X-Plex-Container-Size")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":0}}`))
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURLs(DefaultPlexBaseURL, srv.URL, "test-token")
	if _, err := client.GetWatchlist(context.Background(), 5, 0); err != nil {
		t.Fatalf("GetWatchlist() returned error: %v", err)
	}
	if gotStart != "5" || gotSize != "20" {
		t.Errorf("start/size = %s/%s, want 5/20 (size defaults to 20 when <= 0)", gotStart, gotSize)
	}
}
