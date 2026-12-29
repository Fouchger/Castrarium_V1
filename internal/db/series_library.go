package db

import (
	"context"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSeriesAlreadyInLibrary is returned by AddSeriesToLibrary for a tmdbId
// already in the library.
var ErrSeriesAlreadyInLibrary = errors.New("series already in library")

const seriesLibraryColumns = `
	sl.id, sl.tmdb_id, sl.title, sl.year, sl.poster_path, sl.monitored,
	sl.quality_profile_id, qp.name, sl.root_folder, sl.added_at,
	COALESCE(sl.folder_path, ''), sl.series_type, sl.season_folder, sl.status, sl.network,
	sl.genres, sl.certification, sl.original_language, sl.original_country, sl.rating,
	sl.monitor_new_items, sl.metadata_language, sl.tvdb_id, sl.imdb_id, sl.numbering
`

const seriesLibraryFrom = `FROM series_library sl JOIN quality_profile qp ON qp.id = sl.quality_profile_id`

// AddSeriesToLibrary adds a title to Castrarium's own series library (see
// internal/models.SeriesLibraryEntry), monitored by default. Returns
// ErrSeriesAlreadyInLibrary if tmdbID is already there.
func AddSeriesToLibrary(ctx context.Context, pool *pgxpool.Pool, tmdbID int, title string, year int, posterPath string, qualityProfileID int, rootFolder string) (models.SeriesLibraryEntry, error) {
	var exists int
	err := pool.QueryRow(ctx, `SELECT id FROM series_library WHERE tmdb_id = $1`, tmdbID).Scan(&exists)
	if err == nil {
		return models.SeriesLibraryEntry{}, ErrSeriesAlreadyInLibrary
	} else if err != pgx.ErrNoRows {
		return models.SeriesLibraryEntry{}, err
	}

	var id int
	err = pool.QueryRow(ctx, `
		INSERT INTO series_library (tmdb_id, title, year, poster_path, quality_profile_id, root_folder)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, tmdbID, title, nullableInt(year), posterPath, qualityProfileID, rootFolder).Scan(&id)
	if err != nil {
		return models.SeriesLibraryEntry{}, err
	}
	return GetSeriesLibraryEntry(ctx, pool, id)
}

// GetSeriesLibraryEntry looks up a single library entry by id.
func GetSeriesLibraryEntry(ctx context.Context, pool *pgxpool.Pool, id int) (models.SeriesLibraryEntry, error) {
	row := pool.QueryRow(ctx, `SELECT `+seriesLibraryColumns+` `+seriesLibraryFrom+` WHERE sl.id = $1`, id)
	entry, err := scanSeriesLibraryEntry(row)
	if err == pgx.ErrNoRows {
		return models.SeriesLibraryEntry{}, ErrNotFound
	}
	return entry, err
}

// GetSeriesLibraryEntryByTmdbID looks up a library entry by its TMDB id --
// what Library Import (issue #251) resolves ErrSeriesAlreadyInLibrary to,
// so re-importing episode files for a series already in the library still
// finds the right series to attach them to.
func GetSeriesLibraryEntryByTmdbID(ctx context.Context, pool *pgxpool.Pool, tmdbID int) (models.SeriesLibraryEntry, error) {
	row := pool.QueryRow(ctx, `SELECT `+seriesLibraryColumns+` `+seriesLibraryFrom+` WHERE sl.tmdb_id = $1`, tmdbID)
	entry, err := scanSeriesLibraryEntry(row)
	if err == pgx.ErrNoRows {
		return models.SeriesLibraryEntry{}, ErrNotFound
	}
	return entry, err
}

// ListSeriesLibrary returns the whole library, alphabetically by title —
// matching the A-Z-indexed grid the dashboard renders.
func ListSeriesLibrary(ctx context.Context, pool *pgxpool.Pool) ([]models.SeriesLibraryEntry, error) {
	rows, err := pool.Query(ctx, `SELECT `+seriesLibraryColumns+` `+seriesLibraryFrom+` ORDER BY sl.title ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.SeriesLibraryEntry
	for rows.Next() {
		entry, err := scanSeriesLibraryEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// SetSeriesMonitored toggles a library entry's monitored flag.
func SetSeriesMonitored(ctx context.Context, pool *pgxpool.Pool, id int, monitored bool) error {
	_, err := pool.Exec(ctx, `UPDATE series_library SET monitored = $1 WHERE id = $2`, monitored, id)
	return err
}

// SetSeriesQualityProfile changes a library entry's quality profile.
func SetSeriesQualityProfile(ctx context.Context, pool *pgxpool.Pool, id, qualityProfileID int) error {
	_, err := pool.Exec(ctx, `UPDATE series_library SET quality_profile_id = $1 WHERE id = $2`, qualityProfileID, id)
	return err
}

// RemoveSeriesFromLibrary deletes a library entry (does not touch any file
// on disk -- this phase has no file management, same as movie_library's
// own phase 1, see issue #195).
func RemoveSeriesFromLibrary(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM series_library WHERE id = $1`, id)
	return err
}

func scanSeriesLibraryEntry(row pgx.Row) (models.SeriesLibraryEntry, error) {
	var e models.SeriesLibraryEntry
	var year *int
	var posterPath *string
	if err := row.Scan(
		&e.ID, &e.TmdbID, &e.Title, &year, &posterPath, &e.Monitored,
		&e.QualityProfileID, &e.QualityProfile, &e.RootFolder, &e.AddedAt,
		&e.FolderPath, &e.SeriesType, &e.SeasonFolder, &e.Status, &e.Network,
		&e.Genres, &e.Certification, &e.OriginalLanguage, &e.OriginalCountry, &e.Rating,
		&e.MonitorNewItems, &e.Language, &e.TvdbID, &e.ImdbID, &e.Numbering,
	); err != nil {
		return models.SeriesLibraryEntry{}, err
	}
	if year != nil {
		e.Year = *year
	}
	if posterPath != nil {
		e.PosterPath = *posterPath
	}
	return e, nil
}
