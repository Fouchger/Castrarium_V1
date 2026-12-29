package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SeriesNumbering returns which source numbers a series' episodes, "tmdb" or "tvdb", and the series' TVDB id.
func SeriesNumbering(ctx context.Context, pool *pgxpool.Pool, seriesID int) (numbering string, tvdbID int, err error) {
	err = pool.QueryRow(ctx, `SELECT numbering, tvdb_id FROM series_library WHERE id = $1`, seriesID).Scan(&numbering, &tvdbID)
	return numbering, tvdbID, err
}

// SetEpisodeTVDB records which TVDB episode the row at a season's number is, and its absolute number.
func SetEpisodeTVDB(ctx context.Context, pool *pgxpool.Pool, seasonID, episodeNumber, tvdbID, absolute int) error {
	_, err := pool.Exec(ctx, `UPDATE episode SET tvdb_id = $3, absolute_number = $4 WHERE season_id = $1 AND episode_number = $2`,
		seasonID, episodeNumber, tvdbID, absolute)
	return err
}

// UseTVDBNumbering marks a series which has no episodes yet as TVDB numbered, and reports whether it did.
func UseTVDBNumbering(ctx context.Context, pool *pgxpool.Pool, seriesID int) (bool, error) {
	tag, err := pool.Exec(ctx, `UPDATE series_library SET numbering = 'tvdb' WHERE id = $1 AND tvdb_id > 0
		AND NOT EXISTS (SELECT 1 FROM episode e JOIN season s ON s.id = e.season_id WHERE s.series_id = $1)`, seriesID)
	return tag.RowsAffected() == 1, err
}
