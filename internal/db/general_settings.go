// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/settings/index.ts's MainSettings (read in full this session), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: a single Postgres row instead of upstream's JSON-file-backed settings object,
// and only the general-purpose subset of fields upstream's much larger MainSettings has -- see
// migration 0007's own comment for the full list of what's out of scope. VersionCheck (#200,
// migration 0012) is the one additional MainSettings field ported since the initial pass.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GeneralSettings is Castrarium's single, admin-editable settings row.
type GeneralSettings struct {
	ApplicationTitle      string `json:"applicationTitle"`
	DiscoverRegion        string `json:"discoverRegion"`
	OriginalLanguage      string `json:"originalLanguage"`
	Locale                string `json:"locale"`
	HideAvailable         bool   `json:"hideAvailable"`
	HideRequested         bool   `json:"hideRequested"`
	EnableSpecialEpisodes bool   `json:"enableSpecialEpisodes"`
	// DefaultPermissions (#125, migration 0010) is the permission bitmask new admin-created/
	// imported accounts get -- see auth.Service.CreateUser/ImportFromPlex/ImportFromJellyfin.
	// Surfaced on the Settings page's own "Users" tab, a different UI grouping from this same
	// table's other "General" fields.
	DefaultPermissions int64 `json:"defaultPermissions"`
	// VersionCheck (#200, migration 0012) gates whether api.StatusHandler actually calls out to
	// GitHub to check for a newer release -- surfaced on the Settings page's own "About" tab,
	// another different UI grouping from this same table's other "General" fields.
	VersionCheck bool `json:"versionCheck"`
	// BackupRetentionDays (#199, migration 0013) is how long the scheduled pg_dump job's cleanup
	// step keeps old backups for -- surfaced on the General tab alongside VersionCheck, backing
	// the Settings page's own "Backup" tab. The job's own schedule/cadence is controlled via the
	// existing Jobs & Cache tab's Reschedule action instead of a second setting here.
	BackupRetentionDays int `json:"backupRetentionDays"`
	// FirstRunCompleted (#201, migration 0014) records whether the admin has finished (or
	// explicitly skipped) the application-wide first-run wizard -- see internal/firstrun. Not
	// surfaced on any Settings tab directly; the wizard itself is the only thing that reads/
	// writes it.
	FirstRunCompleted bool      `json:"firstRunCompleted"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// GeneralSettingsRepository is Castrarium's only access path to the general_settings table.
type GeneralSettingsRepository struct {
	pool *pgxpool.Pool
}

// NewGeneralSettingsRepository builds a GeneralSettingsRepository backed by pool.
func NewGeneralSettingsRepository(pool *pgxpool.Pool) *GeneralSettingsRepository {
	return &GeneralSettingsRepository{pool: pool}
}

const generalSettingsColumns = `application_title, discover_region, original_language, locale, hide_available, hide_requested, enable_special_episodes, default_permissions, version_check, backup_retention_days, first_run_completed, updated_at`

// GetGeneralSettings returns the singleton settings row -- migration 0007 guarantees it always
// exists, so this never returns a not-found error.
func (r *GeneralSettingsRepository) GetGeneralSettings(ctx context.Context) (*GeneralSettings, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+generalSettingsColumns+` FROM general_settings WHERE id = 1`)
	return scanGeneralSettings(row)
}

// UpdateGeneralSettings replaces every field of the singleton settings row and returns the
// updated row.
func (r *GeneralSettingsRepository) UpdateGeneralSettings(ctx context.Context, s GeneralSettings) (*GeneralSettings, error) {
	stmt := `UPDATE general_settings SET
		application_title = $1, discover_region = $2, original_language = $3, locale = $4,
		hide_available = $5, hide_requested = $6, enable_special_episodes = $7, default_permissions = $8, version_check = $9,
		backup_retention_days = $10, first_run_completed = $11, updated_at = now()
		WHERE id = 1
		RETURNING ` + generalSettingsColumns

	row := r.pool.QueryRow(ctx, stmt, s.ApplicationTitle, s.DiscoverRegion, s.OriginalLanguage, s.Locale, s.HideAvailable, s.HideRequested, s.EnableSpecialEpisodes, s.DefaultPermissions, s.VersionCheck, s.BackupRetentionDays, s.FirstRunCompleted)
	return scanGeneralSettings(row)
}

func scanGeneralSettings(row pgx.Row) (*GeneralSettings, error) {
	var s GeneralSettings
	err := row.Scan(&s.ApplicationTitle, &s.DiscoverRegion, &s.OriginalLanguage, &s.Locale, &s.HideAvailable, &s.HideRequested, &s.EnableSpecialEpisodes, &s.DefaultPermissions, &s.VersionCheck, &s.BackupRetentionDays, &s.FirstRunCompleted, &s.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("scanning general settings row: %w", err)
	}
	return &s, nil
}
