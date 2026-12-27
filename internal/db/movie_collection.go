package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SetMovieCollection stores a collection's monitoring options.
func SetMovieCollection(ctx context.Context, pool *pgxpool.Pool, c models.MovieCollection) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO movie_collection (tmdb_id, monitored, quality_profile_id, root_folder, minimum_availability)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tmdb_id) DO UPDATE SET monitored = $2, quality_profile_id = $3,
			root_folder = $4, minimum_availability = $5
	`, c.TmdbID, c.Monitored, c.QualityProfileID, c.RootFolder, c.MinimumAvailability)
	return err
}

// ListMovieCollections returns every collection with stored options.
func ListMovieCollections(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieCollection, error) {
	rows, err := pool.Query(ctx, `SELECT tmdb_id, monitored, quality_profile_id, root_folder, minimum_availability FROM movie_collection`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MovieCollection
	for rows.Next() {
		var c models.MovieCollection
		if err := rows.Scan(&c.TmdbID, &c.Monitored, &c.QualityProfileID, &c.RootFolder, &c.MinimumAvailability); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
