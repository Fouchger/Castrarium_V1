package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MovieSearchMetadata is what searching for a movie needs from its refresh.
type MovieSearchMetadata struct {
	OriginalTitle    string
	OriginalLanguage string
	ImdbID           string
	// Runtime in minutes, 0 when unknown.
	Runtime int
}

// GetMovieSearchMetadata reads a movie's search metadata.
func GetMovieSearchMetadata(ctx context.Context, pool *pgxpool.Pool, movieID int) (MovieSearchMetadata, error) {
	var m MovieSearchMetadata
	err := pool.QueryRow(ctx, `
		SELECT original_title, original_language, imdb_id, runtime FROM movie_library WHERE id = $1`, movieID).
		Scan(&m.OriginalTitle, &m.OriginalLanguage, &m.ImdbID, &m.Runtime)
	return m, err
}
