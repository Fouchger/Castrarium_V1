//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newMediaServerTestDeps(t *testing.T) *db.MediaServerRepository {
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

	return db.NewMediaServerRepository(pool)
}

func TestMediaServerRepository_RadarrCRUD(t *testing.T) {
	servers := newMediaServerTestDeps(t)
	ctx := context.Background()

	urlBase := "radarr"
	externalURL := "https://radarr.example.com"
	created, err := servers.CreateRadarrServer(ctx, db.RadarrServer{
		Name: "Main Radarr", Hostname: "radarr.local", Port: 7878, UseSSL: false, URLBase: &urlBase,
		APIKey: "secret-key", QualityProfileID: 1, RootFolder: "/movies",
		MinimumAvailability: "released", Tags: []int64{1, 2},
		PreventSearch: true, ExternalURL: &externalURL, TagRequests: true, SyncEnabled: true,
	})
	if err != nil {
		t.Fatalf("CreateRadarrServer() returned error: %v", err)
	}
	if created.Hostname != "radarr.local" || created.APIKey != "secret-key" {
		t.Errorf("CreateRadarrServer() = %+v", created)
	}
	// #267/#297/#299: PreventSearch/ExternalURL/TagRequests/SyncEnabled round-trip through the
	// same INSERT ... RETURNING the rest of this test already exercises -- a wrong column order
	// here would silently scramble these with an adjacent field instead of failing outright, so
	// assert them explicitly.
	if !created.PreventSearch {
		t.Errorf("CreateRadarrServer() PreventSearch = false, want true")
	}
	if created.ExternalURL == nil || *created.ExternalURL != externalURL {
		t.Errorf("CreateRadarrServer() ExternalURL = %v, want %q", created.ExternalURL, externalURL)
	}
	if !created.TagRequests {
		t.Errorf("CreateRadarrServer() TagRequests = false, want true")
	}
	if !created.SyncEnabled {
		t.Errorf("CreateRadarrServer() SyncEnabled = false, want true")
	}

	byID, err := servers.GetRadarrServerByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetRadarrServerByID() returned error: %v", err)
	}
	if byID.ID != created.ID {
		t.Errorf("GetRadarrServerByID() = %+v, want id %d", byID, created.ID)
	}

	list, err := servers.ListRadarrServers(ctx)
	if err != nil {
		t.Fatalf("ListRadarrServers() returned error: %v", err)
	}
	found := false
	for _, s := range list {
		if s.ID == created.ID {
			found = true
		}
	}
	if !found {
		t.Error("ListRadarrServers() didn't include the just-created server")
	}

	if err := servers.DeleteRadarrServer(ctx, created.ID); err != nil {
		t.Fatalf("DeleteRadarrServer() returned error: %v", err)
	}
	if _, err := servers.GetRadarrServerByID(ctx, created.ID); !errors.Is(err, db.ErrMediaServerNotFound) {
		t.Errorf("GetRadarrServerByID() after delete = %v, want ErrMediaServerNotFound", err)
	}
}

func TestMediaServerRepository_SonarrCRUD(t *testing.T) {
	servers := newMediaServerTestDeps(t)
	ctx := context.Background()

	langProfile := int64(1)
	externalURL := "https://sonarr.example.com"
	animeProfile := int64(3)
	animeLangProfile := int64(4)
	animeDirectory := "/anime"
	created, err := servers.CreateSonarrServer(ctx, db.SonarrServer{
		Name: "Main Sonarr", Hostname: "sonarr.local", Port: 8989, UseSSL: true,
		APIKey: "secret-key", QualityProfileID: 2, LanguageProfileID: &langProfile,
		RootFolder: "/tv", SeriesType: "standard", SeasonFolder: true,
		PreventSearch: true, ExternalURL: &externalURL, TagRequests: true,
		ActiveAnimeProfileID: &animeProfile, ActiveAnimeLanguageProfileID: &animeLangProfile,
		ActiveAnimeDirectory: &animeDirectory, AnimeSeriesType: "anime", AnimeTags: []int64{5, 6},
		SyncEnabled: true,
	})
	if err != nil {
		t.Fatalf("CreateSonarrServer() returned error: %v", err)
	}
	if created.Hostname != "sonarr.local" || created.LanguageProfileID == nil || *created.LanguageProfileID != 1 {
		t.Errorf("CreateSonarrServer() = %+v", created)
	}
	if !created.PreventSearch {
		t.Errorf("CreateSonarrServer() PreventSearch = false, want true")
	}
	if created.ExternalURL == nil || *created.ExternalURL != externalURL {
		t.Errorf("CreateSonarrServer() ExternalURL = %v, want %q", created.ExternalURL, externalURL)
	}
	if !created.TagRequests {
		t.Errorf("CreateSonarrServer() TagRequests = false, want true")
	}
	// #298.
	if created.ActiveAnimeProfileID == nil || *created.ActiveAnimeProfileID != animeProfile {
		t.Errorf("CreateSonarrServer() ActiveAnimeProfileID = %v, want %d", created.ActiveAnimeProfileID, animeProfile)
	}
	if created.ActiveAnimeLanguageProfileID == nil || *created.ActiveAnimeLanguageProfileID != animeLangProfile {
		t.Errorf("CreateSonarrServer() ActiveAnimeLanguageProfileID = %v, want %d", created.ActiveAnimeLanguageProfileID, animeLangProfile)
	}
	if created.ActiveAnimeDirectory == nil || *created.ActiveAnimeDirectory != animeDirectory {
		t.Errorf("CreateSonarrServer() ActiveAnimeDirectory = %v, want %q", created.ActiveAnimeDirectory, animeDirectory)
	}
	if created.AnimeSeriesType != "anime" {
		t.Errorf("CreateSonarrServer() AnimeSeriesType = %q, want %q", created.AnimeSeriesType, "anime")
	}
	if len(created.AnimeTags) != 2 || created.AnimeTags[0] != 5 || created.AnimeTags[1] != 6 {
		t.Errorf("CreateSonarrServer() AnimeTags = %v, want [5 6]", created.AnimeTags)
	}
	// #299.
	if !created.SyncEnabled {
		t.Errorf("CreateSonarrServer() SyncEnabled = false, want true")
	}

	byID, err := servers.GetSonarrServerByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetSonarrServerByID() returned error: %v", err)
	}
	if byID.ID != created.ID {
		t.Errorf("GetSonarrServerByID() = %+v, want id %d", byID, created.ID)
	}

	if err := servers.DeleteSonarrServer(ctx, created.ID); err != nil {
		t.Fatalf("DeleteSonarrServer() returned error: %v", err)
	}
	if _, err := servers.GetSonarrServerByID(ctx, created.ID); !errors.Is(err, db.ErrMediaServerNotFound) {
		t.Errorf("GetSonarrServerByID() after delete = %v, want ErrMediaServerNotFound", err)
	}
}

func TestMediaServerRepository_GetByID_NotFound(t *testing.T) {
	servers := newMediaServerTestDeps(t)
	if _, err := servers.GetRadarrServerByID(context.Background(), 999999999); !errors.Is(err, db.ErrMediaServerNotFound) {
		t.Fatalf("GetRadarrServerByID() for a nonexistent id = %v, want ErrMediaServerNotFound", err)
	}
	if _, err := servers.GetSonarrServerByID(context.Background(), 999999999); !errors.Is(err, db.ErrMediaServerNotFound) {
		t.Fatalf("GetSonarrServerByID() for a nonexistent id = %v, want ErrMediaServerNotFound", err)
	}
}

func TestMediaServerHandler_RequiresManageSettingsPermission(t *testing.T) {
	users, svc, generalSettings := newAuthTestDeps(t)
	servers := newMediaServerTestDeps(t)

	handler := &api.MediaServerHandler{Servers: servers}
	mux := http.NewServeMux()
	manageSettings := func(next http.HandlerFunc) http.HandlerFunc {
		return api.RequireAuth(svc, api.RequirePermission(next, auth.PermissionManageSettings))
	}
	authHandler := &api.AuthHandler{Auth: svc, Settings: generalSettings}
	mux.HandleFunc("POST /auth/local", authHandler.Login)
	mux.HandleFunc("GET /settings/radarr", manageSettings(handler.ListRadarrServers))
	mux.HandleFunc("POST /settings/radarr", manageSettings(handler.CreateRadarrServer))
	mux.HandleFunc("DELETE /settings/radarr/{id}", manageSettings(handler.DeleteRadarrServer))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// No session at all -- 401.
	resp, err := http.Get(srv.URL + "/settings/radarr")
	if err != nil {
		t.Fatalf("GET /settings/radarr: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /settings/radarr unauthenticated = %d, want 401", resp.StatusCode)
	}

	ctx := context.Background()
	plainEmail := uniqueEmail("settings-no-permission")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, plainEmail, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	client := srv.Client()
	client.Jar = jar
	loginBody, _ := json.Marshal(map[string]string{"email": plainEmail, "password": "hunter22"})
	loginResp, err := client.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	loginResp.Body.Close()

	// Authenticated, but no ManageSettings permission -- 403.
	forbidden, err := client.Get(srv.URL + "/settings/radarr")
	if err != nil {
		t.Fatalf("GET /settings/radarr: %v", err)
	}
	forbidden.Body.Close()
	if forbidden.StatusCode != http.StatusForbidden {
		t.Errorf("GET /settings/radarr without permission = %d, want 403", forbidden.StatusCode)
	}

	// Grant ManageSettings directly via the repository (bypassing #29's HTTP layer, out of
	// scope for this test) and retry the full create/list/delete flow end to end.
	admin := mustCreateTestUser(t, users, "settings-with-permission")
	if _, err := users.UpdateUser(ctx, admin.ID, nil, int64(auth.PermissionManageSettings)); err != nil {
		t.Fatalf("UpdateUser() granting ManageSettings returned error: %v", err)
	}

	adminJar, _ := cookiejar.New(nil)
	adminClient := srv.Client()
	adminClient.Jar = adminJar
	adminLoginBody, _ := json.Marshal(map[string]string{"email": admin.Email, "password": "whatever-password-1"})
	adminLoginResp, err := adminClient.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(adminLoginBody))
	if err != nil {
		t.Fatalf("POST /auth/local (admin): %v", err)
	}
	adminLoginResp.Body.Close()
	if adminLoginResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /auth/local (admin) status = %d, want 200", adminLoginResp.StatusCode)
	}

	createBody, _ := json.Marshal(map[string]any{
		"name": "Test Radarr", "hostname": "radarr.local", "port": 7878,
		"apiKey": "secret", "qualityProfileId": 1, "rootFolder": "/movies",
	})
	createResp, err := adminClient.Post(srv.URL+"/settings/radarr", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatalf("POST /settings/radarr: %v", err)
	}
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /settings/radarr status = %d, want 201", createResp.StatusCode)
	}
	var created db.RadarrServer
	if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
		t.Fatalf("decoding create response: %v", err)
	}

	listResp, err := adminClient.Get(srv.URL + "/settings/radarr")
	if err != nil {
		t.Fatalf("GET /settings/radarr: %v", err)
	}
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK {
		t.Errorf("GET /settings/radarr (admin) = %d, want 200", listResp.StatusCode)
	}
}
