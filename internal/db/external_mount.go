package db

import (
	"context"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrExternalMountExists is returned by AddExternalMount for a name
// already registered.
var ErrExternalMountExists = errors.New("external mount already exists")

// ErrExternalMountNotFound is returned by UpdateExternalMount for an id
// that isn't registered.
var ErrExternalMountNotFound = errors.New("external mount not found")

// AddExternalMount registers a new host-folder mapping. Returns
// ErrExternalMountExists if name is already taken.
func AddExternalMount(ctx context.Context, pool *pgxpool.Pool, m models.ExternalMount) (models.ExternalMount, error) {
	var out models.ExternalMount
	err := pool.QueryRow(ctx,
		`INSERT INTO external_mount (name, host_path, mount_app, mount_qbittorrent)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, name, host_path, mount_app, mount_qbittorrent`,
		m.Name, m.HostPath, m.MountApp, m.MountQbittorrent,
	).Scan(&out.ID, &out.Name, &out.HostPath, &out.MountApp, &out.MountQbittorrent)
	if isUniqueViolation(err) {
		return models.ExternalMount{}, ErrExternalMountExists
	}
	return out, err
}

// ListExternalMounts returns every registered host-folder mapping.
func ListExternalMounts(ctx context.Context, pool *pgxpool.Pool) ([]models.ExternalMount, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, name, host_path, mount_app, mount_qbittorrent FROM external_mount ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ExternalMount
	for rows.Next() {
		var m models.ExternalMount
		if err := rows.Scan(&m.ID, &m.Name, &m.HostPath, &m.MountApp, &m.MountQbittorrent); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetExternalMount returns a single mapping by id, for RemoveExternalMount
// callers that need to know which container(s) it was applied to before
// it's deleted (so they know what to recreate).
func GetExternalMount(ctx context.Context, pool *pgxpool.Pool, id int) (models.ExternalMount, error) {
	var m models.ExternalMount
	err := pool.QueryRow(ctx,
		`SELECT id, name, host_path, mount_app, mount_qbittorrent FROM external_mount WHERE id = $1`, id,
	).Scan(&m.ID, &m.Name, &m.HostPath, &m.MountApp, &m.MountQbittorrent)
	return m, err
}

// UpdateExternalMount changes which container(s) an already-registered
// mapping targets. Name and HostPath are immutable after creation — the
// name is baked into the container path (/data/<name>) that the Root
// Folder tagging it, and any file already imported under it, would
// otherwise silently stop matching.
func UpdateExternalMount(ctx context.Context, pool *pgxpool.Pool, id int, mountApp, mountQbittorrent bool) (models.ExternalMount, error) {
	var m models.ExternalMount
	err := pool.QueryRow(ctx,
		`UPDATE external_mount SET mount_app = $1, mount_qbittorrent = $2 WHERE id = $3
		 RETURNING id, name, host_path, mount_app, mount_qbittorrent`,
		mountApp, mountQbittorrent, id,
	).Scan(&m.ID, &m.Name, &m.HostPath, &m.MountApp, &m.MountQbittorrent)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ExternalMount{}, ErrExternalMountNotFound
	}
	return m, err
}

// RemoveExternalMount deletes a registered mapping (does not touch
// anything on disk).
func RemoveExternalMount(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM external_mount WHERE id = $1`, id)
	return err
}
