//go:build integration

package integration

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

// onlyFirstNMigrations returns an fs.FS exposing only the first n *.sql migration files from the
// real embedded migrations.FS, sorted the same way db.Migrate itself applies them -- simulates
// "a backup taken on an older schema version" for TestBackupHandler_RestoreAppliesOutstandingMigrations
// without needing a second, artificially-old migrations directory checked into the repo.
func onlyFirstNMigrations(t *testing.T, n int) fs.FS {
	t.Helper()
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatalf("reading embedded migrations: %v", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) < n {
		t.Fatalf("only %d migrations embedded, want at least %d for this test", len(names), n)
	}

	limited := fstest.MapFS{}
	for _, name := range names[:n] {
		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("reading migration %s: %v", name, err)
		}
		limited[name] = &fstest.MapFile{Data: content}
	}
	return limited
}

// newBackupTestDB creates a throwaway database on the shared dev Postgres server -- never the
// real "castrarium" database every other test and every concurrently-running session's own
// worktree shares. backup.Restore runs `pg_restore --clean`, which drops and recreates every
// table; running that against the shared database would be destructive to unrelated, concurrent
// work, not just this test's own rows (the usual per-test-user/per-test-row isolation every
// other integration test in this package relies on doesn't apply to a whole-database restore).
func newBackupTestDB(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	adminPool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	defer adminPool.Close()

	dbName := fmt.Sprintf("castrarium_backup_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatalf("creating throwaway test database: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cleanupPool, err := db.Connect(cleanupCtx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
		if err != nil {
			return
		}
		defer cleanupPool.Close()
		_, _ = cleanupPool.Exec(cleanupCtx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
	})

	return "postgres://castrarium:castrarium@localhost:5433/" + dbName + "?sslmode=disable"
}

func requirePgDumpTools(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pg_dump"); err != nil {
		t.Skip("pg_dump not on PATH -- this is verified by building and running the actual deploy/docker/Dockerfile image instead, see #199's own PR description")
	}
	if _, err := exec.LookPath("pg_restore"); err != nil {
		t.Skip("pg_restore not on PATH -- see pg_dump skip reason above")
	}
}

func TestBackupHandler_FullRoundTrip(t *testing.T) {
	requirePgDumpTools(t)
	dbURL := newBackupTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connecting to throwaway test database: %v", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() on throwaway database returned error: %v", err)
	}

	settings := db.NewGeneralSettingsRepository(pool)
	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Before Backup", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("seeding settings before backup: %v", err)
	}

	svc := &backup.Service{Dir: t.TempDir(), DatabaseURL: dbURL, Version: "test"}
	handler := &api.BackupHandler{Backups: svc, Pool: pool}

	// Backup Now.
	req := httptest.NewRequest(http.MethodPost, "/settings/backup", nil)
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("Create() status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// List shows it.
	req = httptest.NewRequest(http.MethodGet, "/settings/backup", nil)
	rec = httptest.NewRecorder()
	handler.List(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("List() status = %d, body = %s", rec.Code, rec.Body.String())
	}
	infos, err := svc.List()
	if err != nil || len(infos) != 1 {
		t.Fatalf("expected exactly 1 backup after Create(), got %+v (err=%v)", infos, err)
	}
	filename := infos[0].Filename

	// Mutate the data the backup should bring back.
	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Changed After Backup", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("mutating settings after backup: %v", err)
	}
	changed, _ := settings.GetGeneralSettings(ctx)
	if changed.ApplicationTitle != "Changed After Backup" {
		t.Fatalf("mutation before restore didn't take, test setup is wrong")
	}

	// Restore -- this is the destructive pg_restore --clean step, run only against the
	// throwaway database created above, never the shared one.
	req = httptest.NewRequest(http.MethodPost, "/settings/backup/"+filename+"/restore", nil)
	req.SetPathValue("filename", filename)
	rec = httptest.NewRecorder()
	handler.Restore(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Restore() status = %d, body = %s", rec.Code, rec.Body.String())
	}

	restored, err := settings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() after restore returned error: %v", err)
	}
	if restored.ApplicationTitle != "Before Backup" {
		t.Errorf("ApplicationTitle after restore = %q, want %q (the pre-mutation value from the backup)", restored.ApplicationTitle, "Before Backup")
	}

	// Download returns the same bytes that were dumped.
	req = httptest.NewRequest(http.MethodGet, "/settings/backup/"+filename+"/download", nil)
	req.SetPathValue("filename", filename)
	rec = httptest.NewRecorder()
	handler.Download(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Download() status = %d", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Error("Download() returned an empty body")
	}

	// Delete removes it.
	req = httptest.NewRequest(http.MethodDelete, "/settings/backup/"+filename, nil)
	req.SetPathValue("filename", filename)
	rec = httptest.NewRecorder()
	handler.Delete(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("Delete() status = %d, body = %s", rec.Code, rec.Body.String())
	}
	infos, _ = svc.List()
	if len(infos) != 0 {
		t.Errorf("backup still listed after Delete(): %+v", infos)
	}
}

func TestBackupHandler_RestoreAppliesOutstandingMigrations(t *testing.T) {
	requirePgDumpTools(t)
	dbURL := newBackupTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connecting to throwaway test database: %v", err)
	}
	defer pool.Close()

	// Simulate "this backup predates a migration the current binary already knows about": apply
	// only the first few migrations before taking the backup, then restore and confirm the
	// handler's post-restore db.Migrate() call brings it the rest of the way to the full current
	// schema (#199's own "migrate to latest on recovery" requirement) rather than leaving it on
	// the older, backed-up schema version.
	limitedFS := onlyFirstNMigrations(t, 3)
	if err := db.Migrate(ctx, pool, limitedFS); err != nil {
		t.Fatalf("Migrate() with a limited migration set returned error: %v", err)
	}

	svc := &backup.Service{Dir: t.TempDir(), DatabaseURL: dbURL, Version: "test"}
	handler := &api.BackupHandler{Backups: svc, Pool: pool}

	req := httptest.NewRequest(http.MethodPost, "/settings/backup", nil)
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("Create() status = %d, body = %s", rec.Code, rec.Body.String())
	}
	infos, _ := svc.List()
	filename := infos[0].Filename

	req = httptest.NewRequest(http.MethodPost, "/settings/backup/"+filename+"/restore", nil)
	req.SetPathValue("filename", filename)
	rec = httptest.NewRecorder()
	handler.Restore(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Restore() status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// general_settings only exists as of a later migration than the 3 applied above -- if the
	// post-restore Migrate() call didn't actually run the rest forward, this table (and the
	// version_check/backup_retention_days columns from #200/#199 specifically) wouldn't exist.
	settings := db.NewGeneralSettingsRepository(pool)
	got, err := settings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() after restore-and-migrate returned error: %v -- outstanding migrations were not applied", err)
	}
	if !got.VersionCheck || got.BackupRetentionDays != 28 {
		t.Errorf("GetGeneralSettings() after restore-and-migrate = %+v, want the full current schema's defaults", got)
	}
}
