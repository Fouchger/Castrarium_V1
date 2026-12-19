//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/watchhistory"
)

type watchHistoryTestDeps struct {
	users            *db.UserRepository
	media            *db.MediaRepository
	tautulliSettings *db.TautulliSettingsRepository
}

func newWatchHistoryTestDeps(t *testing.T) *watchHistoryTestDeps {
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
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE media, users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating watch-history tables: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE tautulli_settings SET hostname = '', port = 8181, use_ssl = false, url_base = '', api_key = '', external_url = '' WHERE id = 1"); err != nil {
		t.Fatalf("resetting tautulli settings: %v", err)
	}

	return &watchHistoryTestDeps{
		users:            db.NewUserRepository(pool),
		media:            db.NewMediaRepository(pool),
		tautulliSettings: db.NewTautulliSettingsRepository(pool),
	}
}

func TestWatchHistory_NoPlexAccountReturnsEmpty(t *testing.T) {
	deps := newWatchHistoryTestDeps(t)
	ctx := context.Background()

	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	localUser, err := deps.users.CreateLocalUser(ctx, uniqueEmail("watchhistory-local"), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	svc := watchhistory.NewService(deps.tautulliSettings, nil, deps.media)
	result, err := svc.GetRecentlyWatched(ctx, localUser)
	if err != nil {
		t.Fatalf("GetRecentlyWatched() returned error: %v", err)
	}
	if result.PlayCount != 0 || len(result.RecentlyWatched) != 0 {
		t.Errorf("GetRecentlyWatched() for a local account = %+v, want empty", result)
	}
}

func TestWatchHistory_TautulliNotConfiguredReturnsEmpty(t *testing.T) {
	deps := newWatchHistoryTestDeps(t)
	ctx := context.Background()

	plexUser, err := deps.users.CreatePlexUser(ctx, uniqueEmail("watchhistory-noconfig"), "plex-id-1", "plex-token-1", "", 0)
	if err != nil {
		t.Fatalf("CreatePlexUser() returned error: %v", err)
	}

	plexServer := auth.NewPlexServerClient("http://unused.invalid", "server-token")
	svc := watchhistory.NewService(deps.tautulliSettings, plexServer, deps.media)
	result, err := svc.GetRecentlyWatched(ctx, plexUser)
	if err != nil {
		t.Fatalf("GetRecentlyWatched() returned error: %v", err)
	}
	if result.PlayCount != 0 || len(result.RecentlyWatched) != 0 {
		t.Errorf("GetRecentlyWatched() with no Tautulli configured = %+v, want empty", result)
	}
}

func TestWatchHistory_ResolvesHistoryAgainstPlexAndMedia(t *testing.T) {
	deps := newWatchHistoryTestDeps(t)
	ctx := context.Background()

	plexUser, err := deps.users.CreatePlexUser(ctx, uniqueEmail("watchhistory-resolve"), "plex-id-2", "plex-token-2", "", 0)
	if err != nil {
		t.Fatalf("CreatePlexUser() returned error: %v", err)
	}

	trackedTMDBID := uniqueTMDBID()
	if _, err := deps.media.CreateMedia(ctx, db.MediaTypeMovie, trackedTMDBID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	tautulliServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("cmd") {
		case "get_user_watch_time_stats":
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":[{"total_plays":7}]}}`))
		case "get_history":
			if r.URL.Query().Get("start") != "0" {
				_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"data":[]}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"data":[
				{"rating_key":555,"media_type":"movie","title":"A Watched Movie"}
			]}}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer tautulliServer.Close()

	plexServerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/library/metadata/555" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[
			{"ratingKey":"555","type":"movie","title":"A Watched Movie","Guid":[{"id":"tmdb://` + itoa(int(trackedTMDBID)) + `"}]}
		]}}`))
	}))
	defer plexServerSrv.Close()

	tautulliHost, tautulliPort := splitTestServerURL(t, tautulliServer.URL)
	if _, err := deps.tautulliSettings.UpdateTautulliSettings(ctx, db.TautulliSettings{
		Hostname: tautulliHost, Port: tautulliPort, APIKey: "test-key", ExternalURL: "https://tautulli.example.com",
	}); err != nil {
		t.Fatalf("UpdateTautulliSettings() returned error: %v", err)
	}

	plexServer := auth.NewPlexServerClient(plexServerSrv.URL, "server-token")
	svc := watchhistory.NewService(deps.tautulliSettings, plexServer, deps.media)

	result, err := svc.GetRecentlyWatched(ctx, plexUser)
	if err != nil {
		t.Fatalf("GetRecentlyWatched() returned error: %v", err)
	}
	if result.PlayCount != 7 {
		t.Errorf("PlayCount = %d, want 7", result.PlayCount)
	}
	if len(result.RecentlyWatched) != 1 {
		t.Fatalf("RecentlyWatched = %+v, want exactly 1 item", result.RecentlyWatched)
	}
	item := result.RecentlyWatched[0]
	if item.TMDBID != int(trackedTMDBID) || item.MediaType != db.MediaTypeMovie {
		t.Errorf("item = %+v, want tmdbId=%d mediaType=movie", item, trackedTMDBID)
	}
	if item.Status == nil || *item.Status != db.MediaStatusAvailable {
		t.Errorf("item.Status = %v, want available (overlaid from the existing Media row)", item.Status)
	}
	if result.TautulliExternalURL != "https://tautulli.example.com" {
		t.Errorf("TautulliExternalURL = %q, want the configured external URL (#272)", result.TautulliExternalURL)
	}
}

func jsonRequest(t *testing.T, method, path string, body map[string]any) *http.Request {
	t.Helper()
	buf, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshaling request body: %v", err)
	}
	return httptest.NewRequest(method, path, bytes.NewReader(buf))
}

func TestTautulliSettingsHandler_GetUpdateTest(t *testing.T) {
	deps := newWatchHistoryTestDeps(t)

	tautulliServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("apikey") != "real-key" {
			_, _ = w.Write([]byte(`{"response":{"result":"error","message":"Invalid apikey"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":{}}}`))
	}))
	defer tautulliServer.Close()
	host, port := splitTestServerURL(t, tautulliServer.URL)

	handler := &api.TautulliSettingsHandler{Settings: deps.tautulliSettings}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /settings/tautulli", handler.Get)
	mux.HandleFunc("PUT /settings/tautulli", handler.Update)
	mux.HandleFunc("POST /settings/tautulli/test", handler.Test)

	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, jsonRequest(t, http.MethodPost, "/settings/tautulli/test", map[string]any{
		"hostname": host, "port": port, "apiKey": "wrong-key",
	}))
	var badResult struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(recBad.Body.Bytes(), &badResult); err != nil {
		t.Fatalf("decoding Test() response: %v", err)
	}
	if recBad.Code != http.StatusOK || badResult.OK {
		t.Fatalf("Test() with a wrong key = %d %+v, want 200 with ok:false", recBad.Code, badResult)
	}

	recUpdate := httptest.NewRecorder()
	mux.ServeHTTP(recUpdate, jsonRequest(t, http.MethodPut, "/settings/tautulli", map[string]any{
		"hostname": host, "port": port, "apiKey": "real-key", "externalUrl": "https://tautulli.example.com",
	}))
	if recUpdate.Code != http.StatusOK {
		t.Fatalf("Update() status = %d, body = %s", recUpdate.Code, recUpdate.Body.String())
	}

	recGet := httptest.NewRecorder()
	mux.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/settings/tautulli", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("Get() status = %d, body = %s", recGet.Code, recGet.Body.String())
	}
	var got db.TautulliSettings
	if err := json.Unmarshal(recGet.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding Get() response: %v", err)
	}
	if got.APIKey != "real-key" || got.Hostname != host {
		t.Errorf("Get() = %+v, want the just-saved hostname/apiKey", got)
	}
	if got.ExternalURL != "https://tautulli.example.com" {
		t.Errorf("Get().ExternalURL = %q, want the just-saved external URL (#272)", got.ExternalURL)
	}
}
