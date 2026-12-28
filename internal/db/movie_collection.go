package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsureMovieCollections stores, unmonitored, every collection a library
// movie belongs to that isn't stored yet, with that movie's options, as
// Radarr does when it refreshes a movie.
func EnsureMovieCollections(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		WITH added AS (
			INSERT INTO movie_collection (tmdb_id, monitored, title, quality_profile_id, root_folder, minimum_availability)
			SELECT DISTINCT ON (collection_tmdb_id) collection_tmdb_id, false, collection_title,
				quality_profile_id, root_folder, minimum_availability
			FROM movie_library WHERE collection_tmdb_id > 0
			ORDER BY collection_tmdb_id, added_at, id
			ON CONFLICT (tmdb_id) DO NOTHING
			RETURNING tmdb_id
		)
		INSERT INTO collection_tag (collection_tmdb_id, tag_id)
		SELECT DISTINCT a.tmdb_id, t.tag_id FROM added a
		JOIN movie_library ml ON ml.collection_tmdb_id = a.tmdb_id
		JOIN movie_tag t ON t.movie_id = ml.id
		ON CONFLICT DO NOTHING`); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `
		UPDATE movie_collection c SET title = ml.collection_title FROM movie_library ml
		WHERE c.title = '' AND ml.collection_tmdb_id = c.tmdb_id`)
	return err
}

// SetMovieCollection stores a collection's monitoring options.
func SetMovieCollection(ctx context.Context, pool *pgxpool.Pool, c models.MovieCollection) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO movie_collection (tmdb_id, monitored, quality_profile_id, root_folder, minimum_availability, search_on_add)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tmdb_id) DO UPDATE SET monitored = $2, quality_profile_id = $3,
			root_folder = $4, minimum_availability = $5, search_on_add = $6
	`, c.TmdbID, c.Monitored, c.QualityProfileID, c.RootFolder, c.MinimumAvailability, c.SearchOnAdd)
	return err
}

// MonitorMovieCollection turns a collection's monitoring on. A stored
// collection keeps its own options; c's apply to a new one.
func MonitorMovieCollection(ctx context.Context, pool *pgxpool.Pool, c models.MovieCollection) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO movie_collection (tmdb_id, monitored, quality_profile_id, root_folder, minimum_availability, search_on_add)
		VALUES ($1, true, $2, $3, $4, $5)
		ON CONFLICT (tmdb_id) DO UPDATE SET monitored = true,
			root_folder = COALESCE(NULLIF(movie_collection.root_folder, ''), EXCLUDED.root_folder)
	`, c.TmdbID, c.QualityProfileID, c.RootFolder, c.MinimumAvailability, c.SearchOnAdd)
	return err
}

const movieCollectionSelect = `
	SELECT c.tmdb_id, c.monitored, c.quality_profile_id, c.root_folder, c.minimum_availability,
		c.search_on_add, c.title, c.overview, c.poster_path, c.backdrop_path, c.last_info_sync,
		COALESCE((SELECT array_agg(tag_id ORDER BY tag_id) FROM collection_tag WHERE collection_tmdb_id = c.tmdb_id), '{}')
	FROM movie_collection c`

func scanMovieCollection(row pgx.Row) (models.MovieCollection, error) {
	var c models.MovieCollection
	err := row.Scan(&c.TmdbID, &c.Monitored, &c.QualityProfileID, &c.RootFolder, &c.MinimumAvailability,
		&c.SearchOnAdd, &c.Title, &c.Overview, &c.PosterPath, &c.BackdropPath, &c.LastInfoSync, &c.Tags)
	return c, err
}

// GetMovieCollection returns one stored collection, or ErrNotFound.
func GetMovieCollection(ctx context.Context, pool *pgxpool.Pool, tmdbID int) (models.MovieCollection, error) {
	c, err := scanMovieCollection(pool.QueryRow(ctx, movieCollectionSelect+` WHERE c.tmdb_id = $1`, tmdbID))
	if err == pgx.ErrNoRows {
		return c, ErrNotFound
	}
	return c, err
}

// ListMovieCollections returns every stored collection, by title.
func ListMovieCollections(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieCollection, error) {
	rows, err := pool.Query(ctx, movieCollectionSelect+` ORDER BY lower(c.title), c.tmdb_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MovieCollection
	for rows.Next() {
		c, err := scanMovieCollection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RemoveMovieCollection forgets a collection and its movies.
func RemoveMovieCollection(ctx context.Context, pool *pgxpool.Pool, tmdbID int) error {
	_, err := pool.Exec(ctx, `DELETE FROM movie_collection WHERE tmdb_id = $1`, tmdbID)
	return err
}

// SetCollectionInfo stores what a refresh read from TMDB, replacing the
// collection's movies.
func SetCollectionInfo(ctx context.Context, pool *pgxpool.Pool, c models.MovieCollection, movies []models.CollectionMovie) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE movie_collection SET title = $2, overview = $3, poster_path = $4, backdrop_path = $5,
			last_info_sync = now() WHERE tmdb_id = $1`,
		c.TmdbID, c.Title, c.Overview, c.PosterPath, c.BackdropPath)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM collection_movie WHERE collection_tmdb_id = $1`, c.TmdbID); err != nil {
		return err
	}
	for _, m := range movies {
		genres := m.Genres
		if genres == nil {
			genres = []string{}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO collection_movie (collection_tmdb_id, tmdb_id, title, year, overview, poster_path,
				in_cinemas, digital_release, physical_release, runtime, genres, certification, imdb_id,
				youtube_trailer_id, tmdb_rating, tmdb_votes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			ON CONFLICT DO NOTHING`,
			c.TmdbID, m.TmdbID, m.Title, m.Year, m.Overview, m.PosterPath, m.InCinemas, m.DigitalRelease,
			m.PhysicalRelease, m.Runtime, genres, m.Certification, m.ImdbID, m.YoutubeTrailerID,
			m.TmdbRating, m.TmdbVotes); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ListCollectionMovies returns the stored movies of one collection, or of
// every collection when tmdbID is 0, each with its place in the library and
// on the exclusion list. In release order.
func ListCollectionMovies(ctx context.Context, pool *pgxpool.Pool, tmdbID int) (map[int][]models.CollectionMovie, error) {
	rows, err := pool.Query(ctx, `
		SELECT cm.collection_tmdb_id, cm.tmdb_id, cm.title, cm.year, cm.overview, cm.poster_path,
			cm.in_cinemas, cm.digital_release, cm.physical_release, cm.runtime, cm.genres,
			cm.certification, cm.imdb_id, cm.youtube_trailer_id, cm.tmdb_rating, cm.tmdb_votes,
			COALESCE(ml.id, 0), COALESCE(ml.monitored, false), COALESCE(ml.has_file, false),
			COALESCE(ml.minimum_availability, ''),
			EXISTS(SELECT 1 FROM import_exclusion e WHERE e.tmdb_id = cm.tmdb_id)
		FROM collection_movie cm
		LEFT JOIN LATERAL (
			SELECT id, monitored, has_file, minimum_availability FROM movie_library
			WHERE tmdb_id = cm.tmdb_id ORDER BY version LIMIT 1
		) ml ON true
		WHERE $1 = 0 OR cm.collection_tmdb_id = $1
		ORDER BY cm.collection_tmdb_id, cm.year = 0, cm.year, NULLIF(cm.in_cinemas, ''), cm.title`, tmdbID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int][]models.CollectionMovie{}
	for rows.Next() {
		var collection int
		var m models.CollectionMovie
		if err := rows.Scan(&collection, &m.TmdbID, &m.Title, &m.Year, &m.Overview, &m.PosterPath,
			&m.InCinemas, &m.DigitalRelease, &m.PhysicalRelease, &m.Runtime, &m.Genres,
			&m.Certification, &m.ImdbID, &m.YoutubeTrailerID, &m.TmdbRating, &m.TmdbVotes,
			&m.LibraryID, &m.Monitored, &m.HasFile, &m.MinimumAvailability, &m.IsExcluded); err != nil {
			return nil, err
		}
		m.IsExisting = m.LibraryID != 0
		out[collection] = append(out[collection], m)
	}
	return out, rows.Err()
}

// ApplyCollectionTags replaces a collection's tags.
func ApplyCollectionTags(ctx context.Context, pool *pgxpool.Pool, tmdbID int, tags []int) error {
	if _, err := pool.Exec(ctx, `DELETE FROM collection_tag WHERE collection_tmdb_id = $1`, tmdbID); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO collection_tag (collection_tmdb_id, tag_id)
		SELECT $1, id FROM tag WHERE id = ANY($2)`, tmdbID, tags)
	return err
}

// SetCollectionMoviesMonitored monitors or unmonitors every library movie of
// a collection.
func SetCollectionMoviesMonitored(ctx context.Context, pool *pgxpool.Pool, tmdbID int, monitored bool) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET monitored = $2 WHERE collection_tmdb_id = $1`, tmdbID, monitored)
	return err
}
