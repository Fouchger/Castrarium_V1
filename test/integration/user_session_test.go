//go:build integration

package integration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func TestUserRepository_CreateAndLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}

	repo := db.NewUserRepository(pool)

	lowerEmail := uniqueEmail("test.user")
	mixedCaseEmail := strings.ToUpper(lowerEmail[:1]) + lowerEmail[1:]
	created, err := repo.CreateLocalUser(ctx, mixedCaseEmail, "fake-bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if created.Email != lowerEmail {
		t.Errorf("stored email = %q, want lower-cased %q", created.Email, lowerEmail)
	}

	byEmail, err := repo.GetByEmail(ctx, strings.ToUpper(lowerEmail))
	if err != nil {
		t.Fatalf("GetByEmail() returned error: %v", err)
	}
	if byEmail.ID != created.ID {
		t.Errorf("GetByEmail() returned id %d, want %d", byEmail.ID, created.ID)
	}

	byID, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if byID.Email != created.Email {
		t.Errorf("GetByID() returned email %q, want %q", byID.Email, created.Email)
	}

	if _, err := repo.GetByEmail(ctx, "nobody@example.com"); !errors.Is(err, db.ErrUserNotFound) {
		t.Errorf("GetByEmail() for unknown email = %v, want ErrUserNotFound", err)
	}
}

func TestSessionStore_CreateGetDelete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	defer redisClient.Close()

	store := cache.NewSessionStore(redisClient, time.Minute)

	id, err := store.Create(ctx, 42)
	if err != nil {
		t.Fatalf("Create() returned error: %v", err)
	}

	data, err := store.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get() returned error: %v", err)
	}
	if data.UserID != 42 {
		t.Errorf("Get() returned UserID %d, want 42", data.UserID)
	}

	if err := store.Delete(ctx, id); err != nil {
		t.Fatalf("Delete() returned error: %v", err)
	}

	if _, err := store.Get(ctx, id); !errors.Is(err, cache.ErrSessionNotFound) {
		t.Errorf("Get() after Delete() = %v, want ErrSessionNotFound", err)
	}
}
