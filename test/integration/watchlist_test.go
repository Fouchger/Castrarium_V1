//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/watchlist"
)

func newWatchlistTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *watchlist.Service) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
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

// newWatchlistHandlerTestDeps is newWatchlistTestDeps plus a real auth.Service (needs Redis too,
// for GetForUser's #122 HTTP-layer test -- GetForUser resolves its target user through
// auth.Service.GetUserByID, not directly through the repository).
func newWatchlistHandlerTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *api.WatchlistHandler) {
	t.Helper()
	users, mediaRepo, watchlistSvc := newWatchlistTestDeps(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })
	sessions := cache.NewSessionStore(redisClient, time.Minute)

	authSvc := auth.NewService(users, sessions)
	return users, mediaRepo, &api.WatchlistHandler{Watchlist: watchlistSvc, Auth: authSvc}
}

// serveWatchlistForUser runs handler.GetForUser through a real mux so "{id}" resolves via
// r.PathValue exactly as it does in production (internal/app/app.go registers the same pattern).
func serveWatchlistForUser(handler *api.WatchlistHandler, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /user/{id}/watchlist", handler.GetForUser)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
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
	plexUser, err := users.CreatePlexUser(ctx, uniqueEmail("watchlist-plex"), "plex-id-1", plexToken, "", 0)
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

// GetForUser (#122) backs the admin per-user detail page's watchlist carousel -- an admin
// viewing *another* account's own Plex watchlist, not their own (that's plain GET /watchlist,
// already covered above). These exercise the HTTP handler directly, not just the service, since
// resolving the target user from the URL path (rather than the request's authenticated session)
// is the actual new behavior here.
func TestWatchlistGetForUser_ReturnsTargetUsersWatchlist(t *testing.T) {
	users, _, handler := newWatchlistHandlerTestDeps(t)
	ctx := context.Background()

	hash, err := auth.HashPassword("whatever-password-2")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	// A local (non-Plex) account is enough here -- GetWatchlist's own "no Plex token" empty-page
	// behavior is already covered by TestWatchlist_NoPlexTokenReturnsEmptyPage; this test only
	// needs to confirm GetForUser resolves *that specific user* and returns their page, not that
	// a Plex-linked account's results are overlaid correctly (that's also already covered).
	target, err := users.CreateLocalUser(ctx, uniqueEmail("watchlist-target"), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	rec := serveWatchlistForUser(handler, "/user/"+itoa(int(target.ID))+"/watchlist")

	if rec.Code != http.StatusOK {
		t.Fatalf("GetForUser() status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestWatchlistGetForUser_UnknownUserIsNotFound(t *testing.T) {
	_, _, handler := newWatchlistHandlerTestDeps(t)

	rec := serveWatchlistForUser(handler, "/user/999999999/watchlist")

	if rec.Code != http.StatusNotFound {
		t.Errorf("GetForUser() for an unknown user id = %d, want 404", rec.Code)
	}
}

func TestWatchlistGetForUser_InvalidIDIsBadRequest(t *testing.T) {
	_, _, handler := newWatchlistHandlerTestDeps(t)

	rec := serveWatchlistForUser(handler, "/user/not-a-number/watchlist")

	if rec.Code != http.StatusBadRequest {
		t.Errorf("GetForUser() for a non-numeric id = %d, want 400", rec.Code)
	}
}
