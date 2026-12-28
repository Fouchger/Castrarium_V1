package db

import (
	"context"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// emptyDB gives a test a database with no schema at all.
func emptyDB(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := Connect(ctx, dsn)
	must(t, err)
	t.Cleanup(admin.Close)
	const name = "migrate_test"
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		_, err := admin.Exec(ctx, q)
		must(t, err)
	}
	u, err := url.Parse(dsn)
	must(t, err)
	u.Path = "/" + name
	pool, err := Connect(ctx, u.String())
	must(t, err)
	t.Cleanup(pool.Close)
	return ctx, pool
}

func wantError(t *testing.T, err error, part string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), part) {
		t.Fatalf("error = %v, want one mentioning %q", err, part)
	}
}

var (
	first  = newMigration("0001_a.sql", "CREATE TABLE a (id int);")
	second = newMigration("0002_b.sql", "CREATE TABLE b (id int);")
)

// Numbers already used twice. Their names cannot change: installs record them.
var sharedNumbers = []string{"0024", "0039", "0040", "0044"}

func TestMigrationNumbersAreUnique(t *testing.T) {
	migrations, err := embeddedMigrations()
	must(t, err)
	seen := map[string]int{}
	for _, m := range migrations {
		number, _, ok := strings.Cut(m.name, "_")
		if !ok || len(number) != 4 || strings.Trim(number, "0123456789") != "" {
			t.Errorf("%s: name must start with a four digit number and an underscore", m.name)
		}
		seen[number]++
	}
	for number, count := range seen {
		allowed := 1
		if slices.Contains(sharedNumbers, number) {
			allowed = 2
		}
		if count > allowed {
			t.Errorf("migration number %s is used %d times; take the next free number", number, count)
		}
	}
}

func TestChecksumIgnoresLineEndings(t *testing.T) {
	if newMigration("x", "a;\r\nb;\r\n").checksum != newMigration("x", "a;\nb;\n").checksum {
		t.Fatal("CRLF and LF checksums differ")
	}
}

func TestMigrateRefusesWhatItCannotTrust(t *testing.T) {
	ctx, pool := emptyDB(t)
	must(t, migrate(ctx, pool, []migration{first, second}))
	must(t, migrate(ctx, pool, []migration{first, second}))

	edited := newMigration(second.name, "CREATE TABLE b (id bigint);")
	wantError(t, migrate(ctx, pool, []migration{first, edited}), "0002_b.sql was changed")

	// An older version must not add its own migrations to a newer database.
	older := newMigration("0002_c.sql", "CREATE TABLE c (id int);")
	wantError(t, migrate(ctx, pool, []migration{first, older}), "does not know (0002_b.sql)")
	var exists bool
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('c') IS NOT NULL`).Scan(&exists))
	if exists {
		t.Fatal("a refused database was still changed")
	}
}

func TestMigrateRecordsChecksumsForOlderInstalls(t *testing.T) {
	ctx, pool := emptyDB(t)
	_, err := pool.Exec(ctx, `
		CREATE TABLE schema_migrations (filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now());
		INSERT INTO schema_migrations (filename) VALUES ('0001_a.sql')`)
	must(t, err)
	must(t, migrate(ctx, pool, []migration{first, second}))
	var sum string
	must(t, pool.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE filename = '0001_a.sql'`).Scan(&sum))
	if sum != first.checksum {
		t.Fatalf("checksum = %q, want %q", sum, first.checksum)
	}
}

func TestMigrateFromTwoProcessesAtOnce(t *testing.T) {
	ctx, pool := emptyDB(t)
	slow := newMigration("0001_slow.sql", "SELECT pg_sleep(0.2); CREATE TABLE slow (id int);")
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = migrate(ctx, pool, []migration{slow})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		must(t, err)
	}
}

func TestWaitForSchema(t *testing.T) {
	ctx, pool := emptyDB(t)
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if err := waitForSchema(short, pool, []migration{first}, 10*time.Millisecond); err == nil {
		t.Fatal("returned before the schema existed")
	}

	done := make(chan error)
	go func() { done <- waitForSchema(ctx, pool, []migration{first}, 10*time.Millisecond) }()
	must(t, migrate(ctx, pool, []migration{first}))
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting after the migration was applied")
	}

	must(t, migrate(ctx, pool, []migration{first, second}))
	wantError(t, waitForSchema(ctx, pool, []migration{first}, time.Millisecond), "does not know")
}

// Upgrades a database holding rows from the last release. Replace
// testdata/released_migrations.txt with the file list of each new release.
func TestUpgradeFromLastRelease(t *testing.T) {
	ctx, pool := emptyDB(t)
	list, err := os.ReadFile("testdata/released_migrations.txt")
	must(t, err)
	all, err := embeddedMigrations()
	must(t, err)
	var released []migration
	for _, name := range strings.Fields(string(list)) {
		i := slices.IndexFunc(all, func(m migration) bool { return m.name == name })
		if i < 0 {
			t.Fatalf("released migration %s is missing: released files are never renamed or removed", name)
		}
		released = append(released, all[i])
	}
	must(t, migrate(ctx, pool, released))
	var userID int
	must(t, pool.QueryRow(ctx, `INSERT INTO "user" (email, permissions) VALUES ('u@example.test', 2) RETURNING id`).Scan(&userID))
	_, err = CreateRequest(ctx, pool, "movie", 1, nil, userID, true)
	must(t, err)

	must(t, migrate(ctx, pool, all))
	var users, requests int
	must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM "user"), (SELECT count(*) FROM media_request)`).Scan(&users, &requests))
	if users != 1 || requests != 1 {
		t.Fatalf("after upgrade: %d users, %d requests; want 1 and 1", users, requests)
	}
}
