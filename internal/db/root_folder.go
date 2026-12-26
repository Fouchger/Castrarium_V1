package db

import (
	"context"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrRootFolderExists is returned by AddRootFolder for a path already
// registered.
var ErrRootFolderExists = errors.New("root folder already exists")

// AddRootFolder registers path as a root folder tagged with mediaType
// ("movie", "tv" or "other"). Returns ErrRootFolderExists if it's already
// registered.
func AddRootFolder(ctx context.Context, pool *pgxpool.Pool, path, mediaType string) (models.RootFolder, error) {
	var f models.RootFolder
	err := pool.QueryRow(ctx,
		`INSERT INTO root_folder (path, media_type) VALUES ($1, $2) RETURNING id, path, media_type`,
		path, mediaType,
	).Scan(&f.ID, &f.Path, &f.MediaType)
	if isUniqueViolation(err) {
		return models.RootFolder{}, ErrRootFolderExists
	}
	return f, err
}

// GetRootFolderByPath returns the root folder registered at path, or
// ErrRootFolderNotFound if none is.
func GetRootFolderByPath(ctx context.Context, pool *pgxpool.Pool, path string) (models.RootFolder, error) {
	var f models.RootFolder
	err := pool.QueryRow(ctx,
		`SELECT id, path, media_type FROM root_folder WHERE path = $1`, path,
	).Scan(&f.ID, &f.Path, &f.MediaType)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.RootFolder{}, ErrRootFolderNotFound
	}
	return f, err
}

// ListRootFolders returns every registered root folder.
func ListRootFolders(ctx context.Context, pool *pgxpool.Pool) ([]models.RootFolder, error) {
	rows, err := pool.Query(ctx, `SELECT id, path, media_type FROM root_folder ORDER BY path ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.RootFolder
	for rows.Next() {
		var f models.RootFolder
		if err := rows.Scan(&f.ID, &f.Path, &f.MediaType); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// RemoveRootFolder deletes a registered root folder (does not touch
// anything on disk).
func RemoveRootFolder(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM root_folder WHERE id = $1`, id)
	return err
}

// RemoveRootFolderByPath deletes a registered root folder by path, if one
// exists — used to clean up after an External Mount that an admin-visible
// (#337) path was tagged through stops being mounted into the app
// container. A no-op, not an error, if no such root folder was registered.
func RemoveRootFolderByPath(ctx context.Context, pool *pgxpool.Pool, path string) error {
	_, err := pool.Exec(ctx, `DELETE FROM root_folder WHERE path = $1`, path)
	return err
}

// ErrRootFolderNotFound is returned by SetRootFolderMediaType for an id
// that isn't registered.
var ErrRootFolderNotFound = errors.New("root folder not found")

// SetRootFolderMediaType re-tags an already-registered root folder — the
// way to label a folder mapped before this field existed, without having
// to remove and re-add it.
func SetRootFolderMediaType(ctx context.Context, pool *pgxpool.Pool, id int, mediaType string) error {
	tag, err := pool.Exec(ctx, `UPDATE root_folder SET media_type = $1 WHERE id = $2`, mediaType, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrRootFolderNotFound
	}
	return nil
}

// isUniqueViolation reports whether err is a Postgres unique-constraint
// violation (SQLSTATE 23505), the standard way to detect one with pgx.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
