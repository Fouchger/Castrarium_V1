package db

import (
	"context"
	"encoding/json"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListMovieFiles returns a movie's recorded files, the newest first: the
// first is the one the movie counts as its own.
func ListMovieFiles(ctx context.Context, pool *pgxpool.Pool, movieID int) ([]models.MovieFile, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, movie_id, relative_path, size, date_added, quality, proper, real,
		       languages, release_group, edition, indexer_flags, media_info
		FROM movie_file WHERE movie_id = $1 ORDER BY date_added DESC, id DESC`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.MovieFile{}
	for rows.Next() {
		var f models.MovieFile
		var info []byte
		if err := rows.Scan(&f.ID, &f.MovieID, &f.RelativePath, &f.Size, &f.DateAdded, &f.Quality,
			&f.Proper, &f.Real, &f.LanguageIDs, &f.ReleaseGroup, &f.Edition, &f.IndexerFlags, &info); err != nil {
			return nil, err
		}
		if info != nil {
			if err := json.Unmarshal(info, &f.MediaInfo); err != nil {
				return nil, err
			}
		}
		f.Languages = models.LanguagesByID(f.LanguageIDs)
		out = append(out, f)
	}
	return out, rows.Err()
}

// SaveMovieFile adds a file, replacing any record of the same path.
func SaveMovieFile(ctx context.Context, pool *pgxpool.Pool, f models.MovieFile) error {
	info, err := mediaInfoJSON(f.MediaInfo)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO movie_file (movie_id, relative_path, size, quality, proper, real,
		                        languages, release_group, edition, indexer_flags, media_info)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (movie_id, relative_path) DO UPDATE SET
			size = EXCLUDED.size, date_added = now(), quality = EXCLUDED.quality,
			proper = EXCLUDED.proper, real = EXCLUDED.real, languages = EXCLUDED.languages,
			release_group = EXCLUDED.release_group, edition = EXCLUDED.edition,
			indexer_flags = EXCLUDED.indexer_flags, media_info = EXCLUDED.media_info`,
		f.MovieID, f.RelativePath, f.Size, f.Quality, f.Proper, f.Real,
		f.LanguageIDs, f.ReleaseGroup, f.Edition, f.IndexerFlags, info)
	return err
}

// UpdateMovieFile stores what may be edited about a file.
func UpdateMovieFile(ctx context.Context, pool *pgxpool.Pool, f models.MovieFile) error {
	_, err := pool.Exec(ctx, `
		UPDATE movie_file SET quality = $1, proper = $2, real = $3, languages = $4,
		       release_group = $5, edition = $6, indexer_flags = $7
		WHERE id = $8`,
		f.Quality, f.Proper, f.Real, f.LanguageIDs, f.ReleaseGroup, f.Edition, f.IndexerFlags, f.ID)
	return err
}

// SetMovieFileOnDisk records where a file is, its size and what was read
// from it.
func SetMovieFileOnDisk(ctx context.Context, pool *pgxpool.Pool, f models.MovieFile) error {
	info, err := mediaInfoJSON(f.MediaInfo)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE movie_file SET relative_path = $1, size = $2, media_info = $3 WHERE id = $4`,
		f.RelativePath, f.Size, info, f.ID)
	return err
}

func DeleteMovieFileRecord(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM movie_file WHERE id = $1`, id)
	return err
}

func DeleteMovieFileRecords(ctx context.Context, pool *pgxpool.Pool, movieID int) error {
	_, err := pool.Exec(ctx, `DELETE FROM movie_file WHERE movie_id = $1`, movieID)
	return err
}

// SetMovieFileSummary copies the movie's own file onto its library entry.
func SetMovieFileSummary(ctx context.Context, pool *pgxpool.Pool, movieID int, quality string, size int64) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET file_quality = $1, file_size = $2 WHERE id = $3 AND has_file`,
		quality, size, movieID)
	return err
}

func mediaInfoJSON(info *models.MediaInfo) ([]byte, error) {
	if info == nil {
		return nil, nil
	}
	return json.Marshal(info)
}

// MovieOriginalLanguage is TMDB's ISO code of a movie's language, or "".
func MovieOriginalLanguage(ctx context.Context, pool *pgxpool.Pool, movieID int) (string, error) {
	var code string
	err := pool.QueryRow(ctx, `SELECT original_language FROM movie_library WHERE id = $1`, movieID).Scan(&code)
	return code, err
}
