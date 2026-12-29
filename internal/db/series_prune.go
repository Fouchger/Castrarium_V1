package db

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pendingGrab is true of an episode e whose grab has been neither imported nor marked failed.
const pendingGrab = `EXISTS (SELECT 1 FROM download_history g
	WHERE g.episode_id = e.id AND g.event_type = 'grabbed' AND g.torrent_hash IS NOT NULL
	AND NOT EXISTS (SELECT 1 FROM download_history d
		WHERE d.torrent_hash = g.torrent_hash AND d.event_type IN ('imported', 'failed') AND d.id > g.id))`

// CountPendingEpisodeGrabs counts a series' episodes with a download still to be imported.
func CountPendingEpisodeGrabs(ctx context.Context, pool *pgxpool.Pool, seriesID int) (int, error) {
	var n int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM episode e JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1 AND `+pendingGrab, seriesID).Scan(&n)
	return n, err
}

// PruneEpisodes removes the episodes a metadata source no longer lists (#721), as Sonarr's RefreshEpisodeService does,
// except that an episode with a file or a download on the way is kept. seasons are the season numbers the source has;
// listed holds the episode numbers of those which were read. A season which could not be read is left alone. The history
// of a removed episode stays, without the episode.
func PruneEpisodes(ctx context.Context, pool *pgxpool.Pool, seriesID int, seasons []int, listed map[int][]int) error {
	if len(seasons) == 0 {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // does nothing once committed
	rows, err := tx.Query(ctx, `SELECT e.id, s.season_number, e.episode_number FROM episode e
		JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1 AND NOT e.has_file AND NOT `+pendingGrab, seriesID)
	if err != nil {
		return err
	}
	var gone []int
	var id, season, number int
	if _, err := pgx.ForEachRow(rows, []any{&id, &season, &number}, func() error {
		numbers, read := listed[season]
		if !slices.Contains(seasons, season) || read && !slices.Contains(numbers, number) {
			gone = append(gone, id)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := removeEpisodes(ctx, tx, gone); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM season s WHERE s.series_id = $1 AND NOT (s.season_number = ANY($2))
		AND NOT EXISTS (SELECT 1 FROM episode WHERE season_id = s.id)`, seriesID, int32s(slices.Clone(seasons))); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GiveUpEpisodeGrabs marks a series' downloads which are still to be imported as failed, so that they never are. The
// downloads themselves are left in the client.
func GiveUpEpisodeGrabs(ctx context.Context, pool *pgxpool.Pool, seriesID int) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO download_history (episode_id, event_type, source_title, quality, torrent_hash, indexer_name)
		SELECT g.episode_id, 'failed', g.source_title, g.quality, g.torrent_hash, g.indexer_name
		FROM download_history g JOIN episode e ON e.id = g.episode_id JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1 AND g.event_type = 'grabbed' AND g.torrent_hash IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM download_history d
			WHERE d.torrent_hash = g.torrent_hash AND d.event_type IN ('imported', 'failed') AND d.id > g.id)`, seriesID)
	return err
}

// removeEpisodes deletes episode rows. Their history stays, without the episode.
func removeEpisodes(ctx context.Context, tx pgx.Tx, ids []int) error {
	for _, statement := range []string{
		`UPDATE download_history SET episode_id = NULL WHERE episode_id = ANY($1)`,
		`DELETE FROM episode WHERE id = ANY($1)`,
	} {
		if _, err := tx.Exec(ctx, statement, ids); err != nil {
			return err
		}
	}
	return nil
}
