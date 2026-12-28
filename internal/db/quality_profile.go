package db

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrProfileInUse is Sonarr's QualityProfileInUseException.
	ErrProfileInUse = errors.New("the profile is in use")
	// ErrDuplicateName is a profile name already taken in its library.
	ErrDuplicateName = errors.New("the name is already used")
)

// qualityProfileUse counts what has each profile.
const qualityProfileUse = `
	(SELECT count(*) FROM movie_library WHERE quality_profile_id = qp.id) +
	(SELECT count(*) FROM series_library WHERE quality_profile_id = qp.id) +
	(SELECT count(*) FROM movie_collection WHERE quality_profile_id = qp.id)`

const qualityProfileColumns = `qp.id, qp.media_type, qp.name, qp.upgrade_allowed, qp.cutoff, qp.is_default, qp.items, ` + qualityProfileUse

func scanQualityProfile(row pgx.Row) (models.QualityProfile, error) {
	var p models.QualityProfile
	var items []byte
	if err := row.Scan(&p.ID, &p.MediaType, &p.Name, &p.UpgradeAllowed, &p.Cutoff, &p.IsDefault, &items, &p.InUse); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = ErrNotFound
		}
		return models.QualityProfile{}, err
	}
	return p, json.Unmarshal(items, &p.Items)
}

// ListQualityProfiles returns a library's profiles, or both libraries' when
// mediaType is "", the default first.
func ListQualityProfiles(ctx context.Context, pool *pgxpool.Pool, mediaType string) ([]models.QualityProfile, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+qualityProfileColumns+` FROM quality_profile qp
		WHERE $1 = '' OR qp.media_type = $1
		ORDER BY qp.media_type, qp.is_default DESC, lower(qp.name)
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.QualityProfile{}
	for rows.Next() {
		p, err := scanQualityProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetQualityProfile looks up a single profile by id.
func GetQualityProfile(ctx context.Context, pool *pgxpool.Pool, id int) (models.QualityProfile, error) {
	return scanQualityProfile(pool.QueryRow(ctx, `SELECT `+qualityProfileColumns+` FROM quality_profile qp WHERE qp.id = $1`, id))
}

// GetLibraryQualityProfile is GetQualityProfile for a profile that must
// belong to the given library.
func GetLibraryQualityProfile(ctx context.Context, pool *pgxpool.Pool, id int, mediaType string) (models.QualityProfile, error) {
	p, err := GetQualityProfile(ctx, pool, id)
	if err == nil && p.MediaType != mediaType {
		return models.QualityProfile{}, ErrNotFound
	}
	return p, err
}

// QualityProfilesByID returns every profile, for judging many library items.
func QualityProfilesByID(ctx context.Context, pool *pgxpool.Pool) (map[int]models.QualityProfile, error) {
	list, err := ListQualityProfiles(ctx, pool, "")
	if err != nil {
		return nil, err
	}
	out := make(map[int]models.QualityProfile, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out, nil
}

// DefaultQualityProfileID returns a library's default profile, else its
// first one.
func DefaultQualityProfileID(ctx context.Context, pool *pgxpool.Pool, mediaType string) (int, error) {
	var id int
	err := pool.QueryRow(ctx, `
		SELECT id FROM quality_profile WHERE media_type = $1 ORDER BY is_default DESC, id ASC LIMIT 1
	`, mediaType).Scan(&id)
	return id, err
}

func duplicateName(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateName
	}
	return err
}

// SaveQualityProfile adds the profile when its ID is 0, else updates it, and
// returns the ID. A profile never changes library.
func SaveQualityProfile(ctx context.Context, pool *pgxpool.Pool, p models.QualityProfile) (int, error) {
	items, err := json.Marshal(p.Items)
	if err != nil {
		return 0, err
	}
	if p.ID == 0 {
		err = pool.QueryRow(ctx, `
			INSERT INTO quality_profile (media_type, name, upgrade_allowed, cutoff, items)
			VALUES ($1, $2, $3, $4, $5) RETURNING id
		`, p.MediaType, p.Name, p.UpgradeAllowed, p.Cutoff, items).Scan(&p.ID)
		return p.ID, duplicateName(err)
	}
	tag, err := pool.Exec(ctx, `
		UPDATE quality_profile SET name = $3, upgrade_allowed = $4, cutoff = $5, items = $6
		WHERE id = $1 AND media_type = $2
	`, p.ID, p.MediaType, p.Name, p.UpgradeAllowed, p.Cutoff, items)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return p.ID, duplicateName(err)
}

// DeleteQualityProfile removes a profile nothing has, keeping at least one in
// each library. When it was the default, the library's oldest one takes over.
func DeleteQualityProfile(ctx context.Context, pool *pgxpool.Pool, id int) error {
	p, err := GetQualityProfile(ctx, pool, id)
	if err != nil {
		return err
	}
	var others int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM quality_profile WHERE media_type = $1 AND id <> $2`, p.MediaType, id).Scan(&others); err != nil {
		return err
	}
	if p.InUse > 0 || others == 0 {
		return ErrProfileInUse
	}
	if _, err := pool.Exec(ctx, `DELETE FROM quality_profile WHERE id = $1`, id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrProfileInUse
		}
		return err
	}
	if p.IsDefault {
		_, err = pool.Exec(ctx, `
			UPDATE quality_profile SET is_default = true
			WHERE id = (SELECT min(id) FROM quality_profile WHERE media_type = $1)
		`, p.MediaType)
	}
	return err
}
