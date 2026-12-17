//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/blocklist"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/metadata"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/requests"
)

// splitTestServerURL splits an httptest.Server's URL ("http://127.0.0.1:54321") into the
// hostname/port db.RadarrServer/db.SonarrServer expect separately.
func splitTestServerURL(t *testing.T, rawURL string) (string, int) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parsing test server URL: %v", err)
	}
	host, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("splitting host/port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parsing port: %v", err)
	}
	return host, port
}

type requestTestDeps struct {
	users              *db.UserRepository
	media              *db.MediaRepository
	reqs               *db.RequestRepository
	servers            *db.MediaServerRepository
	generalSettings    *db.GeneralSettingsRepository
	notificationAgents *db.NotificationAgentRepository
	blocklist          *db.BlocklistRepository
	radarrGotAdd       bool
	sonarrGotAdd       bool
	// radarrShouldFail makes the fake Radarr server's add-movie endpoint return 500 -- set by a
	// test (#100) to simulate a Radarr-side failure during ApproveRequest without touching TMDB.
	radarrShouldFail bool
	// radarrMovieExists/sonarrSeriesExists (#164) make the fake server's lookup endpoint report
	// the title as already in its library (a non-zero id), so RemoveFromService has something
	// to actually remove; radarrGotDelete/sonarrGotDelete record whether its DELETE endpoint was
	// actually called.
	radarrMovieExists  bool
	sonarrSeriesExists bool
	radarrGotDelete    bool
	sonarrGotDelete    bool
}

// testQuota is a convenience grouping for newRequestTestDeps' quota argument -- #153 moved the
// request quota from requests.QuotaConfig (a fixed constructor argument) to GeneralSettings
// columns read fresh per-call, so this helper now seeds those columns directly instead of
// passing the values into requests.NewService.
type testQuota struct {
	MovieLimit int
	MovieDays  int
	TVLimit    int
	TVDays     int
}

func newRequestTestDeps(t *testing.T, quota testQuota) (*requests.Service, *requestTestDeps, *httptest.Server, *httptest.Server) {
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

	// Every request-workflow test needs a clean slate for media/requests/configured servers --
	// unlike most integration tests here, which tolerate leftover rows via uniqueEmail(),
	// GetDefaultRadarrServer/GetDefaultSonarrServer has no ORDER BY, so a prior test's
	// "is_default=true" row (pointing at that test's now-closed fake server) could otherwise be
	// picked non-deterministically. Safe to truncate: these tests run sequentially within this
	// package, and every other test file creates its own fresh data regardless of what's
	// already in these tables, matching the same reasoning already used for the Plex/Jellyfin
	// bootstrap tests' "TRUNCATE TABLE users" (see plex_login_test.go). users is truncated too
	// (#154) -- watchlistsync_test.go's own watchlist-sync-enabled users would otherwise survive
	// across every later test in this file (and across repeated runs), and
	// internal/watchlistsync's own SyncAll processes every such leftover user it finds against
	// whatever well-known TMDB id a given test reuses, racing it against that test's own user for
	// the single non-declined request a title can have.
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE media_requests, season_requests, media, seasons, radarr_servers, sonarr_servers, notification_agents, blocklist, users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating request-workflow tables: %v", err)
	}

	deps := &requestTestDeps{
		users:              db.NewUserRepository(pool),
		media:              db.NewMediaRepository(pool),
		reqs:               db.NewRequestRepository(pool),
		servers:            db.NewMediaServerRepository(pool),
		generalSettings:    db.NewGeneralSettingsRepository(pool),
		notificationAgents: db.NewNotificationAgentRepository(pool),
		blocklist:          db.NewBlocklistRepository(pool),
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/movie/42":
			_, _ = w.Write([]byte(`{"id":42,"title":"Test Movie","release_date":"2020-05-01"}`))
		case "/movie/43":
			_, _ = w.Write([]byte(`{"id":43,"title":"Another Movie","release_date":"2021-06-01"}`))
		case "/movie/44":
			_, _ = w.Write([]byte(`{"id":44,"title":"Filter Test Movie","release_date":"2022-01-01"}`))
		case "/tv/45":
			_, _ = w.Write([]byte(`{"id":45,"name":"Filter Test Show","external_ids":{"tvdb_id":9998},"seasons":[
				{"season_number":1,"episode_count":6}
			]}`))
		case "/movie/46":
			_, _ = w.Write([]byte(`{"id":46,"title":"Sort Test Movie 1","release_date":"2022-02-01"}`))
		case "/movie/47":
			_, _ = w.Write([]byte(`{"id":47,"title":"Sort Test Movie 2","release_date":"2022-03-01"}`))
		case "/movie/48":
			_, _ = w.Write([]byte(`{"id":48,"title":"Sort Test Movie 3","release_date":"2022-04-01"}`))
		case "/tv/100":
			_, _ = w.Write([]byte(`{"id":100,"name":"Test Show","external_ids":{"tvdb_id":9999},"seasons":[
				{"season_number":0,"episode_count":3},
				{"season_number":1,"episode_count":10},
				{"season_number":2,"episode_count":8}
			]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(tmdb.Close)
	tmdbClient := metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key")

	radarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v3/movie/lookup":
			if deps.radarrMovieExists {
				_, _ = w.Write([]byte(`[{"id":777,"title":"Test Movie","tmdbId":42}]`))
			} else {
				_, _ = w.Write([]byte(`[{"id":0,"title":"Test Movie","tmdbId":42}]`))
			}
		case r.URL.Path == "/api/v3/movie" && r.Method == http.MethodPost:
			if deps.radarrShouldFail {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			deps.radarrGotAdd = true
			_, _ = w.Write([]byte(`{"id":500,"title":"Test Movie","tmdbId":42,"titleSlug":"test-movie-500"}`))
		case r.URL.Path == "/api/v3/movie/777" && r.Method == http.MethodDelete:
			deps.radarrGotDelete = true
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/api/v3/qualityProfile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"HD-1080p"},{"id":2,"name":"Ultra-HD"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(radarr.Close)

	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v3/series/lookup":
			if deps.sonarrSeriesExists {
				_, _ = w.Write([]byte(`[{"id":888,"title":"Test Show","tvdbId":9999}]`))
			} else {
				_, _ = w.Write([]byte(`[{"id":0,"title":"Test Show","tvdbId":9999}]`))
			}
		case r.URL.Path == "/api/v3/series" && r.Method == http.MethodPost:
			deps.sonarrGotAdd = true
			_, _ = w.Write([]byte(`{"id":600,"title":"Test Show","tvdbId":9999,"titleSlug":"test-show-600"}`))
		case r.URL.Path == "/api/v3/series/888" && r.Method == http.MethodDelete:
			deps.sonarrGotDelete = true
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/api/v3/qualityProfile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"HD-1080p"},{"id":2,"name":"Ultra-HD"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(sonarr.Close)

	radarrHost, radarrPort := splitTestServerURL(t, radarr.URL)
	if _, err := deps.servers.CreateRadarrServer(ctx, db.RadarrServer{
		Name: "Default Radarr", Hostname: radarrHost, Port: radarrPort,
		APIKey: "k", IsDefault: true, QualityProfileID: 1, RootFolder: "/movies", MinimumAvailability: "released",
	}); err != nil {
		t.Fatalf("CreateRadarrServer() returned error: %v", err)
	}
	sonarrHost, sonarrPort := splitTestServerURL(t, sonarr.URL)
	if _, err := deps.servers.CreateSonarrServer(ctx, db.SonarrServer{
		Name: "Default Sonarr", Hostname: sonarrHost, Port: sonarrPort,
		APIKey: "k", IsDefault: true, QualityProfileID: 1, RootFolder: "/tv", SeriesType: "standard", SeasonFolder: true,
	}); err != nil {
		t.Fatalf("CreateSonarrServer() returned error: %v", err)
	}

	// #153: seed the quota this test wants directly into general_settings, since
	// requests.NewService no longer takes a QuotaConfig -- checkQuota reads these columns fresh
	// on every call instead.
	if _, err := pool.Exec(ctx, "UPDATE general_settings SET movie_quota_limit = $1, movie_quota_days = $2, tv_quota_limit = $3, tv_quota_days = $4 WHERE id = 1",
		quota.MovieLimit, quota.MovieDays, quota.TVLimit, quota.TVDays); err != nil {
		t.Fatalf("seeding request quota settings: %v", err)
	}

	notifier := notifications.NewManager(deps.notificationAgents, nil)
	svc := requests.NewService(deps.media, deps.reqs, deps.users, deps.servers, tmdbClient, deps.generalSettings, notifier)
	return svc, deps, radarr, sonarr
}

func newRequestTestUser(t *testing.T, deps *requestTestDeps, label string, permissions int64) *db.User {
	t.Helper()
	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	user, err := deps.users.CreateLocalUser(context.Background(), uniqueEmail(label), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if permissions != 0 {
		if user, err = deps.users.UpdateUser(context.Background(), user.ID, nil, permissions); err != nil {
			t.Fatalf("UpdateUser() seeding permissions returned error: %v", err)
		}
	}
	return user
}

func TestCreateMovieRequest_AutoApprovedSendsToRadarr(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "movie-auto-approve", int64(auth.PermissionRequestMovie|auth.PermissionAutoApproveMovie))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if req.Status != db.MediaRequestStatusApproved {
		t.Errorf("Status = %v, want approved", req.Status)
	}
	if !deps.radarrGotAdd {
		t.Error("radarr never received the add-movie call")
	}

	media, err := deps.media.GetMediaByID(context.Background(), req.MediaID)
	if err != nil {
		t.Fatalf("GetMediaByID() returned error: %v", err)
	}
	if media.Status != db.MediaStatusProcessing {
		t.Errorf("media Status = %v, want processing", media.Status)
	}
	if media.ExternalServiceID == nil || *media.ExternalServiceID != 500 {
		t.Errorf("media ExternalServiceID = %v, want 500", media.ExternalServiceID)
	}
}

func TestCreateMovieRequest_PendingWithoutAutoApprove(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "movie-pending", int64(auth.PermissionRequestMovie))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if req.Status != db.MediaRequestStatusPending {
		t.Errorf("Status = %v, want pending", req.Status)
	}
	if deps.radarrGotAdd {
		t.Error("radarr received the add-movie call despite the request being pending")
	}
}

func TestCreateMovieRequest_NoPermissionDenied(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "movie-no-permission", 0)

	_, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if !errors.Is(err, requests.ErrPermissionDenied) {
		t.Fatalf("CreateMovieRequest() without permission = %v, want ErrPermissionDenied", err)
	}
}

func TestCreateMovieRequest_DuplicateRejected(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "movie-duplicate", int64(auth.PermissionRequestMovie))

	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("first CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42}); !errors.Is(err, requests.ErrDuplicateRequest) {
		t.Fatalf("second CreateMovieRequest() for the same movie = %v, want ErrDuplicateRequest", err)
	}
}

func TestCreateMovieRequest_QuotaExceeded(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{MovieLimit: 1, MovieDays: 7})
	requester := newRequestTestUser(t, deps, "movie-quota", int64(auth.PermissionRequestMovie))

	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("first CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 43}); !errors.Is(err, requests.ErrQuotaExceeded) {
		t.Fatalf("second CreateMovieRequest() past the quota = %v, want ErrQuotaExceeded", err)
	}
}

func TestCreateMovieRequest_ManageRequestsBypassesQuota(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{MovieLimit: 1, MovieDays: 7})
	requester := newRequestTestUser(t, deps, "movie-quota-bypass", int64(auth.PermissionManageRequests))

	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("first CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 43}); err != nil {
		t.Fatalf("second CreateMovieRequest() with ManageRequests returned error: %v, want quota bypassed", err)
	}
}

// #154: a declined request would normally be re-requestable (TestCreateMovieRequest_
// DuplicateRejected only blocks a non-declined existing request) -- but if it was an
// auto-request, re-requesting it is exactly what the watchlist-sync job would otherwise do on
// every subsequent sync pass. IsAutoRequest's own duplicate check exists to stop that.
func TestCreateMovieRequest_DeclinedAutoRequestNotReAutoRequested(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "movie-auto-declined", int64(auth.PermissionRequestMovie))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 43, IsAutoRequest: true})
	if err != nil {
		t.Fatalf("first CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.DeclineRequest(context.Background(), requester.ID, req.ID); err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}

	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 43, IsAutoRequest: true}); !errors.Is(err, requests.ErrDuplicateRequest) {
		t.Fatalf("re-auto-requesting a declined auto-request = %v, want ErrDuplicateRequest", err)
	}
	// A manual request (not from the sync job) for the same now-declined title is unaffected --
	// only auto-request-vs-auto-request is deduped this way.
	if _, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 43}); err != nil {
		t.Fatalf("manual re-request of a declined title returned error: %v, want it allowed", err)
	}
}

func TestCreateTVRequest_AllSeasonsExcludesSpecialsAndSendsToSonarr(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "tv-all-seasons", int64(auth.PermissionRequestTV|auth.PermissionAutoApproveTV))

	req, err := svc.CreateTVRequest(context.Background(), requester, requests.CreateTVRequestInput{TMDBID: 100, AllSeasons: true})
	if err != nil {
		t.Fatalf("CreateTVRequest() returned error: %v", err)
	}
	if req.Status != db.MediaRequestStatusApproved {
		t.Errorf("Status = %v, want approved", req.Status)
	}
	if !deps.sonarrGotAdd {
		t.Error("sonarr never received the add-series call")
	}

	seasonReqs, err := deps.reqs.ListSeasonRequestsByRequestID(context.Background(), req.ID)
	if err != nil {
		t.Fatalf("ListSeasonRequestsByRequestID() returned error: %v", err)
	}
	if len(seasonReqs) != 2 {
		t.Fatalf("season requests = %d, want 2 (season 0, the special, excluded)", len(seasonReqs))
	}
	for _, sr := range seasonReqs {
		if sr.SeasonNumber == 0 {
			t.Error("season 0 (a special) was requested despite the default excluding specials")
		}
	}
}

func TestCreateTVRequest_EnableSpecialEpisodesSettingIncludesSeasonZero(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "tv-special-episodes", int64(auth.PermissionRequestTV|auth.PermissionAutoApproveTV))
	ctx := context.Background()

	// VersionCheck/BackupRetentionDays are set explicitly on both calls below -- general_settings
	// is a true singleton shared across this whole package's tests, and UpdateGeneralSettings
	// always replaces every column, so omitting either would leave the row on its Go zero value
	// instead of its real default (migrations 0012/0013), affecting whichever test runs next.
	// #200/#199 each added a field after this test already existed.
	if _, err := deps.generalSettings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", EnableSpecialEpisodes: true, VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	t.Cleanup(func() {
		_, _ = deps.generalSettings.UpdateGeneralSettings(context.Background(), db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", EnableSpecialEpisodes: false, VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7})
	})

	req, err := svc.CreateTVRequest(ctx, requester, requests.CreateTVRequestInput{TMDBID: 100, AllSeasons: true})
	if err != nil {
		t.Fatalf("CreateTVRequest() returned error: %v", err)
	}

	seasonReqs, err := deps.reqs.ListSeasonRequestsByRequestID(ctx, req.ID)
	if err != nil {
		t.Fatalf("ListSeasonRequestsByRequestID() returned error: %v", err)
	}
	if len(seasonReqs) != 3 {
		t.Fatalf("season requests = %d, want 3 (season 0 included, since EnableSpecialEpisodes is now on)", len(seasonReqs))
	}
	foundSeasonZero := false
	for _, sr := range seasonReqs {
		if sr.SeasonNumber == 0 {
			foundSeasonZero = true
		}
	}
	if !foundSeasonZero {
		t.Error("season 0 (a special) was not requested despite EnableSpecialEpisodes being on")
	}
}

func TestCreateTVRequest_NoSeasonsAvailableWhenAlreadyRequested(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "tv-no-seasons", int64(auth.PermissionRequestTV))

	if _, err := svc.CreateTVRequest(context.Background(), requester, requests.CreateTVRequestInput{TMDBID: 100, Seasons: []int{1}}); err != nil {
		t.Fatalf("first CreateTVRequest() returned error: %v", err)
	}
	if _, err := svc.CreateTVRequest(context.Background(), requester, requests.CreateTVRequestInput{TMDBID: 100, Seasons: []int{1}}); !errors.Is(err, requests.ErrNoSeasonsAvailable) {
		t.Fatalf("second CreateTVRequest() for the same season = %v, want ErrNoSeasonsAvailable", err)
	}
}

// #154: TV's own equivalent of TestCreateMovieRequest_DeclinedAutoRequestNotReAutoRequested --
// a declined TV request's seasons aren't excluded by filterAlreadyRequestedOrAvailableSeasons
// (only non-declined requests populate that map), so without hasExistingAutoRequest's own check
// up front, every season would look freshly requestable again on each sync pass.
func TestCreateTVRequest_DeclinedAutoRequestNotReAutoRequested(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "tv-auto-declined", int64(auth.PermissionRequestTV))

	req, err := svc.CreateTVRequest(context.Background(), requester, requests.CreateTVRequestInput{TMDBID: 100, AllSeasons: true, IsAutoRequest: true})
	if err != nil {
		t.Fatalf("first CreateTVRequest() returned error: %v", err)
	}
	if _, err := svc.DeclineRequest(context.Background(), requester.ID, req.ID); err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}

	if _, err := svc.CreateTVRequest(context.Background(), requester, requests.CreateTVRequestInput{TMDBID: 100, AllSeasons: true, IsAutoRequest: true}); !errors.Is(err, requests.ErrDuplicateRequest) {
		t.Fatalf("re-auto-requesting a declined auto-request = %v, want ErrDuplicateRequest", err)
	}
	// A manual request for the same now-declined show is unaffected.
	if _, err := svc.CreateTVRequest(context.Background(), requester, requests.CreateTVRequestInput{TMDBID: 100, AllSeasons: true}); err != nil {
		t.Fatalf("manual re-request of a declined show returned error: %v, want it allowed", err)
	}
}

func TestApproveRequest_PendingBecomesApprovedAndSentToRadarr(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "approve-requester", int64(auth.PermissionRequestMovie))
	admin := newRequestTestUser(t, deps, "approve-admin", int64(auth.PermissionManageRequests))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if deps.radarrGotAdd {
		t.Fatal("radarr received the add-movie call before approval")
	}

	approved, err := svc.ApproveRequest(context.Background(), admin.ID, req.ID)
	if err != nil {
		t.Fatalf("ApproveRequest() returned error: %v", err)
	}
	if approved.Status != db.MediaRequestStatusApproved {
		t.Errorf("Status = %v, want approved", approved.Status)
	}
	if approved.ModifiedByID == nil || *approved.ModifiedByID != admin.ID {
		t.Errorf("ModifiedByID = %v, want %d", approved.ModifiedByID, admin.ID)
	}
	if !deps.radarrGotAdd {
		t.Error("radarr never received the add-movie call after approval")
	}
}

func TestDeclineRequest_PendingBecomesDeclined(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "decline-requester", int64(auth.PermissionRequestMovie))
	admin := newRequestTestUser(t, deps, "decline-admin", int64(auth.PermissionManageRequests))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}

	declined, err := svc.DeclineRequest(context.Background(), admin.ID, req.ID)
	if err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}
	if declined.Status != db.MediaRequestStatusDeclined {
		t.Errorf("Status = %v, want declined", declined.Status)
	}
	if deps.radarrGotAdd {
		t.Error("radarr received the add-movie call for a declined request")
	}
}

func TestApproveRequest_AlreadyDecidedRejected(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "already-decided-requester", int64(auth.PermissionRequestMovie))
	admin := newRequestTestUser(t, deps, "already-decided-admin", int64(auth.PermissionManageRequests))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.DeclineRequest(context.Background(), admin.ID, req.ID); err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}

	if _, err := svc.ApproveRequest(context.Background(), admin.ID, req.ID); !errors.Is(err, requests.ErrAlreadyDecided) {
		t.Fatalf("ApproveRequest() on an already-declined request = %v, want ErrAlreadyDecided", err)
	}
}

// TestApproveRequest_FailedSendLeavesRequestPendingForRetry pins down #100: a request whose
// Radarr/Sonarr send fails must stay Pending (and so be retryable with a plain ApproveRequest
// call) rather than getting stuck in Approved with no way back.
func TestApproveRequest_FailedSendLeavesRequestPendingForRetry(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	requester := newRequestTestUser(t, deps, "approve-retry-requester", int64(auth.PermissionRequestMovie))
	admin := newRequestTestUser(t, deps, "approve-retry-admin", int64(auth.PermissionManageRequests))

	req, err := svc.CreateMovieRequest(context.Background(), requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}

	deps.radarrShouldFail = true
	if _, err := svc.ApproveRequest(context.Background(), admin.ID, req.ID); err == nil {
		t.Fatal("ApproveRequest() with radarr failing = nil error, want an error")
	}

	stuck, err := deps.reqs.GetMediaRequestByID(context.Background(), req.ID)
	if err != nil {
		t.Fatalf("GetMediaRequestByID() returned error: %v", err)
	}
	if stuck.Status != db.MediaRequestStatusPending {
		t.Fatalf("Status after a failed send = %v, want still pending (#100)", stuck.Status)
	}

	deps.radarrShouldFail = false
	approved, err := svc.ApproveRequest(context.Background(), admin.ID, req.ID)
	if err != nil {
		t.Fatalf("retrying ApproveRequest() after the transient failure clears returned error: %v", err)
	}
	if approved.Status != db.MediaRequestStatusApproved {
		t.Errorf("Status = %v, want approved", approved.Status)
	}
	if !deps.radarrGotAdd {
		t.Error("radarr never received the add-movie call on retry")
	}
}

// TestCreateMovieRequest_NotifiesConfiguredWebhook is #50's end-to-end proof that an admin-
// configured, enabled agent actually receives a notification -- not just that settings persist
// (#49 already proved that pattern for GeneralSettings; this is the same proof for
// NotificationAgentConfig).
func TestCreateMovieRequest_NotifiesConfiguredWebhook(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})

	var gotNotification bool
	var gotBody map[string]any
	webhookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotNotification = true
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookServer.Close()

	ctx := context.Background()
	if _, err := deps.notificationAgents.Upsert(ctx, db.NotificationAgentConfig{
		Type: db.NotificationAgentWebhook, Enabled: true, Options: map[string]string{"url": webhookServer.URL},
	}); err != nil {
		t.Fatalf("Upsert() returned error: %v", err)
	}

	requester := newRequestTestUser(t, deps, "movie-notify-auto-approve", int64(auth.PermissionRequestMovie|auth.PermissionAutoApproveMovie))
	if _, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}

	if !gotNotification {
		t.Fatal("the configured webhook never received a notification")
	}
	if gotBody["subject"] != "Test Movie" {
		t.Errorf("notification subject = %v, want %q", gotBody["subject"], "Test Movie")
	}
	if gotBody["notificationType"] != string(notifications.EventMediaAutoApproved) {
		t.Errorf("notificationType = %v, want %q", gotBody["notificationType"], notifications.EventMediaAutoApproved)
	}
}

// TestCreateMovieRequest_BlocklistedTitleRejectedThenAllowedAfterUnblock is #51's own
// verification criterion: block a title, confirm a request attempt is rejected, unblock,
// confirm it's requestable again.
func TestCreateMovieRequest_BlocklistedTitleRejectedThenAllowedAfterUnblock(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	blocklistSvc := blocklist.NewService(deps.blocklist, deps.media)
	ctx := context.Background()

	admin := newRequestTestUser(t, deps, "blocklist-admin", int64(auth.PermissionManageBlocklist))
	requester := newRequestTestUser(t, deps, "blocklist-requester", int64(auth.PermissionRequestMovie))

	if _, err := blocklistSvc.Block(ctx, admin, 42, db.MediaTypeMovie, nil); err != nil {
		t.Fatalf("Block() returned error: %v", err)
	}

	if _, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42}); !errors.Is(err, requests.ErrMediaBlocklisted) {
		t.Fatalf("CreateMovieRequest() on a blocklisted title = %v, want ErrMediaBlocklisted", err)
	}

	if err := blocklistSvc.Unblock(ctx, admin, 42, db.MediaTypeMovie); err != nil {
		t.Fatalf("Unblock() returned error: %v", err)
	}

	if _, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("CreateMovieRequest() after unblock returned error: %v, want success", err)
	}
}

func TestListRequests_ReturnsEveryRequestOrScopedToOneUser(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requesterA := newRequestTestUser(t, deps, "list-all-a", int64(auth.PermissionRequestMovie))
	requesterB := newRequestTestUser(t, deps, "list-all-b", int64(auth.PermissionRequestMovie))

	if _, err := svc.CreateMovieRequest(ctx, requesterA, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("CreateMovieRequest() (a) returned error: %v", err)
	}
	if _, err := svc.CreateMovieRequest(ctx, requesterB, requests.CreateMovieRequestInput{TMDBID: 43}); err != nil {
		t.Fatalf("CreateMovieRequest() (b) returned error: %v", err)
	}

	all, err := svc.ListRequests(ctx, requests.ListRequestsOptions{})
	if err != nil {
		t.Fatalf("ListRequests() returned error: %v", err)
	}
	if len(all.Results) != 2 || all.Total != 2 {
		t.Fatalf("ListRequests() = %d results (total %d), want 2 (total 2)", len(all.Results), all.Total)
	}

	// Setting RequestedByID, unlike the zero-value options above, scopes to one requester --
	// the HTTP layer's job for a caller without ManageRequests/RequestView.
	onlyA, err := svc.ListRequests(ctx, requests.ListRequestsOptions{RequestedByID: &requesterA.ID})
	if err != nil {
		t.Fatalf("ListRequests(RequestedByID) returned error: %v", err)
	}
	if len(onlyA.Results) != 1 || onlyA.Total != 1 || onlyA.Results[0].RequestedByID != requesterA.ID {
		t.Errorf("ListRequests(RequestedByID=a) = %+v, want exactly requesterA's one request", onlyA.Results)
	}
}

func TestListRequests_FiltersByMediaTypeAndStatus(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	// Deliberately no PermissionManageRequests/AutoApprove -- the movie request must land as
	// Pending (not auto-approved) so DeclineRequest below has something to actually decide.
	requester := newRequestTestUser(t, deps, "list-filter", int64(auth.PermissionRequestMovie|auth.PermissionRequestTV))

	movieReq, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 44})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.CreateTVRequest(ctx, requester, requests.CreateTVRequestInput{TMDBID: 45, AllSeasons: true}); err != nil {
		t.Fatalf("CreateTVRequest() returned error: %v", err)
	}
	if _, err := svc.DeclineRequest(ctx, requester.ID, movieReq.ID); err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}

	movieType := db.MediaTypeMovie
	byType, err := svc.ListRequests(ctx, requests.ListRequestsOptions{MediaType: &movieType})
	if err != nil {
		t.Fatalf("ListRequests(MediaType=movie) returned error: %v", err)
	}
	if len(byType.Results) != 1 || byType.Results[0].MediaType != db.MediaTypeMovie {
		t.Errorf("ListRequests(MediaType=movie) = %+v, want exactly the one movie request", byType.Results)
	}

	declined := db.MediaRequestStatusDeclined
	byStatus, err := svc.ListRequests(ctx, requests.ListRequestsOptions{Status: &declined})
	if err != nil {
		t.Fatalf("ListRequests(Status=declined) returned error: %v", err)
	}
	if len(byStatus.Results) != 1 || byStatus.Results[0].ID != movieReq.ID {
		t.Errorf("ListRequests(Status=declined) = %+v, want exactly the declined movie request", byStatus.Results)
	}
}

func TestListRequests_SortsAndPaginates(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "list-sort-page", int64(auth.PermissionRequestMovie))

	var ids []int64
	for _, tmdbID := range []int64{46, 47, 48} {
		req, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: tmdbID})
		if err != nil {
			t.Fatalf("CreateMovieRequest(%d) returned error: %v", tmdbID, err)
		}
		ids = append(ids, req.ID)
	}

	// Oldest first (ascending createdAt) should return them in the order they were created.
	ascending, err := svc.ListRequests(ctx, requests.ListRequestsOptions{SortBy: "createdAt", Descending: false})
	if err != nil {
		t.Fatalf("ListRequests(ascending) returned error: %v", err)
	}
	if len(ascending.Results) != 3 || ascending.Results[0].ID != ids[0] || ascending.Results[2].ID != ids[2] {
		t.Fatalf("ListRequests(ascending) order = %+v, want %v in that order", ascending.Results, ids)
	}

	// Take 2, Skip 1 against that same ascending order should return the 2nd and 3rd.
	page, err := svc.ListRequests(ctx, requests.ListRequestsOptions{SortBy: "createdAt", Descending: false, Take: 2, Skip: 1})
	if err != nil {
		t.Fatalf("ListRequests(paginated) returned error: %v", err)
	}
	if page.Total != 3 {
		t.Errorf("ListRequests(paginated).Total = %d, want 3 (the total ignores Take/Skip)", page.Total)
	}
	if len(page.Results) != 2 || page.Results[0].ID != ids[1] || page.Results[1].ID != ids[2] {
		t.Fatalf("ListRequests(Take=2, Skip=1) = %+v, want [%d, %d]", page.Results, ids[1], ids[2])
	}
}

func TestViewRequests_EnrichesMediaAndUsers(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "view-requests-movie", int64(auth.PermissionRequestMovie))
	approver := newRequestTestUser(t, deps, "view-requests-approver", int64(auth.PermissionManageRequests))

	req, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if _, err := svc.DeclineRequest(ctx, approver.ID, req.ID); err != nil {
		t.Fatalf("DeclineRequest() returned error: %v", err)
	}
	declined, err := deps.reqs.GetMediaRequestByID(ctx, req.ID)
	if err != nil {
		t.Fatalf("GetMediaRequestByID() returned error: %v", err)
	}

	views, err := svc.ViewRequests(ctx, []*db.MediaRequest{declined})
	if err != nil {
		t.Fatalf("ViewRequests() returned error: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("ViewRequests() = %d views, want 1", len(views))
	}
	view := views[0]
	if view.Media.Title != "Test Movie" {
		t.Errorf("Media.Title = %q, want %q", view.Media.Title, "Test Movie")
	}
	if view.RequestedBy.ID != requester.ID || view.RequestedBy.DisplayName != requester.Email {
		t.Errorf("RequestedBy = %+v, want id %d / displayName %q", view.RequestedBy, requester.ID, requester.Email)
	}
	if view.ModifiedBy == nil || view.ModifiedBy.ID != approver.ID {
		t.Errorf("ModifiedBy = %+v, want approver %d", view.ModifiedBy, approver.ID)
	}
}

func TestViewRequests_DedupesRepeatedTMDBLookups(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "view-requests-tv", int64(auth.PermissionRequestTV))

	// Two separate season requests against the same show (two separate CreateTVRequest calls,
	// since CreateMediaRequest is one row per call here) should still only cost one TMDB lookup
	// -- ViewRequests' own cache is what this pins down, not just "it returns correct data."
	first, err := svc.CreateTVRequest(ctx, requester, requests.CreateTVRequestInput{TMDBID: 100, Seasons: []int{1}})
	if err != nil {
		t.Fatalf("CreateTVRequest() (season 1) returned error: %v", err)
	}
	second, err := svc.CreateTVRequest(ctx, requester, requests.CreateTVRequestInput{TMDBID: 100, Seasons: []int{2}})
	if err != nil {
		t.Fatalf("CreateTVRequest() (season 2) returned error: %v", err)
	}

	views, err := svc.ViewRequests(ctx, []*db.MediaRequest{first, second})
	if err != nil {
		t.Fatalf("ViewRequests() returned error: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("ViewRequests() = %d views, want 2", len(views))
	}
	for i, view := range views {
		if view.Media.Name != "Test Show" {
			t.Errorf("views[%d].Media.Name = %q, want %q", i, view.Media.Name, "Test Show")
		}
	}
}

func TestDeleteRequest_RemovesRow(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "delete-request", int64(auth.PermissionRequestMovie))

	req, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}

	if err := svc.DeleteRequest(ctx, req.ID); err != nil {
		t.Fatalf("DeleteRequest() returned error: %v", err)
	}
	if _, err := deps.reqs.GetMediaRequestByID(ctx, req.ID); !errors.Is(err, db.ErrMediaRequestNotFound) {
		t.Errorf("GetMediaRequestByID() after delete = %v, want db.ErrMediaRequestNotFound", err)
	}
}

func TestDeleteRequest_NotFound(t *testing.T) {
	svc, _, _, _ := newRequestTestDeps(t, testQuota{})
	if err := svc.DeleteRequest(context.Background(), 999999999); !errors.Is(err, db.ErrMediaRequestNotFound) {
		t.Fatalf("DeleteRequest() for a nonexistent id = %v, want db.ErrMediaRequestNotFound", err)
	}
}

func TestViewRequests_SurvivesOneBadTMDBLookup(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "view-requests-bad-tmdb", int64(auth.PermissionRequestMovie))

	good, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() (good) returned error: %v", err)
	}
	// 9999999 has no stub on the fake TMDB server (falls through to its 404 default case) --
	// simulates a title removed from TMDB, or a transient lookup failure.
	media, err := deps.media.CreateMedia(ctx, db.MediaTypeMovie, 9999999, nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() (bad tmdb id) returned error: %v", err)
	}
	bad, err := deps.reqs.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: media.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeMovie, Status: db.MediaRequestStatusPending,
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() (bad tmdb id) returned error: %v", err)
	}

	views, err := svc.ViewRequests(ctx, []*db.MediaRequest{good, bad})
	if err != nil {
		t.Fatalf("ViewRequests() returned error: %v, want a graceful fallback instead of failing the whole list", err)
	}
	if len(views) != 2 {
		t.Fatalf("ViewRequests() = %d views, want 2", len(views))
	}
	if views[0].Media.Title != "Test Movie" {
		t.Errorf("views[0].Media.Title = %q, want %q (the good lookup shouldn't be affected)", views[0].Media.Title, "Test Movie")
	}
	if views[1].Media.Title != "" || views[1].Media.ID != 9999999 {
		t.Errorf("views[1].Media = %+v, want an empty title with ID 9999999 (the graceful fallback)", views[1].Media)
	}
}

func TestViewRequests_ResolvesProfileName(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "profile-name", int64(auth.PermissionRequestMovie))

	// CreateMovieRequest resolves ServerID/ProfileID from the configured default Radarr server
	// (movie.go's resolveMovieTarget) at creation time, before any approval happens -- so a
	// still-Pending request already has them set, matching QualityProfileID: 1 from
	// newRequestTestDeps' own CreateRadarrServer call.
	req, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if req.ServerID == nil || req.ProfileID == nil {
		t.Fatalf("CreateMovieRequest() = %+v, want ServerID/ProfileID both resolved", req)
	}

	views, err := svc.ViewRequests(ctx, []*db.MediaRequest{req})
	if err != nil {
		t.Fatalf("ViewRequests() returned error: %v", err)
	}
	if views[0].ProfileName != "HD-1080p" {
		t.Errorf("ProfileName = %q, want %q (id 1 on the fake Radarr server's quality profile list)", views[0].ProfileName, "HD-1080p")
	}
}

func TestRemoveFromService_RemovesMovieAndSeriesFromRadarrSonarr(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "remove-service", int64(auth.PermissionRequestMovie|auth.PermissionRequestTV))

	deps.radarrMovieExists = true
	movieReq, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if err := svc.RemoveFromService(ctx, movieReq.ID, false); err != nil {
		t.Fatalf("RemoveFromService(movie) returned error: %v", err)
	}
	if !deps.radarrGotDelete {
		t.Error("RemoveFromService(movie) never called the fake Radarr server's DELETE endpoint")
	}

	deps.sonarrSeriesExists = true
	tvReq, err := svc.CreateTVRequest(ctx, requester, requests.CreateTVRequestInput{TMDBID: 100, AllSeasons: true})
	if err != nil {
		t.Fatalf("CreateTVRequest() returned error: %v", err)
	}
	if err := svc.RemoveFromService(ctx, tvReq.ID, false); err != nil {
		t.Fatalf("RemoveFromService(tv) returned error: %v", err)
	}
	if !deps.sonarrGotDelete {
		t.Error("RemoveFromService(tv) never called the fake Sonarr server's DELETE endpoint")
	}
}

func TestRemoveFromService_NoServiceRecordWhenNeverAdded(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	ctx := context.Background()
	requester := newRequestTestUser(t, deps, "remove-never-added", int64(auth.PermissionRequestMovie))

	// deps.radarrMovieExists stays false -- the fake lookup endpoint reports id:0, matching a
	// title that was requested but never actually added to Radarr's own library.
	req, err := svc.CreateMovieRequest(ctx, requester, requests.CreateMovieRequestInput{TMDBID: 42})
	if err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}
	if err := svc.RemoveFromService(ctx, req.ID, false); !errors.Is(err, requests.ErrNoServiceRecord) {
		t.Errorf("RemoveFromService() = %v, want ErrNoServiceRecord", err)
	}
}

func TestGetUserQuota_UnlimitedWhenNoQuotaConfigured(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{})
	target := newRequestTestUser(t, deps, "quota-unlimited", 0)

	quota, err := svc.GetUserQuota(context.Background(), target)
	if err != nil {
		t.Fatalf("GetUserQuota() returned error: %v", err)
	}
	if quota.Movie.Limit != 0 || quota.Movie.Restricted || quota.TV.Limit != 0 || quota.TV.Restricted {
		t.Errorf("GetUserQuota() with no quota configured = %+v, want both unlimited (Limit 0, not restricted)", quota)
	}
}

func TestGetUserQuota_ComputesUsedAndRemaining(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{MovieLimit: 2, MovieDays: 7})
	target := newRequestTestUser(t, deps, "quota-used", int64(auth.PermissionRequestMovie))

	if _, err := svc.CreateMovieRequest(context.Background(), target, requests.CreateMovieRequestInput{TMDBID: 42}); err != nil {
		t.Fatalf("CreateMovieRequest() returned error: %v", err)
	}

	quota, err := svc.GetUserQuota(context.Background(), target)
	if err != nil {
		t.Fatalf("GetUserQuota() returned error: %v", err)
	}
	if quota.Movie.Limit != 2 || quota.Movie.Used != 1 || quota.Movie.Remaining != 1 || quota.Movie.Restricted {
		t.Errorf("GetUserQuota() after 1 of 2 = %+v, want Limit 2, Used 1, Remaining 1, not restricted", quota.Movie)
	}

	if _, err := svc.CreateMovieRequest(context.Background(), target, requests.CreateMovieRequestInput{TMDBID: 43}); err != nil {
		t.Fatalf("second CreateMovieRequest() returned error: %v", err)
	}
	quota, err = svc.GetUserQuota(context.Background(), target)
	if err != nil {
		t.Fatalf("GetUserQuota() returned error: %v", err)
	}
	if quota.Movie.Used != 2 || quota.Movie.Remaining != 0 || !quota.Movie.Restricted {
		t.Errorf("GetUserQuota() after 2 of 2 = %+v, want Used 2, Remaining 0, restricted", quota.Movie)
	}
}

func TestGetUserQuota_ManageUsersTargetAlwaysUnlimited(t *testing.T) {
	svc, deps, _, _ := newRequestTestDeps(t, testQuota{MovieLimit: 1, MovieDays: 7, TVLimit: 1, TVDays: 7})
	admin := newRequestTestUser(t, deps, "quota-admin-target", int64(auth.PermissionManageUsers))

	quota, err := svc.GetUserQuota(context.Background(), admin)
	if err != nil {
		t.Fatalf("GetUserQuota() returned error: %v", err)
	}
	if quota.Movie.Limit != 0 || quota.TV.Limit != 0 {
		t.Errorf("GetUserQuota() for a ManageUsers-holding target = %+v, want both unlimited regardless of the configured quota", quota)
	}
}

// TestRequestHandler_Quota_SelfAllowedOthersNeedBothPermissions pins down #169's own permission
// check: a user can always see their own quota, but seeing someone else's needs *both*
// ManageUsers and ManageRequests (an "and", not the usual "or" most /user/{id}/... routes use).
func TestRequestHandler_Quota_SelfAllowedOthersNeedBothPermissions(t *testing.T) {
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
	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	users := db.NewUserRepository(pool)
	generalSettings := db.NewGeneralSettingsRepository(pool)
	authSvc := auth.NewService(users, cache.NewSessionStore(redisClient, time.Minute))
	requestSvc := requests.NewService(db.NewMediaRepository(pool), db.NewRequestRepository(pool), users, db.NewMediaServerRepository(pool), metadata.NewTMDBClient(""), generalSettings, notifications.NewManager(db.NewNotificationAgentRepository(pool), nil))

	authHandler := &api.AuthHandler{Auth: authSvc, Settings: generalSettings}
	requestHandler := &api.RequestHandler{Requests: requestSvc, Auth: authSvc}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/local", authHandler.Login)
	mux.HandleFunc("GET /user/{id}/quota", api.RequireAuth(authSvc, requestHandler.Quota))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	self, err := users.CreateLocalUser(ctx, uniqueEmail("quota-http-self"), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser(self) returned error: %v", err)
	}
	other, err := users.CreateLocalUser(ctx, uniqueEmail("quota-http-other"), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser(other) returned error: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	client := srv.Client()
	client.Jar = jar
	loginBody, _ := json.Marshal(map[string]string{"email": self.Email, "password": "whatever-password-1"})
	loginResp, err := client.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	loginResp.Body.Close()

	selfResp, err := client.Get(srv.URL + "/user/" + strconv.FormatInt(self.ID, 10) + "/quota")
	if err != nil {
		t.Fatalf("GET /user/{id}/quota (self): %v", err)
	}
	selfResp.Body.Close()
	if selfResp.StatusCode != http.StatusOK {
		t.Errorf("GET /user/{id}/quota for self = %d, want 200", selfResp.StatusCode)
	}

	otherResp, err := client.Get(srv.URL + "/user/" + strconv.FormatInt(other.ID, 10) + "/quota")
	if err != nil {
		t.Fatalf("GET /user/{id}/quota (other, no permission): %v", err)
	}
	otherResp.Body.Close()
	if otherResp.StatusCode != http.StatusForbidden {
		t.Errorf("GET /user/{id}/quota for another user with no permission = %d, want 403", otherResp.StatusCode)
	}

	// Grant ManageUsers alone -- still not enough, the check is an "and".
	if _, err := users.UpdateUser(ctx, self.ID, nil, int64(auth.PermissionManageUsers)); err != nil {
		t.Fatalf("UpdateUser() granting ManageUsers returned error: %v", err)
	}
	stillForbidden, err := client.Get(srv.URL + "/user/" + strconv.FormatInt(other.ID, 10) + "/quota")
	if err != nil {
		t.Fatalf("GET /user/{id}/quota (other, ManageUsers only): %v", err)
	}
	stillForbidden.Body.Close()
	if stillForbidden.StatusCode != http.StatusForbidden {
		t.Errorf("GET /user/{id}/quota for another user with only ManageUsers = %d, want 403 (needs ManageRequests too)", stillForbidden.StatusCode)
	}

	// Grant both -- now allowed.
	if _, err := users.UpdateUser(ctx, self.ID, nil, int64(auth.PermissionManageUsers|auth.PermissionManageRequests)); err != nil {
		t.Fatalf("UpdateUser() granting both permissions returned error: %v", err)
	}
	allowedResp, err := client.Get(srv.URL + "/user/" + strconv.FormatInt(other.ID, 10) + "/quota")
	if err != nil {
		t.Fatalf("GET /user/{id}/quota (other, both permissions): %v", err)
	}
	allowedResp.Body.Close()
	if allowedResp.StatusCode != http.StatusOK {
		t.Errorf("GET /user/{id}/quota for another user with both ManageUsers and ManageRequests = %d, want 200", allowedResp.StatusCode)
	}
}
