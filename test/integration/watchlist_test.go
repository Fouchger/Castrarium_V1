//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/watchlist"
)

func newWatchlistTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *watchlist.Service) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}

	users := db.NewUserRepository(pool)
	mediaRepo := db.NewMediaRepository(pool)
	return users, mediaRepo, watchlist.NewService(mediaRepo)
}

func TestWatchlist_NoPlexTokenReturnsEmptyPage(t *testing.T) {
	users, _, svc := newWatchlistTestDeps(t)
	ctx := context.Background()

	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	localUser, err := users.CreateLocalUser(ctx, uniqueEmail("watchlist-local"), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	page, err := svc.GetWatchlist(ctx, localUser, 1)
	if err != nil {
		t.Fatalf("GetWatchlist() returned error: %v", err)
	}
	if page.TotalResults != 0 || len(page.Results) != 0 {
		t.Errorf("GetWatchlist() for a local (non-Plex) account = %+v, want an empty page", page)
	}
}

func TestWatchlist_PlexUserGetsOverlaidResults(t *testing.T) {
	users, mediaRepo, _ := newWatchlistTestDeps(t)
	ctx := context.Background()

	trackedTMDBID := uniqueTMDBID()
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedTMDBID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	plexToken := "plex-test-token"
	plexUser, err := users.CreatePlexUser(ctx, uniqueEmail("watchlist-plex"), "plex-id-1", plexToken, 0)
	if err != nil {
		t.Fatalf("CreatePlexUser() returned error: %v", err)
	}

	plex := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/library/sections/watchlist/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":1,"Metadata":[{"ratingKey":"555"}]}}`))
		case "/library/metadata/555":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"555","type":"movie","title":"Watchlisted Movie","Guid":[{"id":"tmdb://` + itoa(int(trackedTMDBID)) + `"}]}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer plex.Close()

	svc := watchlist.NewService(mediaRepo, watchlist.WithPlexBaseURLs(auth.DefaultPlexBaseURL, plex.URL))

	page, err := svc.GetWatchlist(ctx, plexUser, 1)
	if err != nil {
		t.Fatalf("GetWatchlist() returned error: %v", err)
	}
	if page.TotalResults != 1 || len(page.Results) != 1 {
		t.Fatalf("GetWatchlist() = %+v, want 1 result", page)
	}
	item := page.Results[0]
	if item.Title != "Watchlisted Movie" || item.TMDBID != int(trackedTMDBID) {
		t.Errorf("Results[0] = %+v", item)
	}
	if item.Status == nil || *item.Status != db.MediaStatusAvailable {
		t.Errorf("Results[0].Status = %v, want available", item.Status)
	}
}
