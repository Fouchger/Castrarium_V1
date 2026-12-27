package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListMovieHistory returns a movie's history, newest first.
func ListMovieHistory(ctx context.Context, pool *pgxpool.Pool, movieID int) ([]models.DownloadHistoryEntry, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+`
		WHERE dh.movie_id = $1
		ORDER BY dh.created_at DESC`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.DownloadHistoryEntry{}
	for rows.Next() {
		entry, err := scanDownloadHistoryEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}
