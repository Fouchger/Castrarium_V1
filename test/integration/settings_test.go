//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newGeneralSettingsTestDeps(t *testing.T) *db.GeneralSettingsRepository {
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
		ApplicationURL: "https://castrarium.example", PartialRequestsEnabled: true, HideBlocklisted: true,
	})
	if err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	if updated.ApplicationTitle != "My Castrarium" || !updated.EnableSpecialEpisodes || updated.VersionCheck {
		t.Errorf("UpdateGeneralSettings() = %+v", updated)
	}
	if updated.ApplicationURL != "https://castrarium.example" || !updated.PartialRequestsEnabled || !updated.HideBlocklisted {
		t.Errorf("UpdateGeneralSettings() #143 fields = %+v", updated)
	}

	// Persisted across a fresh read, not just returned in-memory.
	reread, err := settings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() after update returned error: %v", err)
	}
	if reread.ApplicationTitle != "My Castrarium" || !reread.HideAvailable || !reread.HideRequested || !reread.EnableSpecialEpisodes || reread.VersionCheck {
		t.Errorf("GetGeneralSettings() after update = %+v", reread)
	}
	if reread.ApplicationURL != "https://castrarium.example" || !reread.PartialRequestsEnabled || !reread.HideBlocklisted {
		t.Errorf("GetGeneralSettings() after update, #143 fields = %+v", reread)
	}

	// Restore defaults so other tests in this suite aren't affected by this one's changes --
	// this table is a true singleton shared across the whole package. VersionCheck/
	// BackupRetentionDays/LocalLogin/PlexLogin/MovieQuotaDays/TVQuotaDays must be restored
	// explicitly too (their real defaults aren't UpdateGeneralSettings' Go zero values) --
	// #200/#199/#152/#153 each added a field after this restore call already existed.
	// LocalLogin/PlexLogin matter most: leaving them at Go's zero value (false) would silently
	// lock every other test in this package's own POST /auth/local calls out for the rest of
	// the run.
	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("restoring default settings returned error: %v", err)
	}
}

// TestGeneralSettingsHandler_RejectsDisablingBothLoginMethods pins down #152's server-side guard
// (mirroring upstream's own atLeastOneAuth check): PUT /settings/general must reject a body that
// would leave both LocalLogin and PlexLogin false, and must not persist it.
func TestGeneralSettingsHandler_RejectsDisablingBothLoginMethods(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)
	ctx := context.Background()

	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("seeding a known-good starting state returned error: %v", err)
	}

	handler := &api.GeneralSettingsHandler{Settings: settings}
	body, _ := json.Marshal(db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", LocalLogin: false, PlexLogin: false})
	req := httptest.NewRequest(http.MethodPut, "/settings/general", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	handler.Update(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT with both login methods disabled status = %d, want 400", rec.Code)
	}

	reread, err := settings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	if !reread.LocalLogin || !reread.PlexLogin {
		t.Errorf("GetGeneralSettings() after a rejected update = %+v, want the pre-update LocalLogin/PlexLogin preserved", reread)
	}
}

// TestPublicConfigHandler_ReflectsPartialRequestsEnabled pins down #143's GET /config: it must
// report the live PartialRequestsEnabled value without requiring PermissionManageSettings.
func TestPublicConfigHandler_ReflectsPartialRequestsEnabled(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)
	ctx := context.Background()

	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7, PartialRequestsEnabled: true, EnableSpecialEpisodes: true}); err != nil {
		t.Fatalf("seeding PartialRequestsEnabled=true returned error: %v", err)
	}
	t.Cleanup(func() {
		_, _ = settings.UpdateGeneralSettings(context.Background(), db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7})
	})

	handler := &api.PublicConfigHandler{Settings: settings}
	req := httptest.NewRequest(http.MethodGet, "/config", nil)
	rec := httptest.NewRecorder()
	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /config status = %d, want 200", rec.Code)
	}
	var got api.PublicConfigInfo
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !got.PartialRequestsEnabled {
		t.Errorf("PublicConfigInfo.PartialRequestsEnabled = false, want true")
	}
	if !got.EnableSpecialEpisodes {
		t.Errorf("PublicConfigInfo.EnableSpecialEpisodes = false, want true")
	}
}
