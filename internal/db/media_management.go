package db

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

// LoadMediaManagement reads the media management and naming settings and puts
// them in use.
func LoadMediaManagement(ctx context.Context, pool *pgxpool.Pool) error {
	var settings, names []byte
	if err := pool.QueryRow(ctx, `SELECT settings, naming FROM media_management`).Scan(&settings, &names); err != nil {
		return err
	}
	s, n := mediamanage.Default(), naming.Default()
	if err := json.Unmarshal(settings, &s); err != nil {
		return err
	}
	if err := json.Unmarshal(names, &n); err != nil {
		return err
	}
	mediamanage.Set(s)
	naming.Set(n)
	return nil
}

// SaveMediaManagement stores the media management settings and puts them in
// use.
func SaveMediaManagement(ctx context.Context, pool *pgxpool.Pool, s mediamanage.Settings) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `UPDATE media_management SET settings = $1`, raw); err != nil {
		return err
	}
	mediamanage.Set(s)
	return nil
}

// SaveNaming stores the naming and puts it in use.
func SaveNaming(ctx context.Context, pool *pgxpool.Pool, n naming.Config) error {
	raw, err := json.Marshal(n)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `UPDATE media_management SET naming = $1`, raw); err != nil {
		return err
	}
	naming.Set(n)
	return nil
}

// MovieNaming is what a file or folder name may say about a movie. What cannot
// be read is left out, so a name can always be made.
func MovieNaming(ctx context.Context, pool *pgxpool.Pool, m models.MovieLibraryEntry) naming.Movie {
	out := naming.Movie{Title: m.Title, Year: m.Year, TmdbID: m.TmdbID, Version: m.Version}
	if pool != nil && m.ID != 0 {
		_ = pool.QueryRow(ctx, `
			SELECT m.original_title, m.certification, m.imdb_id, COALESCE(c.title, '')
			FROM movie_library m LEFT JOIN movie_collection c ON c.tmdb_id = m.collection_tmdb_id
			WHERE m.id = $1`, m.ID).Scan(&out.OriginalTitle, &out.Certification, &out.ImdbID, &out.Collection)
	}
	return out
}

// MovieReleaseDates returns when a movie was in cinemas and when it came out
// to own, "" if unknown.
func MovieReleaseDates(ctx context.Context, pool *pgxpool.Pool, movieID int) (cinemas, release string, err error) {
	err = pool.QueryRow(ctx, `
		SELECT in_cinemas, COALESCE(NULLIF(physical_release, ''), digital_release)
		FROM movie_library WHERE id = $1`, movieID).Scan(&cinemas, &release)
	return
}
