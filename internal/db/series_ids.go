package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SetSeriesExternalIDs stores a series' TVDB and IMDb ids. An id the metadata no longer gives (0 or "") is kept.
// folderPath, unless "", pins the series to the folder it already has.
func SetSeriesExternalIDs(ctx context.Context, pool *pgxpool.Pool, id, tvdbID int, imdbID, folderPath string) error {
	_, err := pool.Exec(ctx, `
		UPDATE series_library SET
			tvdb_id = COALESCE(NULLIF($1, 0), tvdb_id), imdb_id = COALESCE(NULLIF($2, ''), imdb_id),
			folder_path = COALESCE(NULLIF($3, ''), folder_path)
		WHERE id = $4`, tvdbID, imdbID, folderPath, id)
	return err
}
