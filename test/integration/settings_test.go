//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newGeneralSettingsTestDeps(t *testing.T) *db.GeneralSettingsRepository {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}

	return db.NewGeneralSettingsRepository(pool)
}

func TestGeneralSettingsRepository_DefaultsExist(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)

	got, err := settings.GetGeneralSettings(context.Background())
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	if got.ApplicationTitle != "Castrarium" {
		t.Errorf("ApplicationTitle default = %q, want Castrarium", got.ApplicationTitle)
	}
	if got.Locale != "en" {
		t.Errorf("Locale default = %q, want en", got.Locale)
	}
	if got.EnableSpecialEpisodes {
		t.Error("EnableSpecialEpisodes default = true, want false")
	}
	if !got.VersionCheck {
		t.Error("VersionCheck default = false, want true (migration 0012's DEFAULT true)")
	}
	if got.BackupRetentionDays != 28 {
		t.Errorf("BackupRetentionDays default = %d, want 28 (migration 0013)", got.BackupRetentionDays)
	}
}

func TestGeneralSettingsRepository_UpdatePersists(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)
	ctx := context.Background()

	updated, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{
		ApplicationTitle: "My Castrarium", DiscoverRegion: "US", OriginalLanguage: "en",
		Locale: "en", HideAvailable: true, HideRequested: true, EnableSpecialEpisodes: true,
		VersionCheck: false, BackupRetentionDays: 28,
	})
	if err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	if updated.ApplicationTitle != "My Castrarium" || !updated.EnableSpecialEpisodes || updated.VersionCheck {
		t.Errorf("UpdateGeneralSettings() = %+v", updated)
	}

	// Persisted across a fresh read, not just returned in-memory.
	reread, err := settings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() after update returned error: %v", err)
	}
	if reread.ApplicationTitle != "My Castrarium" || !reread.HideAvailable || !reread.HideRequested || !reread.EnableSpecialEpisodes || reread.VersionCheck {
		t.Errorf("GetGeneralSettings() after update = %+v", reread)
	}

	// Restore defaults so other tests in this suite aren't affected by this one's changes --
	// this table is a true singleton shared across the whole package. VersionCheck/
	// BackupRetentionDays must be restored explicitly too (their real defaults aren't
	// UpdateGeneralSettings' Go zero values) -- #200/#199 each added a field after this restore
	// call already existed.
	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28}); err != nil {
		t.Fatalf("restoring default settings returned error: %v", err)
	}
}
