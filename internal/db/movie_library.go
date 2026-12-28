package db

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadyInLibrary is returned by AddMovieToLibrary for a tmdbId already
// in the library.
var ErrAlreadyInLibrary = errors.New("movie already in library")

const movieLibraryColumns = `
	ml.id, ml.tmdb_id, ml.title, ml.year, ml.poster_path, ml.monitored,
	ml.quality_profile_id, qp.name, qp.cutoff, qp.upgrade_allowed, qp.items, ml.root_folder, ml.has_file,
	ml.file_quality, ml.added_at, ml.folder_path, ml.minimum_availability,
	ml.version
`

const movieLibraryFrom = `FROM movie_library ml JOIN quality_profile qp ON qp.id = ml.quality_profile_id`

// AddMovieToLibrary adds a title to Castrarium's own movie library
// (see internal/models.MovieLibraryEntry), monitored by default. Returns
// ErrAlreadyInLibrary if tmdbID is already there.
func AddMovieToLibrary(ctx context.Context, pool *pgxpool.Pool, tmdbID int, title string, year int, posterPath string, qualityProfileID int, rootFolder string) (models.MovieLibraryEntry, error) {
	var exists int
	err := pool.QueryRow(ctx, `SELECT id FROM movie_library WHERE tmdb_id = $1`, tmdbID).Scan(&exists)
	if err == nil {
		return models.MovieLibraryEntry{}, ErrAlreadyInLibrary
	} else if err != pgx.ErrNoRows {
		return models.MovieLibraryEntry{}, err
	}

	var id int
	err = pool.QueryRow(ctx, `
		INSERT INTO movie_library (tmdb_id, title, year, poster_path, quality_profile_id, root_folder)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, tmdbID, title, nullableInt(year), posterPath, qualityProfileID, rootFolder).Scan(&id)
	if err != nil {
		return models.MovieLibraryEntry{}, err
	}
	return GetMovieLibraryEntry(ctx, pool, id)
}

// AddMovieVersion adds another copy of a movie already in the library.
func AddMovieVersion(ctx context.Context, pool *pgxpool.Pool, tmdbID, version int, title string, year int, posterPath string, qualityProfileID int, rootFolder string) (models.MovieLibraryEntry, error) {
	var id int
	err := pool.QueryRow(ctx, `
		INSERT INTO movie_library (tmdb_id, version, title, year, poster_path, quality_profile_id, root_folder)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, tmdbID, version, title, nullableInt(year), posterPath, qualityProfileID, rootFolder).Scan(&id)
	if err != nil {
		return models.MovieLibraryEntry{}, err
	}
	return GetMovieLibraryEntry(ctx, pool, id)
}

// ListMovieVersions returns every library entry of a movie, the first one
// first.
func ListMovieVersions(ctx context.Context, pool *pgxpool.Pool, tmdbID int) ([]models.MovieLibraryEntry, error) {
	all, err := queryMovieLibrary(ctx, pool, "1 = 1", "ml.version ASC")
	if err != nil {
		return nil, err
	}
	var out []models.MovieLibraryEntry
	for _, m := range all {
		if m.TmdbID == tmdbID {
			out = append(out, m)
		}
	}
	return out, nil
}

// GetMovieLibraryEntry looks up a single library entry by id.
func GetMovieLibraryEntry(ctx context.Context, pool *pgxpool.Pool, id int) (models.MovieLibraryEntry, error) {
	row := pool.QueryRow(ctx, `SELECT `+movieLibraryColumns+` `+movieLibraryFrom+` WHERE ml.id = $1`, id)
	entry, err := scanMovieLibraryEntry(row)
	if err == pgx.ErrNoRows {
		return models.MovieLibraryEntry{}, ErrNotFound
	}
	return entry, err
}

// GetMovieLibraryEntryByTmdbID looks up a library entry by its TMDB id --
// what issue #15 resolves ErrAlreadyInLibrary to, so enqueueing a search
// for an already-library movie (e.g. re-requested after being removed and
// re-added) still finds the right entry.
func GetMovieLibraryEntryByTmdbID(ctx context.Context, pool *pgxpool.Pool, tmdbID int) (models.MovieLibraryEntry, error) {
	row := pool.QueryRow(ctx, `SELECT `+movieLibraryColumns+` `+movieLibraryFrom+` WHERE ml.tmdb_id = $1 ORDER BY ml.version LIMIT 1`, tmdbID)
	entry, err := scanMovieLibraryEntry(row)
	if err == pgx.ErrNoRows {
		return models.MovieLibraryEntry{}, ErrNotFound
	}
	return entry, err
}

// ListMovieLibrary returns the whole library, alphabetically by title —
// matching the A-Z-indexed grid the dashboard renders.
func ListMovieLibrary(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieLibraryEntry, error) {
	return queryMovieLibrary(ctx, pool, "1 = 1", "ml.title ASC")
}

// ListMissingMovies returns monitored library movies with no file yet,
// mirroring Radarr's Wanted > Missing.
func ListMissingMovies(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieLibraryEntry, error) {
	return queryMovieLibrary(ctx, pool, "ml.monitored AND NOT ml.has_file", "ml.title ASC")
}

// ListCutoffUnmetMovies returns monitored library movies that have a file
// but whose quality ranks below their profile's cutoff, mirroring Radarr's
// Wanted > Cutoff Unmet. The comparison happens in Go (models.QualityProfile)
// since each profile orders the qualities itself.
func ListCutoffUnmetMovies(ctx context.Context, pool *pgxpool.Pool) ([]models.MovieLibraryEntry, error) {
	all, err := queryMovieLibrary(ctx, pool, "ml.monitored AND ml.has_file", "ml.title ASC")
	if err != nil {
		return nil, err
	}
	var out []models.MovieLibraryEntry
	for _, m := range all {
		if m.Profile.CutoffUnmet(m.FileQuality) {
			m.CutoffUnmet = true
			out = append(out, m)
		}
	}
	return out, nil
}

func queryMovieLibrary(ctx context.Context, pool *pgxpool.Pool, where, orderBy string) ([]models.MovieLibraryEntry, error) {
	rows, err := pool.Query(ctx, `SELECT `+movieLibraryColumns+` `+movieLibraryFrom+` WHERE `+where+` ORDER BY `+orderBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MovieLibraryEntry
	for rows.Next() {
		entry, err := scanMovieLibraryEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// SetMovieMonitored toggles a library entry's monitored flag.
func SetMovieMonitored(ctx context.Context, pool *pgxpool.Pool, id int, monitored bool) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET monitored = $1 WHERE id = $2`, monitored, id)
	return err
}

// SetMovieQualityProfile changes a library entry's quality profile.
func SetMovieQualityProfile(ctx context.Context, pool *pgxpool.Pool, id, qualityProfileID int) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET quality_profile_id = $1 WHERE id = $2`, qualityProfileID, id)
	return err
}

// MarkMovieImported sets a library entry's file quality and marks it as
// having a file, the Go equivalent of Radarr's import step completing for a
// title (see internal/httpapi/download_monitor.go, which calls this once a
// grabbed torrent finishes downloading, and library_import_handlers.go,
// which calls it for a manually-matched existing file).
//
// It also marks the title AVAILABLE in the media table directly, instead of
// leaving that to Plex's own periodic/manual scan: the library entry and the
// media row must not be able to disagree about whether we have a file (see
// issue #261). This mirrors the real Radarr/Sonarr, where the component that
// performs the import also owns the availability fact. The two writes are
// sequential, not one transaction -- both are idempotent, so a crash between
// them just means Plex's own scan catches up the media row later, same as
// today, rather than leaving a permanent disagreement.
func MarkMovieImported(ctx context.Context, pool *pgxpool.Pool, id int, fileQuality string) error {
	var tmdbID int
	err := pool.QueryRow(ctx, `
		UPDATE movie_library SET has_file = true, file_quality = $1
		WHERE id = $2
		RETURNING tmdb_id
	`, fileQuality, id).Scan(&tmdbID)
	if err != nil {
		return err
	}
	_, _, err = MarkMediaAvailable(ctx, pool, "movie", tmdbID)
	return err
}

// RemoveMovieFromLibrary deletes a library entry (does not touch any file on
// disk — this phase has no file management, see issue #195).
func RemoveMovieFromLibrary(ctx context.Context, pool *pgxpool.Pool, id int) error {
	// A collection goes with its last library movie, as in Radarr. The other
	// movies are read from before the delete, so it is excluded by id.
	_, err := pool.Exec(ctx, `
		WITH gone AS (DELETE FROM movie_library WHERE id = $1 RETURNING id, collection_tmdb_id)
		DELETE FROM movie_collection c USING gone
		WHERE c.tmdb_id = gone.collection_tmdb_id AND NOT EXISTS (
			SELECT 1 FROM movie_library ml WHERE ml.collection_tmdb_id = c.tmdb_id AND ml.id <> gone.id)`, id)
	return err
}

func scanMovieLibraryEntry(row pgx.Row) (models.MovieLibraryEntry, error) {
	var e models.MovieLibraryEntry
	var year *int
	var posterPath, fileQuality, cutoff, folderPath *string
	var items []byte
	if err := row.Scan(
		&e.ID, &e.TmdbID, &e.Title, &year, &posterPath, &e.Monitored,
		&e.QualityProfileID, &e.QualityProfile, &cutoff, &e.Profile.UpgradeAllowed, &items, &e.RootFolder, &e.HasFile,
		&fileQuality, &e.AddedAt, &folderPath, &e.MinimumAvailability, &e.Version,
	); err != nil {
		return models.MovieLibraryEntry{}, err
	}
	if year != nil {
		e.Year = *year
	}
	if posterPath != nil {
		e.PosterPath = *posterPath
	}
	if fileQuality != nil {
		e.FileQuality = *fileQuality
	}
	if folderPath != nil {
		e.FolderPath = *folderPath
	}
	if cutoff != nil {
		e.Profile.Cutoff = *cutoff
	}
	if err := json.Unmarshal(items, &e.Profile.Items); err != nil {
		return models.MovieLibraryEntry{}, err
	}
	return e, nil
}

func nullableInt(v int) any {
	if v == 0 {
		return nil
	}
	return v
}

// ListMovieFolderPaths returns every folder a library movie was imported
// from, what Radarr's MovieRepository.AllMoviePaths() is used for.
func ListMovieFolderPaths(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, `SELECT folder_path FROM movie_library WHERE folder_path IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]bool{}
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		out[path] = true
	}
	return out, rows.Err()
}

// SetMovieImportOptions records what Library Import chose for a title it
// has just added.
func SetMovieImportOptions(ctx context.Context, pool *pgxpool.Pool, id int, folderPath string, monitored bool, minimumAvailability string) error {
	_, err := pool.Exec(ctx,
		`UPDATE movie_library SET folder_path = NULLIF($1, ''), monitored = $2, minimum_availability = $3 WHERE id = $4`,
		folderPath, monitored, minimumAvailability, id)
	return err
}

// AdoptMovie gives an entry that has no file the folder settings of an
// import.
func AdoptMovie(ctx context.Context, pool *pgxpool.Pool, id int, rootFolder string, qualityProfileID int) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET root_folder = $1, quality_profile_id = $2 WHERE id = $3`,
		rootFolder, qualityProfileID, id)
	return err
}

// SetMovieFolderPath records which folder holds a movie.
func SetMovieFolderPath(ctx context.Context, pool *pgxpool.Pool, id int, folderPath string) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET folder_path = $1 WHERE id = $2`, folderPath, id)
	return err
}

// SetMovieLocation records where a movie's folder now is.
func SetMovieLocation(ctx context.Context, pool *pgxpool.Pool, id int, rootFolder, folderPath string) error {
	_, err := pool.Exec(ctx, `UPDATE movie_library SET root_folder = $1, folder_path = $2 WHERE id = $3`,
		rootFolder, folderPath, id)
	return err
}

// MarkMovieFileMissing records that a movie's file is gone from disk, and
// stops reporting the title as available.
func MarkMovieFileMissing(ctx context.Context, pool *pgxpool.Pool, id int) error {
	var tmdbID int
	err := pool.QueryRow(ctx, `
		UPDATE movie_library SET has_file = false, file_quality = NULL, file_size = 0
		WHERE id = $1
		RETURNING tmdb_id
	`, id).Scan(&tmdbID)
	if err != nil {
		return err
	}
	if err := DeleteMovieFileRecords(ctx, pool, id); err != nil {
		return err
	}
	_, err = pool.Exec(ctx,
		`UPDATE media SET status = $1, updated_at = now() WHERE media_type = 'movie' AND tmdb_id = $2 AND status = $3
		 AND NOT EXISTS (SELECT 1 FROM movie_library WHERE tmdb_id = $2 AND has_file)`,
		models.MediaStatusDeleted, tmdbID, models.MediaStatusAvailable)
	return err
}
