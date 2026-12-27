package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListMovieIndex returns the library with the metadata, file size and tags
// Radarr's Movie index works from. Status, availability and paths are the
// caller's to fill in.
func ListMovieIndex(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieIndexItem, error) {
	library, err := ListMovieLibrary(ctx, pool)
	if err != nil {
		return nil, err
	}
	items := make([]models.MovieIndexItem, len(library))
	byID := make(map[int]*models.MovieIndexItem, len(library))
	for i, entry := range library {
		entry.CutoffUnmet = entry.HasFile && models.IsCutoffUnmet(entry.FileQuality, entry.QualityCutoff)
		items[i] = models.MovieIndexItem{MovieLibraryEntry: entry, Tags: []int{}}
		items[i].Genres, items[i].Keywords = []string{}, []string{}
		byID[entry.ID] = &items[i]
	}

	rows, err := pool.Query(ctx, `
		SELECT id, original_title, overview, studio, genres, keywords, certification,
		       original_language, runtime, popularity, tmdb_rating, tmdb_votes, in_cinemas,
		       digital_release, physical_release, imdb_id, youtube_trailer_id,
		       collection_tmdb_id, collection_title, file_size
		FROM movie_library`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, collectionID int
		var collectionTitle string
		var size int64
		var m models.MovieMetadata
		if err := rows.Scan(&id, &m.OriginalTitle, &m.Overview, &m.Studio, &m.Genres, &m.Keywords,
			&m.Certification, &m.OriginalLanguage, &m.Runtime, &m.Popularity, &m.TmdbRating,
			&m.TmdbVotes, &m.InCinemas, &m.DigitalRelease, &m.PhysicalRelease, &m.ImdbID,
			&m.YoutubeTrailerID, &collectionID, &collectionTitle, &size); err != nil {
			return nil, err
		}
		if item := byID[id]; item != nil {
			item.MovieMetadata, item.SizeOnDisk = m, size
			if collectionID != 0 {
				item.Collection = &models.MovieIndexCollection{TmdbID: collectionID, Title: collectionTitle}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tags, err := pool.Query(ctx, `SELECT movie_id, tag_id FROM movie_tag ORDER BY tag_id`)
	if err != nil {
		return nil, err
	}
	defer tags.Close()
	for tags.Next() {
		var movieID, tagID int
		if err := tags.Scan(&movieID, &tagID); err != nil {
			return nil, err
		}
		if item := byID[movieID]; item != nil {
			item.Tags = append(item.Tags, tagID)
		}
	}
	return items, tags.Err()
}

// ListGrabbedMovieHashes maps the torrent hash of every grabbed release to
// its movie.
func ListGrabbedMovieHashes(ctx context.Context, pool *pgxpool.Pool) (map[string]int, error) {
	rows, err := pool.Query(ctx, `
		SELECT lower(torrent_hash), movie_id FROM download_history
		WHERE event_type = 'grabbed' AND movie_id IS NOT NULL AND torrent_hash IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var hash string
		var id int
		if err := rows.Scan(&hash, &id); err != nil {
			return nil, err
		}
		out[hash] = id
	}
	return out, rows.Err()
}

// SetMovieMetadata stores a refresh. Title and year are left alone: they
// decide the folder name of a movie with no recorded folder.
func SetMovieMetadata(ctx context.Context, pool *pgxpool.Pool, id int, m models.MovieMetadata) error {
	if m.Genres == nil {
		m.Genres = []string{}
	}
	if m.Keywords == nil {
		m.Keywords = []string{}
	}
	_, err := pool.Exec(ctx, `
		UPDATE movie_library SET
			poster_path = COALESCE(NULLIF($1, ''), poster_path), original_title = $2, overview = $3,
			studio = $4, genres = $5, keywords = $6, certification = $7, original_language = $8,
			runtime = $9, popularity = $10, tmdb_rating = $11, tmdb_votes = $12, in_cinemas = $13,
			digital_release = $14, physical_release = $15, imdb_id = $16, youtube_trailer_id = $17,
			collection_tmdb_id = $18, collection_title = $19, metadata_refreshed_at = now()
		WHERE id = $20`,
		m.PosterPath, m.OriginalTitle, m.Overview, m.Studio, m.Genres, m.Keywords, m.Certification,
		m.OriginalLanguage, m.Runtime, m.Popularity, m.TmdbRating, m.TmdbVotes, m.InCinemas,
		m.DigitalRelease, m.PhysicalRelease, m.ImdbID, m.YoutubeTrailerID, m.CollectionTmdbID,
		m.CollectionTitle, id)
	return err
}

// ListUnrefreshedMovieIDs returns movies whose metadata was never read.
func ListUnrefreshedMovieIDs(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM movie_library WHERE metadata_refreshed_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// UpdateMovie saves the fields Radarr's Edit dialogs change.
func UpdateMovie(ctx context.Context, pool *pgxpool.Pool, m models.MovieLibraryEntry) error {
	_, err := pool.Exec(ctx, `
		UPDATE movie_library SET
			monitored = $1, quality_profile_id = $2, minimum_availability = $3,
			root_folder = $4, folder_path = NULLIF($5, '')
		WHERE id = $6`,
		m.Monitored, m.QualityProfileID, m.MinimumAvailability, m.RootFolder, m.FolderPath, m.ID)
	return err
}

// ApplyMovieTags adds, removes or replaces a movie's tags.
func ApplyMovieTags(ctx context.Context, pool *pgxpool.Pool, movieID int, tags []int, apply string) error {
	switch apply {
	case "remove":
		_, err := pool.Exec(ctx, `DELETE FROM movie_tag WHERE movie_id = $1 AND tag_id = ANY($2)`, movieID, tags)
		return err
	case "replace":
		if _, err := pool.Exec(ctx, `DELETE FROM movie_tag WHERE movie_id = $1`, movieID); err != nil {
			return err
		}
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO movie_tag (movie_id, tag_id)
		SELECT $1, id FROM tag WHERE id = ANY($2)
		ON CONFLICT DO NOTHING`, movieID, tags)
	return err
}

// SetMovieFileSize records the size of a movie's file.
func SetMovieFileSize(ctx context.Context, pool *pgxpool.Pool, movieID int, size int64) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET file_size = $1 WHERE id = $2`, size, movieID)
	return err
}

// AddImportExclusion keeps monitored collections from adding a movie again.
func AddImportExclusion(ctx context.Context, pool *pgxpool.Pool, tmdbID int, title string) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO import_exclusion (tmdb_id, title) VALUES ($1, $2) ON CONFLICT DO NOTHING`, tmdbID, title)
	return err
}

// RemoveImportExclusion forgets an exclusion, for a movie added by hand.
func RemoveImportExclusion(ctx context.Context, pool *pgxpool.Pool, tmdbID int) error {
	_, err := pool.Exec(ctx, `DELETE FROM import_exclusion WHERE tmdb_id = $1`, tmdbID)
	return err
}

// IsImportExcluded reports whether a movie is on the exclusion list.
func IsImportExcluded(ctx context.Context, pool *pgxpool.Pool, tmdbID int) (bool, error) {
	var excluded bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM import_exclusion WHERE tmdb_id = $1)`, tmdbID).Scan(&excluded)
	return excluded, err
}
