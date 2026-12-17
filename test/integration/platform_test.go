// Package integration exercises Castrarium against real Postgres/Redis, per AGENTS.md's testing
// rule: these run against real local instances, not mocks. Build-tagged so a bare `go test ./...`
// doesn't require Docker. Run with:
//
//	docker compose -f deploy/docker/docker-compose.dev.yml up -d
//	go test -tags=integration ./test/integration/...
//
//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func TestPlatform_ConnectAndMigrate(t *testing.T) {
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

	var exists bool
	const q = `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'schema_migrations')`
	if err := pool.QueryRow(ctx, q).Scan(&exists); err != nil {
		t.Fatalf("checking schema_migrations: %v", err)
	}
	if !exists {
		t.Error("schema_migrations table was not created by Migrate()")
	}

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Fatalf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	defer redisClient.Close()
}
