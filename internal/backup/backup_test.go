package backup

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// testService gives a test its own migrated database, backup folder and .env.
// It needs pg_dump and pg_restore at least as new as the server.
func testService(t *testing.T, name string) (context.Context, *Service, string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := db.Connect(ctx, dsn)
	must(t, err)
	t.Cleanup(admin.Close)
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		_, err := admin.Exec(ctx, q)
		must(t, err)
	}
	u, err := url.Parse(dsn)
	must(t, err)
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String())
	must(t, err)
	t.Cleanup(pool.Close)
	must(t, db.Migrate(ctx, pool))
	dir := t.TempDir()
	return ctx, &Service{pool: pool, Dir: filepath.Join(dir, "backups"), EnvFile: filepath.Join(dir, ".env")}, u.String()
}

func addUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO "user" (email, permissions) VALUES ($1, 2)`, email)
	must(t, err)
}

func users(t *testing.T, ctx context.Context, dsn string) string {
	t.Helper()
	pool, err := db.Connect(ctx, dsn) // a restore replaces the database under old connections
	must(t, err)
	defer pool.Close()
	var list string
	must(t, pool.QueryRow(ctx, `SELECT COALESCE(string_agg(email, ',' ORDER BY email), '') FROM "user"`).Scan(&list))
	return list
}

func TestRestoreBringsBackDataAndEnv(t *testing.T) {
	ctx, s, dsn := testService(t, "backup_roundtrip")
	addUser(t, ctx, s.pool, "kept@example.test")
	must(t, os.WriteFile(s.EnvFile, []byte("CASTRARIUM_HOST_DIR=/old/host\nVPN=secret\n"), 0o600))
	made, err := s.Create(ctx, Manual)
	must(t, err)

	addUser(t, ctx, s.pool, "later@example.test")
	must(t, os.WriteFile(s.EnvFile, []byte("CASTRARIUM_HOST_DIR=/new/host\n"), 0o600))
	path, err := s.Path(made.ID)
	must(t, err)
	must(t, s.Restore(ctx, path))

	if got := users(t, ctx, dsn); got != "kept@example.test" {
		t.Fatalf("users after restore = %q", got)
	}
	env, err := os.ReadFile(s.EnvFile)
	must(t, err)
	if !strings.Contains(string(env), "VPN=secret") || !strings.Contains(string(env), "CASTRARIUM_HOST_DIR=/new/host") {
		t.Fatalf(".env after restore:\n%s", env)
	}
	// What was replaced is kept.
	list, err := s.List()
	must(t, err)
	if len(list) != 2 || list[0].Type != Update {
		t.Fatalf("backups after restore = %+v", list)
	}
}

func TestRestoreIntoAnEmptyDatabase(t *testing.T) {
	ctx, source, _ := testService(t, "backup_source")
	addUser(t, ctx, source.pool, "moved@example.test")
	made, err := source.Create(ctx, Manual)
	must(t, err)
	path, err := source.Path(made.ID)
	must(t, err)

	_, target, dsn := testService(t, "backup_empty")
	_, err = target.pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	must(t, err)
	must(t, target.Restore(ctx, path))
	if got := users(t, ctx, dsn); got != "moved@example.test" {
		t.Fatalf("users after restore = %q", got)
	}
}

func TestBadBackupChangesNothing(t *testing.T) {
	ctx, s, dsn := testService(t, "backup_bad")
	addUser(t, ctx, s.pool, "safe@example.test")
	dir := t.TempDir()

	garbage := filepath.Join(dir, "garbage.zip")
	dump := filepath.Join(dir, "d")
	must(t, os.WriteFile(dump, []byte("not a dump"), 0o600))
	must(t, writeZip(garbage, map[string]string{dumpEntry: dump}))
	if err := s.Restore(ctx, garbage); err == nil {
		t.Fatal("restored a file which is not a dump")
	}

	// A backup made by a newer version.
	_, err := s.pool.Exec(ctx, `INSERT INTO schema_migrations (filename) VALUES ('9999_future.sql')`)
	must(t, err)
	made, err := s.Create(ctx, Manual)
	must(t, err)
	_, err = s.pool.Exec(ctx, `DELETE FROM schema_migrations WHERE filename = '9999_future.sql'`)
	must(t, err)
	path, err := s.Path(made.ID)
	must(t, err)
	if err := s.Restore(ctx, path); err == nil || !strings.Contains(err.Error(), "9999_future.sql") {
		t.Fatalf("restoring a newer backup: %v", err)
	}
	if got := users(t, ctx, dsn); got != "safe@example.test" {
		t.Fatalf("users = %q", got)
	}
}

// The request that started a restore can go away; the restore must not.
func TestRestoreSurvivesACancelledRequest(t *testing.T) {
	ctx, s, dsn := testService(t, "backup_cancelled")
	addUser(t, ctx, s.pool, "kept@example.test")
	made, err := s.Create(ctx, Manual)
	must(t, err)
	addUser(t, ctx, s.pool, "later@example.test")
	path, err := s.Path(made.ID)
	must(t, err)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	must(t, s.Restore(cancelled, path))
	if got := users(t, ctx, dsn); got != "kept@example.test" {
		t.Fatalf("users after restore = %q", got)
	}
}

// The backup taken during a restore must not prune the one being restored.
func TestRestoringAnExpiredBackupKeepsIt(t *testing.T) {
	ctx, s, _ := testService(t, "backup_expired")
	addUser(t, ctx, s.pool, "old@example.test")
	made, err := s.Create(ctx, Update)
	must(t, err)
	path, err := s.Path(made.ID)
	must(t, err)
	when := time.Now().Add(-Retention - time.Hour)
	must(t, os.Chtimes(path, when, when))
	must(t, s.Restore(ctx, path))
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the restored backup is gone: %v", err)
	}
}

func touch(t *testing.T, s *Service, kind Kind, name string, age time.Duration) {
	t.Helper()
	dir := filepath.Join(s.Dir, string(kind))
	must(t, os.MkdirAll(dir, 0o700))
	path := filepath.Join(dir, name)
	must(t, os.WriteFile(path, nil, 0o600))
	when := time.Now().Add(-age)
	must(t, os.Chtimes(path, when, when))
}

func TestOnlyExpiredAutomaticBackupsArePruned(t *testing.T) {
	s := &Service{Dir: t.TempDir()}
	touch(t, s, Scheduled, "old.zip", Retention+time.Hour)
	touch(t, s, Scheduled, "new.zip", time.Hour)
	touch(t, s, Manual, "old.zip", Retention+time.Hour)
	must(t, s.prune(Scheduled))
	list, err := s.List()
	must(t, err)
	var ids []string
	for _, b := range list {
		ids = append(ids, b.ID)
	}
	if got := strings.Join(ids, " "); got != "scheduled/new.zip manual/old.zip" {
		t.Fatalf("left %q", got)
	}
}

func TestIDsCannotLeaveTheBackupFolder(t *testing.T) {
	s := &Service{Dir: t.TempDir()}
	touch(t, s, Manual, "a.zip", 0)
	for _, id := range []string{"../a.zip", "manual/../../a.zip", "other/a.zip", "manual/", "manual/a.txt", "manual"} {
		if path, err := s.Path(id); err == nil {
			t.Errorf("Path(%q) = %q", id, path)
		}
	}
}
