// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/settings/index.ts's TautulliSettings (read in full this session), commit
// 66153957142510de2e3a79012322ae67f95c824a. Originally licensed under MIT.
// Ported/modified on 2026-12-18. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: a single Postgres row (migration 0017), same singleton-row convention as
// general_settings -- see that file's own doc comment for why. #170.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TautulliSettings is Castrarium's connection config for a separately-run Tautulli instance
// (#170) -- Castrarium talks to its REST API as a client, never vendoring its own watch-history
// tracking, the same posture as Radarr/Sonarr/qBittorrent.
type TautulliSettings struct {
	Hostname  string    `json:"hostname"`
	Port      int       `json:"port"`
	UseSSL    bool      `json:"useSsl"`
	URLBase   string    `json:"urlBase"`
	APIKey    string    `json:"apiKey"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Configured reports whether enough of TautulliSettings is set to actually call Tautulli's API --
// matching upstream's own `!settings.hostname || !settings.port || !settings.apiKey` gate.
func (s TautulliSettings) Configured() bool {
	return s.Hostname != "" && s.Port != 0 && s.APIKey != ""
}

// TautulliSettingsRepository is Castrarium's only access path to the tautulli_settings table.
type TautulliSettingsRepository struct {
	pool *pgxpool.Pool
}

// NewTautulliSettingsRepository builds a TautulliSettingsRepository backed by pool.
func NewTautulliSettingsRepository(pool *pgxpool.Pool) *TautulliSettingsRepository {
	return &TautulliSettingsRepository{pool: pool}
}

const tautulliSettingsColumns = `hostname, port, use_ssl, url_base, api_key, updated_at`

// GetTautulliSettings returns the singleton settings row -- migration 0017 guarantees it always
// exists, so this never returns a not-found error.
func (r *TautulliSettingsRepository) GetTautulliSettings(ctx context.Context) (*TautulliSettings, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+tautulliSettingsColumns+` FROM tautulli_settings WHERE id = 1`)
	return scanTautulliSettings(row)
}

// UpdateTautulliSettings replaces every field of the singleton settings row and returns the
// updated row. APIKey is never logged -- callers must not do so either.
func (r *TautulliSettingsRepository) UpdateTautulliSettings(ctx context.Context, s TautulliSettings) (*TautulliSettings, error) {
	const stmt = `
		UPDATE tautulli_settings
		SET hostname = $1, port = $2, use_ssl = $3, url_base = $4, api_key = $5, updated_at = now()
		WHERE id = 1
		RETURNING ` + tautulliSettingsColumns

	row := r.pool.QueryRow(ctx, stmt, s.Hostname, s.Port, s.UseSSL, s.URLBase, s.APIKey)
	return scanTautulliSettings(row)
}

func scanTautulliSettings(row pgx.Row) (*TautulliSettings, error) {
	var s TautulliSettings
	if err := row.Scan(&s.Hostname, &s.Port, &s.UseSSL, &s.URLBase, &s.APIKey, &s.UpdatedAt); err != nil {
		return nil, fmt.Errorf("scanning tautulli settings row: %w", err)
	}
	return &s, nil
}
