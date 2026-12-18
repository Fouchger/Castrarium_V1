// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/settings/index.ts's MainSettings (read in full this session), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: a single Postgres row instead of upstream's JSON-file-backed settings object,
// and only the general-purpose subset of fields upstream's much larger MainSettings has -- see
// migration 0007's own comment for the full list of what's out of scope. VersionCheck (#200,
// migration 0012), BackupRetentionDays (#199, migration 0013), FirstRunCompleted (#201, migration
// 0014, an original Castrarium field with no upstream equivalent), and LocalLogin/PlexLogin/
// NewSSOLogin/MovieQuota*/TVQuota* (#152/#153, migration 0015, re-verified at a later commit --
// see this file's own field comments and NOTICE.md) are the fields ported since the initial pass.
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
	FirstRunCompleted bool `json:"firstRunCompleted"`
	// LocalLogin/PlexLogin (#152, migration 0015) gate POST /auth/local and POST /auth/plex --
	// previously neither had any gate at all. NewSSOLogin replaces the
	// CASTRARIUM_SSO_AUTO_CREATE_ACCOUNTS env var, and -- like that env var -- governs
	// auto-create for both Plex and Jellyfin SSO, not just Plex (see
	// internal/auth/plex_login.go's own doc comment for why Castrarium shares this one flag
	// across both providers, unlike upstream's Plex-only newPlexLogin). Surfaced on the
	// Settings page's own "Users" tab alongside DefaultPermissions.
	LocalLogin  bool `json:"localLogin"`
	PlexLogin   bool `json:"plexLogin"`
	NewSSOLogin bool `json:"newSSOLogin"`
	// MovieQuota*/TVQuota* (#153, migration 0015) replace the CASTRARIUM_REQUEST_QUOTA_* env
	// vars -- same instance-wide-default scope as before (not yet per-user), now DB-backed and
	// editable from this same "Users" tab without a restart.
	MovieQuotaLimit int `json:"movieQuotaLimit"`
	MovieQuotaDays  int `json:"movieQuotaDays"`
	TVQuotaLimit    int `json:"tvQuotaLimit"`
	TVQuotaDays     int `json:"tvQuotaDays"`
	// ApplicationURL (#143, migration 0018), if set, overrides CASTRARIUM_APP_URL -- editable
	// here without a restart, matching Seerr's own applicationUrl. Empty means "fall back to the
	// env var" (see internal/auth's resolveAppURL), not "no URL at all" -- that distinction
	// matters because an admin clearing this field should restore the env-var default, not
	// permanently disable password-reset links if the env var is also set.
	ApplicationURL string `json:"applicationUrl"`
	// PartialRequestsEnabled (#143, migration 0018) gates the per-season picker on a TV request
	// -- see internal/requests/tv.go's CreateTVRequestInput.Seasons, which already supports
	// requesting specific seasons; only the frontend's always-AllSeasons flow was missing this.
	PartialRequestsEnabled bool `json:"partialRequestsEnabled"`
	// HideBlocklisted (#143, migration 0018) hides blocklisted titles from discover/search
	// results -- see internal/discover.Service.overlay, which previously didn't consult the
	// blocklist at all.
	HideBlocklisted bool      `json:"hideBlocklisted"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// GeneralSettingsRepository is Castrarium's only access path to the general_settings table.
type GeneralSettingsRepository struct {
	pool *pgxpool.Pool
}

// NewGeneralSettingsRepository builds a GeneralSettingsRepository backed by pool.
func NewGeneralSettingsRepository(pool *pgxpool.Pool) *GeneralSettingsRepository {
	return &GeneralSettingsRepository{pool: pool}
}

const generalSettingsColumns = `application_title, discover_region, original_language, locale, hide_available, hide_requested, enable_special_episodes, default_permissions, version_check, backup_retention_days, first_run_completed, local_login, plex_login, new_sso_login, movie_quota_limit, movie_quota_days, tv_quota_limit, tv_quota_days, application_url, partial_requests_enabled, hide_blocklisted, updated_at`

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
		backup_retention_days = $10, first_run_completed = $11, local_login = $12, plex_login = $13, new_sso_login = $14,
		movie_quota_limit = $15, movie_quota_days = $16, tv_quota_limit = $17, tv_quota_days = $18,
		application_url = $19, partial_requests_enabled = $20, hide_blocklisted = $21, updated_at = now()
		WHERE id = 1
		RETURNING ` + generalSettingsColumns

	row := r.pool.QueryRow(ctx, stmt, s.ApplicationTitle, s.DiscoverRegion, s.OriginalLanguage, s.Locale, s.HideAvailable, s.HideRequested, s.EnableSpecialEpisodes, s.DefaultPermissions, s.VersionCheck, s.BackupRetentionDays, s.FirstRunCompleted,
		s.LocalLogin, s.PlexLogin, s.NewSSOLogin, s.MovieQuotaLimit, s.MovieQuotaDays, s.TVQuotaLimit, s.TVQuotaDays,
		s.ApplicationURL, s.PartialRequestsEnabled, s.HideBlocklisted)
	return scanGeneralSettings(row)
}

func scanGeneralSettings(row pgx.Row) (*GeneralSettings, error) {
	var s GeneralSettings
	err := row.Scan(&s.ApplicationTitle, &s.DiscoverRegion, &s.OriginalLanguage, &s.Locale, &s.HideAvailable, &s.HideRequested, &s.EnableSpecialEpisodes, &s.DefaultPermissions, &s.VersionCheck, &s.BackupRetentionDays, &s.FirstRunCompleted,
		&s.LocalLogin, &s.PlexLogin, &s.NewSSOLogin, &s.MovieQuotaLimit, &s.MovieQuotaDays, &s.TVQuotaLimit, &s.TVQuotaDays,
		&s.ApplicationURL, &s.PartialRequestsEnabled, &s.HideBlocklisted, &s.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("scanning general settings row: %w", err)
	}
	return &s, nil
}
