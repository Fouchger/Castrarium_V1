// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// files server/entity/Media.ts and server/entity/Season.ts, and the MediaStatus enum from
// server/constants/media.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the persisted schema + basic CRUD are ported here (#42) -- Media.ts's
// extensive business logic (Plex/Jellyfin URL building, download-tracker integration, Tautulli
// URLs, the filter()/getRelatedMedia() query helpers) either depends on subsystems Castrarium
// hasn't built yet or belongs to the HTTP/business layer (#44, #45, #46), not this repository.
// See migration 0004's own comment for the exact field-level drops and why. MediaStatus's
// numeric values are kept identical to upstream's enum (not renumbered), since there's no reason
// to diverge and doing so would only invite confusion when cross-referencing upstream behavior.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MediaType discriminates a Media record. Deliberately separate from metadata.MediaType (which
// also covers "person", a TMDB search-result concept that doesn't apply to a tracked Media row).
type MediaType string

const (
	MediaTypeMovie MediaType = "movie"
	MediaTypeTV    MediaType = "tv"
)

// MediaStatus tracks Castrarium's own view of a title's availability, independently for the
// standard and 4K tracks (see Media.Status/Status4K). Numeric values match upstream's
// MediaStatus enum exactly.
type MediaStatus int16

const (
	MediaStatusUnknown            MediaStatus = 1
	MediaStatusPending            MediaStatus = 2
	MediaStatusProcessing         MediaStatus = 3
	MediaStatusPartiallyAvailable MediaStatus = 4
	MediaStatusAvailable          MediaStatus = 5
	MediaStatusBlocklisted        MediaStatus = 6
	MediaStatusDeleted            MediaStatus = 7
)

// Media is Castrarium's record of one TMDB title (movie or TV show) it's tracking -- its
// availability status, and, once #43 exists, which external Radarr/Sonarr instance (and that
// instance's own id for it) it's linked to.
type Media struct {
	ID                    int64       `json:"id"`
	MediaType             MediaType   `json:"mediaType"`
	TMDBID                int64       `json:"tmdbId"`
	TVDBID                *int64      `json:"tvdbId,omitempty"`
	IMDBID                *string     `json:"imdbId,omitempty"`
	Status                MediaStatus `json:"status"`
	Status4K              MediaStatus `json:"status4k"`
	ServiceID             *int64      `json:"serviceId,omitempty"`
	ServiceID4K           *int64      `json:"serviceId4k,omitempty"`
	ExternalServiceID     *int64      `json:"externalServiceId,omitempty"`
	ExternalServiceID4K   *int64      `json:"externalServiceId4k,omitempty"`
	ExternalServiceSlug   *string     `json:"externalServiceSlug,omitempty"`
	ExternalServiceSlug4K *string     `json:"externalServiceSlug4k,omitempty"`
	CreatedAt             time.Time   `json:"createdAt"`
	UpdatedAt             time.Time   `json:"updatedAt"`
}

// Season is one season's availability within a tracked TV Media record.
type Season struct {
	ID           int64       `json:"id"`
	MediaID      int64       `json:"mediaId"`
	SeasonNumber int         `json:"seasonNumber"`
	Status       MediaStatus `json:"status"`
	Status4K     MediaStatus `json:"status4k"`
	CreatedAt    time.Time   `json:"createdAt"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}

// ErrMediaNotFound is returned by MediaRepository's lookups when no row matches.
var ErrMediaNotFound = errors.New("media not found")

// ErrSeasonNotFound is returned by MediaRepository's season lookups when no row matches.
var ErrSeasonNotFound = errors.New("season not found")

// MediaRepository is Castrarium's only access path to the media and seasons tables.
type MediaRepository struct {
	pool *pgxpool.Pool
}

// NewMediaRepository builds a MediaRepository backed by pool.
func NewMediaRepository(pool *pgxpool.Pool) *MediaRepository {
	return &MediaRepository{pool: pool}
}

const mediaColumns = `id, media_type, tmdb_id, tvdb_id, imdb_id, status, status_4k,
	          service_id, service_id_4k, external_service_id, external_service_id_4k,
	          external_service_slug, external_service_slug_4k, created_at, updated_at`

// CreateMedia inserts a new Media row. tvdbID may be nil (movies have no TVDB id).
func (r *MediaRepository) CreateMedia(ctx context.Context, mediaType MediaType, tmdbID int64, tvdbID *int64, status, status4k MediaStatus) (*Media, error) {
	stmt := `INSERT INTO media (media_type, tmdb_id, tvdb_id, status, status_4k)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ` + mediaColumns

	row := r.pool.QueryRow(ctx, stmt, mediaType, tmdbID, tvdbID, status, status4k)
	return scanMedia(row)
}

// CountMedia returns the total number of tracked Media rows -- #270's About tab stat, matching
// Seerr's own totalMediaItems.
func (r *MediaRepository) CountMedia(ctx context.Context) (int, error) {
	var count int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM media`).Scan(&count); err != nil {
		return 0, fmt.Errorf("counting media: %w", err)
	}
	return count, nil
}

// GetMediaByID looks up a Media row by id. Returns ErrMediaNotFound if none matches.
func (r *MediaRepository) GetMediaByID(ctx context.Context, id int64) (*Media, error) {
	stmt := `SELECT ` + mediaColumns + ` FROM media WHERE id = $1`
	row := r.pool.QueryRow(ctx, stmt, id)
	return scanMedia(row)
}

// GetMediaByTMDBID looks up a Media row by its TMDB id and media type (the pair migration 0004
// uniquely indexes). Returns ErrMediaNotFound if none matches.
func (r *MediaRepository) GetMediaByTMDBID(ctx context.Context, tmdbID int64, mediaType MediaType) (*Media, error) {
	stmt := `SELECT ` + mediaColumns + ` FROM media WHERE tmdb_id = $1 AND media_type = $2`
	row := r.pool.QueryRow(ctx, stmt, tmdbID, mediaType)
	return scanMedia(row)
}

// GetMediaByTVDBID looks up a TV Media row by its TVDB id -- #299's Sonarr library sync matches
// this way (Sonarr's own series resource doesn't reliably report a TMDB id), rather than by
// GetMediaByTMDBID. Returns ErrMediaNotFound if none matches.
func (r *MediaRepository) GetMediaByTVDBID(ctx context.Context, tvdbID int64) (*Media, error) {
	stmt := `SELECT ` + mediaColumns + ` FROM media WHERE tvdb_id = $1 AND media_type = 'tv'`
	row := r.pool.QueryRow(ctx, stmt, tvdbID)
	return scanMedia(row)
}

// GetMediaStatusBatch returns the status of every id in tmdbIDs that Castrarium actually tracks
// for mediaType, keyed by tmdb id, in a single query regardless of how many ids are requested --
// the batch lookup #89's discover/search/browse cards use for status badges, so a whole page of
// results doesn't cost one query per card. An id with no Media row is simply absent from the
// result, not an error -- "not tracked yet" is the normal case for most of a discover page.
func (r *MediaRepository) GetMediaStatusBatch(ctx context.Context, mediaType MediaType, tmdbIDs []int64) (map[int64]MediaStatus, error) {
	result := make(map[int64]MediaStatus, len(tmdbIDs))
	if len(tmdbIDs) == 0 {
		return result, nil
	}

	stmt := `SELECT tmdb_id, status FROM media WHERE media_type = $1 AND tmdb_id = ANY($2)`
	rows, err := r.pool.Query(ctx, stmt, mediaType, tmdbIDs)
	if err != nil {
		return nil, fmt.Errorf("querying media status batch: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tmdbID int64
		var status MediaStatus
		if err := rows.Scan(&tmdbID, &status); err != nil {
			return nil, fmt.Errorf("scanning media status row: %w", err)
		}
		result[tmdbID] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading media status rows: %w", err)
	}
	return result, nil
}

// UpdateMediaStatus sets both status tracks for id and returns the updated row. Returns
// ErrMediaNotFound if id doesn't exist.
func (r *MediaRepository) UpdateMediaStatus(ctx context.Context, id int64, status, status4k MediaStatus) (*Media, error) {
	stmt := `UPDATE media SET status = $2, status_4k = $3, updated_at = now()
		WHERE id = $1
		RETURNING ` + mediaColumns

	row := r.pool.QueryRow(ctx, stmt, id, status, status4k)
	return scanMedia(row)
}

// UpdateMediaStatusTrack sets only the standard or only the 4K status track for id, leaving the
// other untouched -- for callers (e.g. #44) that only know about one track at a time and must
// not clobber the other. Returns ErrMediaNotFound if id doesn't exist.
func (r *MediaRepository) UpdateMediaStatusTrack(ctx context.Context, id int64, is4k bool, status MediaStatus) (*Media, error) {
	var stmt string
	if is4k {
		stmt = `UPDATE media SET status_4k = $2, updated_at = now() WHERE id = $1 RETURNING ` + mediaColumns
	} else {
		stmt = `UPDATE media SET status = $2, updated_at = now() WHERE id = $1 RETURNING ` + mediaColumns
	}
	row := r.pool.QueryRow(ctx, stmt, id, status)
	return scanMedia(row)
}

// UpdateMediaServiceLink sets the external-service linkage (#43) for either the standard or 4K
// track of id, depending on is4k -- matching upstream's own is4k-branching update pattern
// (resetServiceData/the service-id columns), rather than a single shared set of columns.
// Returns ErrMediaNotFound if id doesn't exist.
func (r *MediaRepository) UpdateMediaServiceLink(ctx context.Context, id int64, is4k bool, serviceID, externalServiceID *int64, externalServiceSlug *string) (*Media, error) {
	var stmt string
	if is4k {
		stmt = `UPDATE media SET service_id_4k = $2, external_service_id_4k = $3, external_service_slug_4k = $4, updated_at = now()
			WHERE id = $1
			RETURNING ` + mediaColumns
	} else {
		stmt = `UPDATE media SET service_id = $2, external_service_id = $3, external_service_slug = $4, updated_at = now()
			WHERE id = $1
			RETURNING ` + mediaColumns
	}

	row := r.pool.QueryRow(ctx, stmt, id, serviceID, externalServiceID, externalServiceSlug)
	return scanMedia(row)
}

// DeleteMedia removes id's row entirely, cascading to its seasons and requests (migration
// 0004's foreign keys). Returns ErrMediaNotFound if no row matched.
func (r *MediaRepository) DeleteMedia(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM media WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting media: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMediaNotFound
	}
	return nil
}

const seasonColumns = `id, media_id, season_number, status, status_4k, created_at, updated_at`

// CreateSeason inserts a new Season row under mediaID.
func (r *MediaRepository) CreateSeason(ctx context.Context, mediaID int64, seasonNumber int, status, status4k MediaStatus) (*Season, error) {
	stmt := `INSERT INTO seasons (media_id, season_number, status, status_4k)
		VALUES ($1, $2, $3, $4)
		RETURNING ` + seasonColumns

	row := r.pool.QueryRow(ctx, stmt, mediaID, seasonNumber, status, status4k)
	return scanSeason(row)
}

// GetSeasonsByMediaID lists every season tracked under mediaID, ordered by season number.
func (r *MediaRepository) GetSeasonsByMediaID(ctx context.Context, mediaID int64) ([]*Season, error) {
	stmt := `SELECT ` + seasonColumns + ` FROM seasons WHERE media_id = $1 ORDER BY season_number`
	rows, err := r.pool.Query(ctx, stmt, mediaID)
	if err != nil {
		return nil, fmt.Errorf("querying seasons: %w", err)
	}
	defer rows.Close()

	var seasons []*Season
	for rows.Next() {
		s, err := scanSeason(rows)
		if err != nil {
			return nil, err
		}
		seasons = append(seasons, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading seasons: %w", err)
	}
	return seasons, nil
}

// UpdateSeasonStatus sets both status tracks for a season and returns the updated row. Returns
// ErrSeasonNotFound if id doesn't exist.
func (r *MediaRepository) UpdateSeasonStatus(ctx context.Context, id int64, status, status4k MediaStatus) (*Season, error) {
	stmt := `UPDATE seasons SET status = $2, status_4k = $3, updated_at = now()
		WHERE id = $1
		RETURNING ` + seasonColumns

	row := r.pool.QueryRow(ctx, stmt, id, status, status4k)
	return scanSeason(row)
}

func scanMedia(row pgx.Row) (*Media, error) {
	var m Media
	err := row.Scan(
		&m.ID, &m.MediaType, &m.TMDBID, &m.TVDBID, &m.IMDBID, &m.Status, &m.Status4K,
		&m.ServiceID, &m.ServiceID4K, &m.ExternalServiceID, &m.ExternalServiceID4K,
		&m.ExternalServiceSlug, &m.ExternalServiceSlug4K, &m.CreatedAt, &m.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMediaNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning media row: %w", err)
	}
	return &m, nil
}

func scanSeason(row pgx.Row) (*Season, error) {
	var s Season
	err := row.Scan(&s.ID, &s.MediaID, &s.SeasonNumber, &s.Status, &s.Status4K, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSeasonNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning season row: %w", err)
	}
	return &s, nil
}
