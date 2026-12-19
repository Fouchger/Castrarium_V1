// Original Castrarium work -- not a port. #43's own minimal settings store for configured
// external Radarr/Sonarr instances; see migration 0005's own comment for why this isn't folded
// into a general settings framework yet (#49).
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RadarrServer is one configured external Radarr instance.
type RadarrServer struct {
	ID                  int64   `json:"id"`
	Name                string  `json:"name"`
	Hostname            string  `json:"hostname"`
	Port                int     `json:"port"`
	UseSSL              bool    `json:"useSsl"`
	URLBase             *string `json:"urlBase,omitempty"`
	APIKey              string  `json:"-"`
	Is4K                bool    `json:"is4k"`
	IsDefault           bool    `json:"isDefault"`
	QualityProfileID    int64   `json:"qualityProfileId"`
	RootFolder          string  `json:"rootFolder"`
	MinimumAvailability string  `json:"minimumAvailability"`
	Tags                []int64 `json:"tags,omitempty"`
	// PreventSearch mirrors Seerr's own inverse-stored field (#267) -- its UI shows "Enable
	// Automatic Search", checked by default; false here means search-on-approval stays on.
	PreventSearch bool    `json:"preventSearch"`
	ExternalURL   *string `json:"externalUrl,omitempty"`
	// TagRequests (#297): "Automatically add an additional tag with the requester's user ID &
	// display name." Resolved/created at grab time by internal/requests, not here.
	TagRequests bool `json:"tagRequests"`
	// SyncEnabled (#299) gates internal/mediasync's radarr-scan job for this server: "Scan Radarr
	// for existing media and request status so users cannot request content already available."
	SyncEnabled bool      `json:"syncEnabled"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// SonarrServer is one configured external Sonarr instance.
type SonarrServer struct {
	ID                int64   `json:"id"`
	Name              string  `json:"name"`
	Hostname          string  `json:"hostname"`
	Port              int     `json:"port"`
	UseSSL            bool    `json:"useSsl"`
	URLBase           *string `json:"urlBase,omitempty"`
	APIKey            string  `json:"-"`
	Is4K              bool    `json:"is4k"`
	IsDefault         bool    `json:"isDefault"`
	QualityProfileID  int64   `json:"qualityProfileId"`
	LanguageProfileID *int64  `json:"languageProfileId,omitempty"`
	RootFolder        string  `json:"rootFolder"`
	SeriesType        string  `json:"seriesType"`
	SeasonFolder      bool    `json:"seasonFolder"`
	Tags              []int64 `json:"tags,omitempty"`
	// See RadarrServer.PreventSearch/ExternalURL/TagRequests's own doc comments -- same fields.
	PreventSearch bool    `json:"preventSearch"`
	ExternalURL   *string `json:"externalUrl,omitempty"`
	TagRequests   bool    `json:"tagRequests"`
	// ActiveAnimeProfileID/ActiveAnimeLanguageProfileID/ActiveAnimeDirectory/AnimeSeriesType/
	// AnimeTags (#298): used in place of the fields above for a series matching TMDB's anime
	// keyword, each falling back to its normal counterpart when unset. Resolved at grab time by
	// internal/requests.sendSeriesToSonarr, not here.
	ActiveAnimeProfileID         *int64  `json:"activeAnimeProfileId,omitempty"`
	ActiveAnimeLanguageProfileID *int64  `json:"activeAnimeLanguageProfileId,omitempty"`
	ActiveAnimeDirectory         *string `json:"activeAnimeDirectory,omitempty"`
	AnimeSeriesType              string  `json:"animeSeriesType"`
	AnimeTags                    []int64 `json:"animeTags,omitempty"`
	// See RadarrServer.SyncEnabled's own doc comment -- same field, gating sonarr-scan instead.
	SyncEnabled bool      `json:"syncEnabled"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ErrMediaServerNotFound is returned by MediaServerRepository's lookups when no row matches.
var ErrMediaServerNotFound = errors.New("media server not found")

// MediaServerRepository is Castrarium's only access path to the radarr_servers and
// sonarr_servers tables.
type MediaServerRepository struct {
	pool *pgxpool.Pool
}

// NewMediaServerRepository builds a MediaServerRepository backed by pool.
func NewMediaServerRepository(pool *pgxpool.Pool) *MediaServerRepository {
	return &MediaServerRepository{pool: pool}
}

const radarrServerColumns = `id, name, hostname, port, use_ssl, url_base, api_key, is_4k, is_default,
	          quality_profile_id, root_folder, minimum_availability, tags, prevent_search,
	          external_url, tag_requests, sync_enabled, created_at, updated_at`

// CreateRadarrServer inserts a new configured Radarr instance.
func (r *MediaServerRepository) CreateRadarrServer(ctx context.Context, s RadarrServer) (*RadarrServer, error) {
	stmt := `INSERT INTO radarr_servers
		(name, hostname, port, use_ssl, url_base, api_key, is_4k, is_default,
		 quality_profile_id, root_folder, minimum_availability, tags, prevent_search, external_url,
		 tag_requests, sync_enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING ` + radarrServerColumns

	row := r.pool.QueryRow(ctx, stmt,
		s.Name, s.Hostname, s.Port, s.UseSSL, s.URLBase, s.APIKey, s.Is4K, s.IsDefault,
		s.QualityProfileID, s.RootFolder, s.MinimumAvailability, s.Tags, s.PreventSearch, s.ExternalURL,
		s.TagRequests, s.SyncEnabled,
	)
	return scanRadarrServer(row)
}

// ListRadarrServers lists every configured Radarr instance, ordered by id.
func (r *MediaServerRepository) ListRadarrServers(ctx context.Context) ([]*RadarrServer, error) {
	stmt := `SELECT ` + radarrServerColumns + ` FROM radarr_servers ORDER BY id`
	rows, err := r.pool.Query(ctx, stmt)
	if err != nil {
		return nil, fmt.Errorf("querying radarr servers: %w", err)
	}
	defer rows.Close()

	var servers []*RadarrServer
	for rows.Next() {
		s, err := scanRadarrServer(rows)
		if err != nil {
			return nil, err
		}
		servers = append(servers, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading radarr servers: %w", err)
	}
	return servers, nil
}

// GetRadarrServerByID looks up a configured Radarr instance by id. Returns
// ErrMediaServerNotFound if none matches.
func (r *MediaServerRepository) GetRadarrServerByID(ctx context.Context, id int64) (*RadarrServer, error) {
	stmt := `SELECT ` + radarrServerColumns + ` FROM radarr_servers WHERE id = $1`
	row := r.pool.QueryRow(ctx, stmt, id)
	return scanRadarrServer(row)
}

// GetDefaultRadarrServer returns the configured Radarr instance flagged as default for is4k.
// Returns ErrMediaServerNotFound if none is configured -- #44 (Request workflow) falls back to
// this when a requester didn't pick a specific server (or lacks RequestAdvanced).
func (r *MediaServerRepository) GetDefaultRadarrServer(ctx context.Context, is4k bool) (*RadarrServer, error) {
	stmt := `SELECT ` + radarrServerColumns + ` FROM radarr_servers WHERE is_default = true AND is_4k = $1 LIMIT 1`
	row := r.pool.QueryRow(ctx, stmt, is4k)
	return scanRadarrServer(row)
}

// DeleteRadarrServer removes id's row. Returns ErrMediaServerNotFound if no row matched.
func (r *MediaServerRepository) DeleteRadarrServer(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM radarr_servers WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting radarr server: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMediaServerNotFound
	}
	return nil
}

const sonarrServerColumns = `id, name, hostname, port, use_ssl, url_base, api_key, is_4k, is_default,
	          quality_profile_id, language_profile_id, root_folder, series_type, season_folder,
	          tags, prevent_search, external_url, tag_requests, active_anime_profile_id,
	          active_anime_language_profile_id, active_anime_directory, anime_series_type,
	          anime_tags, sync_enabled, created_at, updated_at`

// CreateSonarrServer inserts a new configured Sonarr instance.
func (r *MediaServerRepository) CreateSonarrServer(ctx context.Context, s SonarrServer) (*SonarrServer, error) {
	stmt := `INSERT INTO sonarr_servers
		(name, hostname, port, use_ssl, url_base, api_key, is_4k, is_default,
		 quality_profile_id, language_profile_id, root_folder, series_type, season_folder, tags,
		 prevent_search, external_url, tag_requests, active_anime_profile_id,
		 active_anime_language_profile_id, active_anime_directory, anime_series_type, anime_tags,
		 sync_enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18,
		        $19, $20, $21, $22, $23)
		RETURNING ` + sonarrServerColumns

	row := r.pool.QueryRow(ctx, stmt,
		s.Name, s.Hostname, s.Port, s.UseSSL, s.URLBase, s.APIKey, s.Is4K, s.IsDefault,
		s.QualityProfileID, s.LanguageProfileID, s.RootFolder, s.SeriesType, s.SeasonFolder, s.Tags,
		s.PreventSearch, s.ExternalURL, s.TagRequests, s.ActiveAnimeProfileID,
		s.ActiveAnimeLanguageProfileID, s.ActiveAnimeDirectory, s.AnimeSeriesType, s.AnimeTags,
		s.SyncEnabled,
	)
	return scanSonarrServer(row)
}

// ListSonarrServers lists every configured Sonarr instance, ordered by id.
func (r *MediaServerRepository) ListSonarrServers(ctx context.Context) ([]*SonarrServer, error) {
	stmt := `SELECT ` + sonarrServerColumns + ` FROM sonarr_servers ORDER BY id`
	rows, err := r.pool.Query(ctx, stmt)
	if err != nil {
		return nil, fmt.Errorf("querying sonarr servers: %w", err)
	}
	defer rows.Close()

	var servers []*SonarrServer
	for rows.Next() {
		s, err := scanSonarrServer(rows)
		if err != nil {
			return nil, err
		}
		servers = append(servers, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading sonarr servers: %w", err)
	}
	return servers, nil
}

// GetSonarrServerByID looks up a configured Sonarr instance by id. Returns
// ErrMediaServerNotFound if none matches.
func (r *MediaServerRepository) GetSonarrServerByID(ctx context.Context, id int64) (*SonarrServer, error) {
	stmt := `SELECT ` + sonarrServerColumns + ` FROM sonarr_servers WHERE id = $1`
	row := r.pool.QueryRow(ctx, stmt, id)
	return scanSonarrServer(row)
}

// GetDefaultSonarrServer returns the configured Sonarr instance flagged as default for is4k.
// Returns ErrMediaServerNotFound if none is configured.
func (r *MediaServerRepository) GetDefaultSonarrServer(ctx context.Context, is4k bool) (*SonarrServer, error) {
	stmt := `SELECT ` + sonarrServerColumns + ` FROM sonarr_servers WHERE is_default = true AND is_4k = $1 LIMIT 1`
	row := r.pool.QueryRow(ctx, stmt, is4k)
	return scanSonarrServer(row)
}

// DeleteSonarrServer removes id's row. Returns ErrMediaServerNotFound if no row matched.
func (r *MediaServerRepository) DeleteSonarrServer(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM sonarr_servers WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting sonarr server: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMediaServerNotFound
	}
	return nil
}

func scanRadarrServer(row pgx.Row) (*RadarrServer, error) {
	var s RadarrServer
	err := row.Scan(
		&s.ID, &s.Name, &s.Hostname, &s.Port, &s.UseSSL, &s.URLBase, &s.APIKey, &s.Is4K, &s.IsDefault,
		&s.QualityProfileID, &s.RootFolder, &s.MinimumAvailability, &s.Tags, &s.PreventSearch,
		&s.ExternalURL, &s.TagRequests, &s.SyncEnabled, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMediaServerNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning radarr server row: %w", err)
	}
	return &s, nil
}

func scanSonarrServer(row pgx.Row) (*SonarrServer, error) {
	var s SonarrServer
	err := row.Scan(
		&s.ID, &s.Name, &s.Hostname, &s.Port, &s.UseSSL, &s.URLBase, &s.APIKey, &s.Is4K, &s.IsDefault,
		&s.QualityProfileID, &s.LanguageProfileID, &s.RootFolder, &s.SeriesType, &s.SeasonFolder,
		&s.Tags, &s.PreventSearch, &s.ExternalURL, &s.TagRequests, &s.ActiveAnimeProfileID,
		&s.ActiveAnimeLanguageProfileID, &s.ActiveAnimeDirectory, &s.AnimeSeriesType, &s.AnimeTags,
		&s.SyncEnabled, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMediaServerNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning sonarr server row: %w", err)
	}
	return &s, nil
}
