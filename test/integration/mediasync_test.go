//go:build integration

package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/mediasync"
)

func newMediaSyncTestDeps(t *testing.T) (*db.MediaServerRepository, *db.MediaRepository, *mediasync.Service) {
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

	servers := db.NewMediaServerRepository(pool)
	mediaRepo := db.NewMediaRepository(pool)
	// Discard the service's own logging -- a per-server sync failure logs at Error/Warn, which
	// this test doesn't want cluttering `go test -v` output; SyncRadarr's return value is what's
	// asserted on, not its log lines.
	service := &mediasync.Service{
		Servers: servers, Media: mediaRepo,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return servers, mediaRepo, service
}

// TestMediaSyncService_SyncRadarr_SkipsDisabledServerAndPromotesAvailable covers #299's core
// promise end to end: a server with SyncEnabled off is never contacted, while one with it on has
// its library's available titles reflected onto Castrarium's own Media rows -- creating a new
// row for Radarr-only content never seen before, promoting an existing Pending row to Available,
// and never touching a Blocklisted row.
func TestMediaSyncService_SyncRadarr_SkipsDisabledServerAndPromotesAvailable(t *testing.T) {
	servers, mediaRepo, service := newMediaSyncTestDeps(t)
	ctx := context.Background()

	// Windows' clock resolution is coarse enough that three uniqueTMDBID() calls back-to-back can
	// collide (it's just time.Now().UnixNano()) -- offset explicitly instead.
	base := uniqueTMDBID()
	newTitleTMDBID := base
	existingTMDBID := base + 1
	blocklistedTMDBID := base + 2

	radarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/movie" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprintf(w, `[
			{"id":1,"tmdbId":%d,"hasFile":true,"monitored":true},
			{"id":2,"tmdbId":%d,"hasFile":true,"monitored":true},
			{"id":3,"tmdbId":999999,"hasFile":false,"monitored":false}
		]`, newTitleTMDBID, existingTMDBID)
	}))
	t.Cleanup(radarr.Close)

	// A disabled server, pointed at a handler that fails the test if ever contacted.
	disabled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("disabled server should never be contacted by SyncRadarr")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(disabled.Close)

	enabledHost, enabledPort := splitTestServerURL(t, radarr.URL)
	enabledServer, err := servers.CreateRadarrServer(ctx, db.RadarrServer{
		Name: "Enabled Radarr", Hostname: enabledHost, Port: enabledPort, APIKey: "k",
		QualityProfileID: 1, RootFolder: "/movies", MinimumAvailability: "released", SyncEnabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRadarrServer() (enabled) returned error: %v", err)
	}
	// A SyncEnabled server row pointed at this test's own httptest server must not outlive it --
	// a stray row left behind would make every later SyncRadarr call in this shared test
	// database fail trying to reach a port nothing is listening on anymore.
	t.Cleanup(func() { _ = servers.DeleteRadarrServer(context.Background(), enabledServer.ID) })

	disabledHost, disabledPort := splitTestServerURL(t, disabled.URL)
	disabledServer, err := servers.CreateRadarrServer(ctx, db.RadarrServer{
		Name: "Disabled Radarr", Hostname: disabledHost, Port: disabledPort, APIKey: "k",
		QualityProfileID: 1, RootFolder: "/movies", MinimumAvailability: "released", SyncEnabled: false,
	})
	if err != nil {
		t.Fatalf("CreateRadarrServer() (disabled) returned error: %v", err)
	}
	t.Cleanup(func() { _ = servers.DeleteRadarrServer(context.Background(), disabledServer.ID) })

	existingMedia, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, existingTMDBID, nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() (existing) returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, blocklistedTMDBID, nil, db.MediaStatusBlocklisted, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (blocklisted) returned error: %v", err)
	}

	if err := service.SyncRadarr(ctx); err != nil {
		t.Fatalf("SyncRadarr() returned error: %v", err)
	}

	created, err := mediaRepo.GetMediaByTMDBID(ctx, newTitleTMDBID, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() for the new title returned error: %v", err)
	}
	if created.Status != db.MediaStatusAvailable {
		t.Errorf("new title status = %v, want Available", created.Status)
	}

	promoted, err := mediaRepo.GetMediaByID(ctx, existingMedia.ID)
	if err != nil {
		t.Fatalf("GetMediaByID() for the existing title returned error: %v", err)
	}
	if promoted.Status != db.MediaStatusAvailable {
		t.Errorf("existing (Pending) title status = %v, want promoted to Available", promoted.Status)
	}

	stillBlocklisted, err := mediaRepo.GetMediaByTMDBID(ctx, blocklistedTMDBID, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() for the blocklisted title returned error: %v", err)
	}
	if stillBlocklisted.Status != db.MediaStatusBlocklisted {
		t.Errorf("blocklisted title status = %v, want untouched (still Blocklisted)", stillBlocklisted.Status)
	}
}

// TestMediaSyncService_SyncSonarr_RollsUpSeasonsToShowStatus covers the Sonarr side: season
// availability computed from Sonarr's own per-season episode-file statistics, rolled up to the
// show, matched against an existing Media row by TVDB id (not TMDB id -- Sonarr's series
// resource has no reliable TMDB id, see the package doc comment).
func TestMediaSyncService_SyncSonarr_RollsUpSeasonsToShowStatus(t *testing.T) {
	servers, mediaRepo, service := newMediaSyncTestDeps(t)
	ctx := context.Background()

	tmdbID := uniqueTMDBID()
	tvdbID := uniqueTMDBID()

	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v3/series" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprintf(w, `[
			{
				"id":1,"tvdbId":%d,"monitored":true,
				"seasons":[
					{"seasonNumber":0,"monitored":false,"statistics":{"episodeFileCount":0,"totalEpisodeCount":0}},
					{"seasonNumber":1,"monitored":true,"statistics":{"episodeFileCount":10,"totalEpisodeCount":10}},
					{"seasonNumber":2,"monitored":true,"statistics":{"episodeFileCount":0,"totalEpisodeCount":8}}
				]
			}
		]`, tvdbID)
	}))
	t.Cleanup(sonarr.Close)

	host, port := splitTestServerURL(t, sonarr.URL)
	sonarrServer, err := servers.CreateSonarrServer(ctx, db.SonarrServer{
		Name: "Enabled Sonarr", Hostname: host, Port: port, APIKey: "k",
		QualityProfileID: 1, RootFolder: "/tv", SeriesType: "standard", SyncEnabled: true,
	})
	if err != nil {
		t.Fatalf("CreateSonarrServer() returned error: %v", err)
	}
	// See the Radarr test's own comment on why a SyncEnabled row must not outlive its server.
	t.Cleanup(func() { _ = servers.DeleteSonarrServer(context.Background(), sonarrServer.ID) })

	media, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, tmdbID, &tvdbID, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	if err := service.SyncSonarr(ctx); err != nil {
		t.Fatalf("SyncSonarr() returned error: %v", err)
	}

	seasons, err := mediaRepo.GetSeasonsByMediaID(ctx, media.ID)
	if err != nil {
		t.Fatalf("GetSeasonsByMediaID() returned error: %v", err)
	}
	byNumber := make(map[int]db.MediaStatus, len(seasons))
	for _, s := range seasons {
		byNumber[s.SeasonNumber] = s.Status
	}
	if byNumber[1] != db.MediaStatusAvailable {
		t.Errorf("season 1 status = %v, want Available", byNumber[1])
	}
	if byNumber[2] != db.MediaStatusProcessing {
		t.Errorf("season 2 status = %v, want Processing", byNumber[2])
	}
	if _, ok := byNumber[0]; ok {
		t.Errorf("season 0 (specials) should not have been created at all, got status %v", byNumber[0])
	}

	// Show status rolls up from seasons 1/2 only (season 0 excluded): one Available, one
	// Processing -> PartiallyAvailable, per rollUpShowStatus's own rule.
	updated, err := mediaRepo.GetMediaByID(ctx, media.ID)
	if err != nil {
		t.Fatalf("GetMediaByID() returned error: %v", err)
	}
	if updated.Status != db.MediaStatusPartiallyAvailable {
		t.Errorf("show status = %v, want PartiallyAvailable", updated.Status)
	}
}
