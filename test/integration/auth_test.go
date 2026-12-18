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
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func mustCookieJar(t *testing.T) *cookiejar.Jar {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New() returned error: %v", err)
	}
	return jar
}

func newAuthTestDeps(t *testing.T) (*db.UserRepository, *auth.Service, *db.GeneralSettingsRepository) {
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

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	return users, auth.NewService(users, sessions), db.NewGeneralSettingsRepository(pool)
}

func TestAuthService_LoginLogoutAuthenticate(t *testing.T) {
	users, svc, _ := newAuthTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("login-flow")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	if _, _, err := svc.Login(ctx, email, "wrong-password", "127.0.0.1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("Login() with wrong password = %v, want ErrInvalidCredentials", err)
	}

	user, sessionID, err := svc.Login(ctx, email, "hunter22", "127.0.0.1")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}
	if user.Email != email {
		t.Errorf("Login() user email = %q, want %q", user.Email, email)
	}

	authed, err := svc.Authenticate(ctx, sessionID)
	if err != nil {
		t.Fatalf("Authenticate() returned error: %v", err)
	}
	if authed.ID != user.ID {
		t.Errorf("Authenticate() returned id %d, want %d", authed.ID, user.ID)
	}

	if err := svc.Logout(ctx, sessionID); err != nil {
		t.Fatalf("Logout() returned error: %v", err)
	}

	if _, err := svc.Authenticate(ctx, sessionID); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("Authenticate() after Logout() = %v, want ErrInvalidCredentials", err)
	}
}

func TestAuthHandler_HTTPFlow(t *testing.T) {
	users, svc, generalSettings := newAuthTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("http-flow")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	handler := &api.AuthHandler{Auth: svc, Settings: generalSettings}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/local", handler.Login)
	mux.HandleFunc("GET /auth/me", api.RequireAuth(svc, handler.Me))
	mux.HandleFunc("POST /auth/logout", handler.Logout)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := srv.Client()
	client.Jar = mustCookieJar(t)

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "hunter22"})
	resp, err := client.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /auth/local status = %d, want 200", resp.StatusCode)
	}

	resp, err = client.Get(srv.URL + "/auth/me")
	if err != nil {
		t.Fatalf("GET /auth/me: %v", err)
	}
	var me struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil {
		t.Fatalf("decoding /auth/me response: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /auth/me status = %d, want 200", resp.StatusCode)
	}
	if me.Email != email {
		t.Errorf("/auth/me email = %q, want %q", me.Email, email)
	}

	resp, err = client.Post(srv.URL+"/auth/logout", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /auth/logout: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /auth/logout status = %d, want 204", resp.StatusCode)
	}

	resp, err = client.Get(srv.URL + "/auth/me")
	if err != nil {
		t.Fatalf("GET /auth/me after logout: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /auth/me after logout status = %d, want 401", resp.StatusCode)
	}
}

// TestAuthHandler_LocalLoginDisabledReturns403 pins down #152's gate: POST /auth/local must
// reject every attempt while GeneralSettings.LocalLogin is false, even with correct credentials.
func TestAuthHandler_LocalLoginDisabledReturns403(t *testing.T) {
	users, svc, generalSettings := newAuthTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("local-login-disabled")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	current, err := generalSettings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	current.LocalLogin = false
	if _, err := generalSettings.UpdateGeneralSettings(ctx, *current); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	t.Cleanup(func() {
		restored, err := generalSettings.GetGeneralSettings(context.Background())
		if err != nil {
			return
		}
		restored.LocalLogin = true
		_, _ = generalSettings.UpdateGeneralSettings(context.Background(), *restored)
	})

	handler := &api.AuthHandler{Auth: svc, Settings: generalSettings}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/local", handler.Login)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "hunter22"})
	resp, err := srv.Client().Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /auth/local with LocalLogin disabled status = %d, want 403", resp.StatusCode)
	}
}
