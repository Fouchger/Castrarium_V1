package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListDelayProfiles returns a library's delay profiles in order, the default
// last.
func ListDelayProfiles(ctx context.Context, pool *pgxpool.Pool, mediaType string) ([]models.DelayProfile, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, media_type, is_default, sort_order, enable_usenet, enable_torrent, preferred_protocol,
		       usenet_delay, torrent_delay, bypass_if_highest_quality, tags
		FROM delay_profile WHERE media_type = $1 ORDER BY is_default, sort_order, id
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.DelayProfile{}
	for rows.Next() {
		var p models.DelayProfile
		if err := rows.Scan(&p.ID, &p.MediaType, &p.IsDefault, &p.Order, &p.EnableUsenet, &p.EnableTorrent,
			&p.PreferredProtocol, &p.UsenetDelay, &p.TorrentDelay, &p.BypassIfHighestQuality, &p.Tags); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveDelayProfile adds the profile when its ID is 0, last in order, else
// updates it. The default keeps no tags.
func SaveDelayProfile(ctx context.Context, pool *pgxpool.Pool, p models.DelayProfile) (int, error) {
	if p.Tags == nil {
		p.Tags = []int{}
	}
	if p.ID == 0 {
		err := pool.QueryRow(ctx, `
			INSERT INTO delay_profile (media_type, sort_order, enable_usenet, enable_torrent, preferred_protocol,
				usenet_delay, torrent_delay, bypass_if_highest_quality, tags)
			SELECT $1, COALESCE(max(sort_order), 0) + 1, $2, $3, $4, $5, $6, $7, $8
			FROM delay_profile WHERE media_type = $1 AND NOT is_default
			RETURNING id
		`, p.MediaType, p.EnableUsenet, p.EnableTorrent, p.PreferredProtocol,
			p.UsenetDelay, p.TorrentDelay, p.BypassIfHighestQuality, p.Tags).Scan(&p.ID)
		return p.ID, err
	}
	tag, err := pool.Exec(ctx, `
		UPDATE delay_profile SET enable_usenet = $3, enable_torrent = $4, preferred_protocol = $5,
			usenet_delay = $6, torrent_delay = $7, bypass_if_highest_quality = $8,
			tags = CASE WHEN is_default THEN '{}' ELSE $9::int[] END
		WHERE id = $1 AND media_type = $2
	`, p.ID, p.MediaType, p.EnableUsenet, p.EnableTorrent, p.PreferredProtocol,
		p.UsenetDelay, p.TorrentDelay, p.BypassIfHighestQuality, p.Tags)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return p.ID, err
}

// OrderDelayProfiles numbers a library's profiles in the order given.
func OrderDelayProfiles(ctx context.Context, pool *pgxpool.Pool, mediaType string, ids []int) error {
	_, err := pool.Exec(ctx, `
		UPDATE delay_profile d SET sort_order = o.position
		FROM unnest($2::int[]) WITH ORDINALITY AS o(id, position)
		WHERE d.id = o.id AND d.media_type = $1 AND NOT d.is_default
	`, mediaType, ids)
	return err
}

// DeleteDelayProfile removes a profile other than the default.
func DeleteDelayProfile(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM delay_profile WHERE id = $1 AND NOT is_default`, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// ListReleaseProfiles returns a library's release profiles.
func ListReleaseProfiles(ctx context.Context, pool *pgxpool.Pool, mediaType string) ([]models.ReleaseProfile, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, media_type, name, enabled, required, ignored, air_date_restriction, air_date_grace_period,
		       allow_season_pack_without_all_aired, indexer_ids, tags, excluded_tags
		FROM release_profile WHERE media_type = $1 ORDER BY id
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.ReleaseProfile{}
	for rows.Next() {
		var p models.ReleaseProfile
		if err := rows.Scan(&p.ID, &p.MediaType, &p.Name, &p.Enabled, &p.Required, &p.Ignored, &p.AirDateRestriction,
			&p.AirDateGracePeriod, &p.AllowSeasonPackWithoutAllEpisodesAired, &p.IndexerIDs, &p.Tags, &p.ExcludedTags); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveReleaseProfile adds the profile when its ID is 0, else updates it.
func SaveReleaseProfile(ctx context.Context, pool *pgxpool.Pool, p models.ReleaseProfile) (int, error) {
	for _, s := range []*[]string{&p.Required, &p.Ignored} {
		if *s == nil {
			*s = []string{}
		}
	}
	for _, s := range []*[]int{&p.IndexerIDs, &p.Tags, &p.ExcludedTags} {
		if *s == nil {
			*s = []int{}
		}
	}
	args := []any{p.MediaType, p.Name, p.Enabled, p.Required, p.Ignored, p.AirDateRestriction, p.AirDateGracePeriod,
		p.AllowSeasonPackWithoutAllEpisodesAired, p.IndexerIDs, p.Tags, p.ExcludedTags}
	if p.ID == 0 {
		err := pool.QueryRow(ctx, `
			INSERT INTO release_profile (media_type, name, enabled, required, ignored, air_date_restriction,
				air_date_grace_period, allow_season_pack_without_all_aired, indexer_ids, tags, excluded_tags)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id
		`, args...).Scan(&p.ID)
		return p.ID, err
	}
	tag, err := pool.Exec(ctx, `
		UPDATE release_profile SET name = $2, enabled = $3, required = $4, ignored = $5, air_date_restriction = $6,
			air_date_grace_period = $7, allow_season_pack_without_all_aired = $8, indexer_ids = $9, tags = $10,
			excluded_tags = $11
		WHERE media_type = $1 AND id = $12
	`, append(args, p.ID)...)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return p.ID, err
}

// DeleteReleaseProfile removes a release profile.
func DeleteReleaseProfile(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM release_profile WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// MovieTagIDs returns the tags a library movie has.
func MovieTagIDs(ctx context.Context, pool *pgxpool.Pool, movieID int) ([]int, error) {
	return tagIDs(ctx, pool, `SELECT tag_id FROM movie_tag WHERE movie_id = $1`, movieID)
}

// SeriesTagIDs returns the tags a library series has.
func SeriesTagIDs(ctx context.Context, pool *pgxpool.Pool, seriesID int) ([]int, error) {
	return tagIDs(ctx, pool, `SELECT tag_id FROM series_tag WHERE series_id = $1`, seriesID)
}

func tagIDs(ctx context.Context, pool *pgxpool.Pool, query string, id int) ([]int, error) {
	rows, err := pool.Query(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var tag int
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}
