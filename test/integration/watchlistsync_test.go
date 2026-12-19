//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/watchlist"
	"github.com/Fouchger/Castrarium/internal/watchlistsync"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// requestedByUser finds reqs' entry placed by userID, if any -- used instead of asserting on
// len(reqs) directly, since newRequestTestDeps truncates media/requests but not users, so a
// watchlist-sync-enabled user left over from an earlier test in this same run is also a
// candidate on every subsequent sync in this file and may independently request the same
// well-known TMDB id these tests reuse (movie 42 / show 100).
func requestedByUser(reqs []*db.MediaRequest, userID int64) *db.MediaRequest {
	for _, r := range reqs {
		if r.RequestedByID == userID {
			return r
		}
	}
	return nil
}

// newPlexWatchlistTestServer fakes Plex.tv's watchlist + discover metadata endpoints with a
// single movie item mapped to tmdbID, matching TestWatchlist_PlexUserGetsOverlaidResults' own
// fake Plex shape in watchlist_test.go.
func newPlexWatchlistTestServer(t *testing.T, tmdbID int, title, plexType string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/library/sections/watchlist/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":1,"Metadata":[{"ratingKey":"555"}]}}`))
		case "/library/metadata/555":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"555","type":"` + plexType + `","title":"` + title + `","Guid":[{"id":"tmdb://` + itoa(tmdbID) + `"}]}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWatchlistSync_AutoRequestsMovieFromWatchlist(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()

	plexUser := newRequestTestUser(t, deps, "sync-movie", int64(auth.PermissionRequestMovie|auth.PermissionAutoRequest|auth.PermissionAutoRequestMovie))
	if err := deps.users.UpdatePlexToken(ctx, plexUser.ID, "plex-sync-1", "plex-sync-token-1", ""); err != nil {
		t.Fatalf("UpdatePlexToken() returned error: %v", err)
	}
	if _, err := deps.users.UpdateWatchlistSync(ctx, plexUser.ID, true, false); err != nil {
		t.Fatalf("UpdateWatchlistSync() returned error: %v", err)
	}

	plex := newPlexWatchlistTestServer(t, 42, "Test Movie", "movie")
	watchlistSvc := watchlist.NewService(deps.media, watchlist.WithPlexBaseURLs(auth.DefaultPlexBaseURL, plex.URL))
	sync := watchlistsync.NewService(deps.users, watchlistSvc, svc, discardLogger())

	if err := sync.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll() returned error: %v", err)
	}

	media, err := deps.media.GetMediaByTMDBID(ctx, 42, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() returned error: %v", err)
	}
	reqs, err := deps.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
	if err != nil {
		t.Fatalf("ListMediaRequestsByMediaID() returned error: %v", err)
	}
	ours := requestedByUser(reqs, plexUser.ID)
	if ours == nil {
		t.Fatalf("no request by user %d among %+v", plexUser.ID, reqs)
	}
	if !ours.IsAutoRequest {
		t.Error("IsAutoRequest = false, want true for a watchlist-sync-created request")
	}
}

func TestWatchlistSync_SkipsUserWithoutAutoRequestPermission(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()

	// Has the sync toggle on, and even the base Request permission, but none of the three
	// AutoRequest* permission bits -- the sync job must still skip them (upstream's own
	// permission gate, independent of both the settings toggle and the base Request permission).
	plexUser := newRequestTestUser(t, deps, "sync-no-permission", int64(auth.PermissionRequestMovie))
	if err := deps.users.UpdatePlexToken(ctx, plexUser.ID, "plex-sync-2", "plex-sync-token-2", ""); err != nil {
		t.Fatalf("UpdatePlexToken() returned error: %v", err)
	}
	if _, err := deps.users.UpdateWatchlistSync(ctx, plexUser.ID, true, true); err != nil {
		t.Fatalf("UpdateWatchlistSync() returned error: %v", err)
	}

	plex := newPlexWatchlistTestServer(t, 42, "Test Movie", "movie")
	watchlistSvc := watchlist.NewService(deps.media, watchlist.WithPlexBaseURLs(auth.DefaultPlexBaseURL, plex.URL))
	sync := watchlistsync.NewService(deps.users, watchlistSvc, svc, discardLogger())

	if err := sync.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll() returned error: %v", err)
	}

	if media, err := deps.media.GetMediaByTMDBID(ctx, 42, db.MediaTypeMovie); err == nil {
		reqs, err := deps.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
		if err != nil {
			t.Fatalf("ListMediaRequestsByMediaID() returned error: %v", err)
		}
		if ours := requestedByUser(reqs, plexUser.ID); ours != nil {
			t.Fatalf("a request was created for a user without any AutoRequest permission: %+v", ours)
		}
	}
}

func TestWatchlistSync_DeclinedAutoRequestNotRecreatedOnNextSync(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()

	plexUser := newRequestTestUser(t, deps, "sync-re-sync", int64(auth.PermissionRequestMovie|auth.PermissionAutoRequest|auth.PermissionAutoRequestMovie))
	if err := deps.users.UpdatePlexToken(ctx, plexUser.ID, "plex-sync-3", "plex-sync-token-3", ""); err != nil {
		t.Fatalf("UpdatePlexToken() returned error: %v", err)
	}
	if _, err := deps.users.UpdateWatchlistSync(ctx, plexUser.ID, true, false); err != nil {
		t.Fatalf("UpdateWatchlistSync() returned error: %v", err)
	}

	plex := newPlexWatchlistTestServer(t, 42, "Test Movie", "movie")
	watchlistSvc := watchlist.NewService(deps.media, watchlist.WithPlexBaseURLs(auth.DefaultPlexBaseURL, plex.URL))
	sync := watchlistsync.NewService(deps.users, watchlistSvc, svc, discardLogger())

	if err := sync.SyncAll(ctx); err != nil {
		t.Fatalf("first SyncAll() returned error: %v", err)
	}

	media, err := deps.media.GetMediaByTMDBID(ctx, 42, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() returned error: %v", err)
	}
	firstPass, err := deps.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
	if err != nil {
		t.Fatalf("ListMediaRequestsByMediaID() returned error: %v", err)
	}
	ours := requestedByUser(firstPass, plexUser.ID)
	if ours == nil {
		t.Fatalf("no request by user %d among %+v after first sync", plexUser.ID, firstPass)
	}
	if _, err := svc.DeclineRequest(ctx, plexUser.ID, ours.ID); err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}

	// The watchlist item is still there on the next pass (same fake Plex server); the title is
	// now DECLINED, which would normally make it freely re-requestable, but it was already an
	// auto-request by this same user, so the sync job must not recreate it.
	if err := sync.SyncAll(ctx); err != nil {
		t.Fatalf("second SyncAll() returned error: %v", err)
	}

	secondPass, err := deps.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
	if err != nil {
		t.Fatalf("ListMediaRequestsByMediaID() returned error: %v", err)
	}
	var oursAfterSecondSync []*db.MediaRequest
	for _, r := range secondPass {
		if r.RequestedByID == plexUser.ID {
			oursAfterSecondSync = append(oursAfterSecondSync, r)
		}
	}
	if len(oursAfterSecondSync) != 1 {
		t.Fatalf("this user's requests for the movie after a second sync pass = %+v, want still exactly 1 (not recreated)", oursAfterSecondSync)
	}
}

func TestWatchlistSync_RequestsTVWithAllSeasons(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()

	plexUser := newRequestTestUser(t, deps, "sync-tv", int64(auth.PermissionRequestTV|auth.PermissionAutoRequest|auth.PermissionAutoRequestTV))
	if err := deps.users.UpdatePlexToken(ctx, plexUser.ID, "plex-sync-4", "plex-sync-token-4", ""); err != nil {
		t.Fatalf("UpdatePlexToken() returned error: %v", err)
	}
	if _, err := deps.users.UpdateWatchlistSync(ctx, plexUser.ID, false, true); err != nil {
		t.Fatalf("UpdateWatchlistSync() returned error: %v", err)
	}

	plex := newPlexWatchlistTestServer(t, 100, "Test Show", "show")
	watchlistSvc := watchlist.NewService(deps.media, watchlist.WithPlexBaseURLs(auth.DefaultPlexBaseURL, plex.URL))
	sync := watchlistsync.NewService(deps.users, watchlistSvc, svc, discardLogger())

	if err := sync.SyncAll(ctx); err != nil {
		t.Fatalf("SyncAll() returned error: %v", err)
	}

	media, err := deps.media.GetMediaByTMDBID(ctx, 100, db.MediaTypeTV)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() returned error: %v", err)
	}
	reqs, err := deps.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
	if err != nil {
		t.Fatalf("ListMediaRequestsByMediaID() returned error: %v", err)
	}
	ours := requestedByUser(reqs, plexUser.ID)
	if ours == nil {
		t.Fatalf("no request by user %d among %+v", plexUser.ID, reqs)
	}
	seasonReqs, err := deps.reqs.ListSeasonRequestsByRequestID(ctx, ours.ID)
	if err != nil {
		t.Fatalf("ListSeasonRequestsByRequestID() returned error: %v", err)
	}
	if len(seasonReqs) != 2 {
		t.Fatalf("season requests = %d, want 2 (season 0, the special, excluded by default)", len(seasonReqs))
	}
}
