//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newLocalBootstrapTestDeps(t *testing.T) (*db.UserRepository, *auth.Service) {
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

	// RegisterFirstAdmin's whole premise is a genuinely empty users table -- see the identical
	// truncation in plex_login_test.go/jellyfin_login_test.go for why this is safe here (tests in
	// this file run sequentially, and nothing elsewhere depends on rows surviving across files).
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating users table: %v", err)
	}

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	return users, auth.NewService(users, sessions)
}

func TestRegisterFirstAdmin_CreatesAdminOnEmptyTable(t *testing.T) {
	users, svc := newLocalBootstrapTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("local-bootstrap")
	user, sessionID, err := svc.RegisterFirstAdmin(ctx, email, "hunter22222")
	if err != nil {
		t.Fatalf("RegisterFirstAdmin() returned error: %v", err)
	}
	if sessionID == "" {
		t.Fatal("RegisterFirstAdmin() returned an empty session id")
	}
	if !auth.HasAny(user.Permissions, auth.PermissionAdmin) {
		t.Errorf("bootstrap user permissions = %d, want PermissionAdmin set", user.Permissions)
	}
	if user.Email != email {
		t.Errorf("Email = %q, want %q", user.Email, email)
	}

	reloaded, err := users.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloaded.UserType != db.UserTypeLocal {
		t.Errorf("UserType = %q, want local", reloaded.UserType)
	}
	if !auth.HasAny(reloaded.Permissions, auth.PermissionAdmin) {
		t.Errorf("reloaded permissions = %d, want PermissionAdmin set", reloaded.Permissions)
	}
}

func TestRegisterFirstAdmin_RejectsOnceAnAccountExists(t *testing.T) {
	_, svc := newLocalBootstrapTestDeps(t)
	ctx := context.Background()

	if _, _, err := svc.RegisterFirstAdmin(ctx, uniqueEmail("local-bootstrap-first"), "hunter22222"); err != nil {
		t.Fatalf("first RegisterFirstAdmin() returned error: %v", err)
	}

	if _, _, err := svc.RegisterFirstAdmin(ctx, uniqueEmail("local-bootstrap-second"), "hunter22222"); !errors.Is(err, auth.ErrAdminAlreadyExists) {
		t.Errorf("second RegisterFirstAdmin() = %v, want ErrAdminAlreadyExists", err)
	}
}

func TestRegisterFirstAdmin_RejectsShortPassword(t *testing.T) {
	_, svc := newLocalBootstrapTestDeps(t)
	ctx := context.Background()

	if _, _, err := svc.RegisterFirstAdmin(ctx, uniqueEmail("local-bootstrap-short"), "short"); !errors.Is(err, auth.ErrPasswordTooShort) {
		t.Errorf("RegisterFirstAdmin() with a short password = %v, want ErrPasswordTooShort", err)
	}
}

func TestNeedsSetup(t *testing.T) {
	_, svc := newLocalBootstrapTestDeps(t)
	ctx := context.Background()

	needsSetup, err := svc.NeedsSetup(ctx)
	if err != nil {
		t.Fatalf("NeedsSetup() returned error: %v", err)
	}
	if !needsSetup {
		t.Error("NeedsSetup() = false on an empty table, want true")
	}

	if _, _, err := svc.RegisterFirstAdmin(ctx, uniqueEmail("needs-setup"), "hunter22222"); err != nil {
		t.Fatalf("RegisterFirstAdmin() returned error: %v", err)
	}

	needsSetup, err = svc.NeedsSetup(ctx)
	if err != nil {
		t.Fatalf("NeedsSetup() after bootstrap returned error: %v", err)
	}
	if needsSetup {
		t.Error("NeedsSetup() = true after an account exists, want false")
	}
}
