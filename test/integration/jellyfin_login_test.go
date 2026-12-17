//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

// fakeJellyfinServer serves canned responses for the login + Quick Connect endpoints. Each test
// configures which username/password pairs succeed and what account they resolve to.
type fakeJellyfinServer struct {
	*httptest.Server
	users              map[string]fakeJellyfinAccount // "username:password" -> account
	quickConnectResult *fakeJellyfinAccount           // non-nil once "authenticated"
}

type fakeJellyfinAccount struct {
	id              string
	isAdministrator bool
}

func newFakeJellyfinServer(t *testing.T) *fakeJellyfinServer {
	t.Helper()
	f := &fakeJellyfinServer{users: map[string]fakeJellyfinAccount{}}

	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/Users/AuthenticateByName":
			var body struct {
				Username string `json:"Username"`
				Pw       string `json:"Pw"`
			}
			_ = jsonDecode(r, &body)
			account, ok := f.users[body.Username+":"+body.Pw]
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeJellyfinAccountJSON(w, account, "login-token-"+account.id)
		case r.URL.Path == "/Auth/Keys" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/Auth/Keys" && r.Method == http.MethodGet:
			appName := r.URL.Query().Get("App")
			_ = appName
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Items":[{"AppName":"Castrarium","AccessToken":"admin-api-token"}]}`))
		case r.URL.Path == "/QuickConnect/Initiate":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Secret":"deadbeef01","Code":"654321"}`))
		case r.URL.Path == "/QuickConnect/Connect":
			w.Header().Set("Content-Type", "application/json")
			if f.quickConnectResult != nil {
				_, _ = w.Write([]byte(`{"Authenticated":true}`))
			} else {
				_, _ = w.Write([]byte(`{"Authenticated":false}`))
			}
		case r.URL.Path == "/Users/AuthenticateWithQuickConnect":
			if f.quickConnectResult == nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeJellyfinAccountJSON(w, *f.quickConnectResult, "qc-token-"+f.quickConnectResult.id)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.Server.Close)
	return f
}

func writeJellyfinAccountJSON(w http.ResponseWriter, account fakeJellyfinAccount, token string) {
	w.Header().Set("Content-Type", "application/json")
	isAdmin := "false"
	if account.isAdministrator {
		isAdmin = "true"
	}
	_, _ = w.Write([]byte(`{"User":{"Id":"` + account.id + `","Policy":{"IsAdministrator":` + isAdmin + `}},"AccessToken":"` + token + `"}`))
}

func jsonDecode(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func newJellyfinTestDeps(t *testing.T) (*db.UserRepository, *auth.Service, *fakeJellyfinServer) {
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

	// Jellyfin's admin-bootstrap, like Plex's, depends on a genuinely empty users table -- see
	// the same reasoning in plex_login_test.go's newPlexTestDeps.
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating users table: %v", err)
	}

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	jellyfin := newFakeJellyfinServer(t)

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	svc := auth.NewService(users, sessions)
	return users, svc, jellyfin
}

func testServerCfg(jellyfin *fakeJellyfinServer) auth.JellyfinServerConfig {
	return auth.JellyfinServerConfig{BaseURLOverride: jellyfin.URL}
}

func TestLoginWithJellyfin_BootstrapRequiresAdmin(t *testing.T) {
	_, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	jellyfin.users["alice:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: false}

	_, _, err := svc.LoginWithJellyfin(ctx, "alice", "hunter2", uniqueEmail("jf-bootstrap"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{})
	if !errors.Is(err, auth.ErrJellyfinNotAdmin) {
		t.Errorf("bootstrap with a non-admin account = %v, want ErrJellyfinNotAdmin", err)
	}
}

func TestLoginWithJellyfin_BootstrapAdminMintsAPIToken(t *testing.T) {
	users, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	jellyfin.users["admin:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: true}

	user, sessionID, err := svc.LoginWithJellyfin(ctx, "admin", "hunter2", uniqueEmail("jf-admin"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{})
	if err != nil {
		t.Fatalf("bootstrap LoginWithJellyfin() returned error: %v", err)
	}
	if sessionID == "" {
		t.Fatal("empty session id")
	}
	if !auth.HasAny(user.Permissions, auth.PermissionAdmin) {
		t.Errorf("bootstrap user permissions = %d, want PermissionAdmin set", user.Permissions)
	}
	if user.JellyfinAuthToken == nil || *user.JellyfinAuthToken != "admin-api-token" {
		t.Errorf("JellyfinAuthToken = %v, want the minted admin-api-token, not the login token", user.JellyfinAuthToken)
	}

	reloaded, err := users.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloaded.UserType != db.UserTypeJellyfin {
		t.Errorf("UserType = %q, want jellyfin", reloaded.UserType)
	}
}

func TestLoginWithJellyfin_BootstrapRequiresEmail(t *testing.T) {
	_, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	jellyfin.users["admin:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: true}

	_, _, err := svc.LoginWithJellyfin(ctx, "admin", "hunter2", "", "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{})
	if !errors.Is(err, auth.ErrJellyfinEmailRequired) {
		t.Errorf("bootstrap with no email = %v, want ErrJellyfinEmailRequired", err)
	}
}

func TestLoginWithJellyfin_AutoCreateAndReLogin(t *testing.T) {
	users, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	// Bootstrap first.
	jellyfin.users["admin:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: true}
	if _, _, err := svc.LoginWithJellyfin(ctx, "admin", "hunter2", uniqueEmail("jf-admin2"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{}); err != nil {
		t.Fatalf("bootstrap returned error: %v", err)
	}

	jellyfin.users["bob:hunter3"] = fakeJellyfinAccount{id: "j2", isAdministrator: false}
	email := uniqueEmail("jf-bob")

	first, _, err := svc.LoginWithJellyfin(ctx, "bob", "hunter3", email, "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{AutoCreateAccounts: true, DefaultPermissions: 0})
	if err != nil {
		t.Fatalf("auto-create LoginWithJellyfin() returned error: %v", err)
	}
	if first.JellyfinUserID == nil || *first.JellyfinUserID != "j2" {
		t.Errorf("JellyfinUserID = %v, want j2", first.JellyfinUserID)
	}

	// Re-login: same account, must resolve to the same user, token refreshed, no email needed
	// this time (already matched by jellyfin user id).
	second, _, err := svc.LoginWithJellyfin(ctx, "bob", "hunter3", "", "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{AutoCreateAccounts: true})
	if err != nil {
		t.Fatalf("re-login LoginWithJellyfin() returned error: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("re-login resolved to a different user: got %d, want %d", second.ID, first.ID)
	}

	reloaded, err := users.GetByID(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloaded.JellyfinAuthToken == nil || *reloaded.JellyfinAuthToken != "login-token-j2" {
		t.Error("expected the stored Jellyfin token to be refreshed")
	}
}

func TestLoginWithJellyfin_AccessDeniedNoAutoCreate(t *testing.T) {
	_, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	jellyfin.users["admin:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: true}
	if _, _, err := svc.LoginWithJellyfin(ctx, "admin", "hunter2", uniqueEmail("jf-admin3"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{}); err != nil {
		t.Fatalf("bootstrap returned error: %v", err)
	}

	jellyfin.users["carol:hunter4"] = fakeJellyfinAccount{id: "j3", isAdministrator: false}
	_, _, err := svc.LoginWithJellyfin(ctx, "carol", "hunter4", uniqueEmail("jf-carol"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{AutoCreateAccounts: false})
	if !errors.Is(err, auth.ErrJellyfinAccessDenied) {
		t.Errorf("login with auto-create disabled = %v, want ErrJellyfinAccessDenied", err)
	}
}

func TestLoginWithJellyfin_QuickConnectFlow(t *testing.T) {
	users, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	jellyfin.users["admin:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: true}
	if _, _, err := svc.LoginWithJellyfin(ctx, "admin", "hunter2", uniqueEmail("jf-admin4"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{}); err != nil {
		t.Fatalf("bootstrap returned error: %v", err)
	}

	secret, code, err := svc.InitiateJellyfinQuickConnect(ctx, testServerCfg(jellyfin))
	if err != nil {
		t.Fatalf("InitiateJellyfinQuickConnect() returned error: %v", err)
	}
	if secret == "" || code == "" {
		t.Fatal("InitiateJellyfinQuickConnect() returned an empty secret/code")
	}

	authenticated, err := svc.CheckJellyfinQuickConnect(ctx, secret, testServerCfg(jellyfin))
	if err != nil {
		t.Fatalf("CheckJellyfinQuickConnect() returned error: %v", err)
	}
	if authenticated {
		t.Error("CheckJellyfinQuickConnect() = true before approval, want false")
	}

	jellyfin.quickConnectResult = &fakeJellyfinAccount{id: "j4", isAdministrator: false}

	authenticated, err = svc.CheckJellyfinQuickConnect(ctx, secret, testServerCfg(jellyfin))
	if err != nil {
		t.Fatalf("CheckJellyfinQuickConnect() (after approval) returned error: %v", err)
	}
	if !authenticated {
		t.Error("CheckJellyfinQuickConnect() = false after approval, want true")
	}

	user, sessionID, err := svc.AuthenticateJellyfinQuickConnect(ctx, secret, uniqueEmail("jf-qc"), "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{AutoCreateAccounts: true})
	if err != nil {
		t.Fatalf("AuthenticateJellyfinQuickConnect() returned error: %v", err)
	}
	if sessionID == "" {
		t.Fatal("empty session id")
	}
	if user.JellyfinUserID == nil || *user.JellyfinUserID != "j4" {
		t.Errorf("JellyfinUserID = %v, want j4", user.JellyfinUserID)
	}

	if _, err := users.GetByJellyfinUserID(ctx, "j4"); err != nil {
		t.Errorf("expected the quick-connect account to actually be persisted: %v", err)
	}
}

func TestInitiateJellyfinQuickConnect_BlockedDuringBootstrap(t *testing.T) {
	_, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	_, _, err := svc.InitiateJellyfinQuickConnect(ctx, testServerCfg(jellyfin))
	if !errors.Is(err, auth.ErrQuickConnectDuringBootstrap) {
		t.Errorf("InitiateJellyfinQuickConnect() with no users yet = %v, want ErrQuickConnectDuringBootstrap", err)
	}
}

func TestJellyfinQuickConnect_NotSupportedOnEmby(t *testing.T) {
	_, svc, jellyfin := newJellyfinTestDeps(t)
	ctx := context.Background()

	jellyfin.users["admin:hunter2"] = fakeJellyfinAccount{id: "j1", isAdministrator: true}
	if _, _, err := svc.LoginWithJellyfin(ctx, "admin", "hunter2", uniqueEmail("jf-admin5"), "", "",
		testServerCfg(jellyfin), auth.JellyfinLoginConfig{}); err != nil {
		t.Fatalf("bootstrap returned error: %v", err)
	}

	embyCfg := testServerCfg(jellyfin)
	embyCfg.IsEmby = true

	_, _, err := svc.InitiateJellyfinQuickConnect(ctx, embyCfg)
	if !errors.Is(err, auth.ErrQuickConnectNotSupported) {
		t.Errorf("InitiateJellyfinQuickConnect() on an Emby config = %v, want ErrQuickConnectNotSupported", err)
	}
}
