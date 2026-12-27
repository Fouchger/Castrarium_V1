package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AddBlocklistedRelease blocks a release of one movie.
func AddBlocklistedRelease(ctx context.Context, pool *pgxpool.Pool, b models.BlocklistedRelease) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO release_blocklist (movie_id, source_title, torrent_hash, indexer_name, message)
		VALUES ($1, $2, lower($3), $4, $5)`, b.MovieID, b.SourceTitle, b.TorrentHash, b.IndexerName, b.Message)
	return err
}

// ListBlocklistedReleases returns the releases blocked for a movie.
func ListBlocklistedReleases(ctx context.Context, pool *pgxpool.Pool, movieID int) ([]models.BlocklistedRelease, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, movie_id, source_title, torrent_hash, indexer_name, message
		FROM release_blocklist WHERE movie_id = $1`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.BlocklistedRelease
	for rows.Next() {
		var b models.BlocklistedRelease
		if err := rows.Scan(&b.ID, &b.MovieID, &b.SourceTitle, &b.TorrentHash, &b.IndexerName, &b.Message); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
