//go:build integration

package integration

import (
	"context"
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

// fakePlexServer serves a canned /users/account.json for whatever token it's hit with, and a
// canned /api/users for the access-check path. Each test configures which (userID, machineID)
// pairs should be reported as having server access.
type fakePlexServer struct {
	*httptest.Server
	accounts map[string]plexAccountFixture // token -> account
	access   map[int]string                // plex user id -> machineIdentifier it has access to
}

type plexAccountFixture struct {
	id    int
	email string
}

func newFakePlexServer(t *testing.T) *fakePlexServer {
	t.Helper()
	f := &fakePlexServer{accounts: map[string]plexAccountFixture{}, access: map[int]string{}}

	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/account.json":
			token := r.Header.Get("X-Plex-Token")
			account, ok := f.accounts[token]
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"user":{"id":` + itoa(account.id) + `,"email":"` + account.email + `"}}`))
		case "/api/users":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(f.usersXML()))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.Server.Close)
	return f
}

func (f *fakePlexServer) usersXML() string {
	out := `<?xml version="1.0"?><MediaContainer>`
	for id, machineID := range f.access {
		out += `<User id="` + itoa(id) + `"><Server machineIdentifier="` + machineID + `"/></User>`
	}
	out += `</MediaContainer>`
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func newPlexTestDeps(t *testing.T) (*db.UserRepository, *auth.Service, *fakePlexServer) {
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

	// Plex's admin-bootstrap logic hardcodes id=1 as "the admin" (matching upstream's own
	// convention) -- that's only deterministic against a table with no prior rows. Unlike every
	// other integration test here, which tolerates leftover rows via uniqueEmail(), Plex tests
	// genuinely need a clean table. Safe to truncate: these tests run sequentially (no
	// t.Parallel), and every other test file creates its own fresh data regardless of what's
	// already in the table, so nothing here depends on rows still being present afterward.
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating users table: %v", err)
	}

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	plex := newFakePlexServer(t)

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	svc := auth.NewService(users, sessions, auth.WithPlexBaseURL(plex.URL))
	return users, svc, plex
}

func TestLoginWithPlex_BootstrapFirstUserBecomesAdmin(t *testing.T) {
	users, svc, plex := newPlexTestDeps(t)
	ctx := context.Background()

	plex.accounts["first-user-token"] = plexAccountFixture{id: 1001, email: uniqueEmail("plex-bootstrap")}

	user, sessionID, err := svc.LoginWithPlex(ctx, "first-user-token", auth.PlexLoginConfig{})
	if err != nil {
		t.Fatalf("LoginWithPlex() returned error: %v", err)
	}
	if sessionID == "" {
		t.Fatal("LoginWithPlex() returned an empty session id")
	}
	if !auth.HasAny(user.Permissions, auth.PermissionAdmin) {
		t.Errorf("bootstrap user permissions = %d, want PermissionAdmin set", user.Permissions)
	}
	if user.PlexID == nil || *user.PlexID != "1001" {
		t.Errorf("bootstrap user PlexID = %v, want 1001", user.PlexID)
	}

	reloaded, err := users.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloaded.UserType != db.UserTypePlex {
		t.Errorf("UserType = %q, want plex", reloaded.UserType)
	}
}

func TestLoginWithPlex_AccessGrantedAutoCreate(t *testing.T) {
	users, svc, plex := newPlexTestDeps(t)
	ctx := context.Background()

	adminEmail := uniqueEmail("plex-admin")
	plex.accounts["admin-token"] = plexAccountFixture{id: 1, email: adminEmail}
	admin, _, err := svc.LoginWithPlex(ctx, "admin-token", auth.PlexLoginConfig{})
	if err != nil {
		t.Fatalf("bootstrap LoginWithPlex() returned error: %v", err)
	}
	_ = admin

	plex.access[55] = "the-server"
	plex.accounts["friend-token"] = plexAccountFixture{id: 55, email: uniqueEmail("plex-friend")}

	user, _, err := svc.LoginWithPlex(ctx, "friend-token", auth.PlexLoginConfig{
		MachineID:          "the-server",
		AutoCreateAccounts: true,
		DefaultPermissions: 0,
	})
	if err != nil {
		t.Fatalf("LoginWithPlex() for a granted account returned error: %v", err)
	}
	if user.PlexID == nil || *user.PlexID != "55" {
		t.Errorf("PlexID = %v, want 55", user.PlexID)
	}

	if _, err := users.GetByPlexID(ctx, "55"); err != nil {
		t.Errorf("expected the account to actually be persisted: %v", err)
	}
}

func TestLoginWithPlex_AccessDeniedNoAutoCreate(t *testing.T) {
	_, svc, plex := newPlexTestDeps(t)
	ctx := context.Background()

	plex.accounts["admin-token"] = plexAccountFixture{id: 1, email: uniqueEmail("plex-admin2")}
	if _, _, err := svc.LoginWithPlex(ctx, "admin-token", auth.PlexLoginConfig{}); err != nil {
		t.Fatalf("bootstrap LoginWithPlex() returned error: %v", err)
	}

	plex.accounts["stranger-token"] = plexAccountFixture{id: 777, email: uniqueEmail("plex-stranger")}
	// No access entry for user 777, and auto-create not even enabled.

	_, _, err := svc.LoginWithPlex(ctx, "stranger-token", auth.PlexLoginConfig{MachineID: "the-server"})
	if !errors.Is(err, auth.ErrPlexAccessDenied) {
		t.Errorf("LoginWithPlex() for an unauthorized account = %v, want ErrPlexAccessDenied", err)
	}
}

func TestLoginWithPlex_ExistingUserReLogin(t *testing.T) {
	users, svc, plex := newPlexTestDeps(t)
	ctx := context.Background()

	plex.accounts["admin-token-v1"] = plexAccountFixture{id: 1, email: uniqueEmail("plex-relogin")}
	first, _, err := svc.LoginWithPlex(ctx, "admin-token-v1", auth.PlexLoginConfig{})
	if err != nil {
		t.Fatalf("first LoginWithPlex() returned error: %v", err)
	}

	// Same Plex account, new token (Plex tokens can change) -- must resolve to the same user,
	// not create a duplicate.
	plex.accounts["admin-token-v2"] = plexAccountFixture{id: 1, email: first.Email}
	second, _, err := svc.LoginWithPlex(ctx, "admin-token-v2", auth.PlexLoginConfig{})
	if err != nil {
		t.Fatalf("second LoginWithPlex() returned error: %v", err)
	}

	if second.ID != first.ID {
		t.Errorf("re-login resolved to a different user: got id %d, want %d", second.ID, first.ID)
	}

	reloaded, err := users.GetByID(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloaded.PlexToken == nil || *reloaded.PlexToken != "admin-token-v2" {
		t.Error("expected the stored Plex token to be refreshed to the latest login's token")
	}
}
