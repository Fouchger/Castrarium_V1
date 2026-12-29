package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const pipelineMigration = "0049_download_pipeline.sql"

func mustFail(ctx context.Context, t *testing.T, pool *pgxpool.Pool, why, query string) {
	t.Helper()
	if _, err := pool.Exec(ctx, query); err == nil {
		t.Errorf("accepted %s", why)
	}
}

// A database of the previous version, with rows in every table the migration
// changes, keeps them all.
func TestDownloadPipelineMigrationKeepsRows(t *testing.T) {
	ctx, pool := emptyDB(t)
	all, err := embeddedMigrations()
	must(t, err)
	var before []migration
	for _, m := range all {
		if m.name < pipelineMigration {
			before = append(before, m)
		}
	}
	must(t, migrate(ctx, pool, before))

	for _, q := range []string{
		`INSERT INTO movie_library (tmdb_id, title, quality_profile_id)
			VALUES (1, 'Film', (SELECT min(id) FROM quality_profile))`,
		`INSERT INTO download_history (movie_id, event_type, source_title) VALUES (1, 'grabbed', 'Film.2020')`,
		`INSERT INTO release_blocklist (movie_id, source_title) VALUES (1, 'Film.2020.CAM')`,
	} {
		_, err := pool.Exec(ctx, q)
		must(t, err)
	}

	must(t, migrate(ctx, pool, all))

	var history, blocked int
	must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM download_history WHERE movie_id = 1),
		(SELECT count(*) FROM release_blocklist WHERE movie_id = 1)`).Scan(&history, &blocked))
	if history != 1 || blocked != 1 {
		t.Fatalf("history = %d, blocklist = %d, want 1 and 1", history, blocked)
	}
}

func TestDownloadTablesRefuseBadRows(t *testing.T) {
	ctx, pool, _, profileID := testDB(t)
	var movieID int
	must(t, pool.QueryRow(ctx, `INSERT INTO movie_library (tmdb_id, title, quality_profile_id)
		VALUES (1, 'Film', $1) RETURNING id`, profileID).Scan(&movieID))
	_, err := pool.Exec(ctx, `TRUNCATE download, pending_release, release_blocklist CASCADE`)
	must(t, err)

	insert := func(hash, mediaType, state string) error {
		_, err := pool.Exec(ctx, `INSERT INTO download (info_hash, media_type, state, title, release, source)
			VALUES ($1, $2, $3, 't', '{}', 'search')`, hash, mediaType, state)
		return err
	}
	must(t, insert("aa", "movie", "downloading"))
	if insert("aa", "movie", "grabbing") == nil {
		t.Error("accepted a second active record for one hash")
	}
	must(t, insert("aa", "movie", "failed"))
	if insert("bb", "movie", "seeding") == nil {
		t.Error("accepted an unknown state")
	}

	mustFail(ctx, t, pool, "a movie on a series download", `UPDATE download SET media_type = 'series', movie_id =
		(SELECT id FROM movie_library LIMIT 1) WHERE info_hash = 'aa'`)
	mustFail(ctx, t, pool, "a blocklisted release with no title",
		`INSERT INTO release_blocklist (source_title) VALUES ('x')`)
	mustFail(ctx, t, pool, "a pending release with no title", `INSERT INTO pending_release
		(media_type, title, release, source, reason) VALUES ('movie', 'x', '{}', 'rss', 'delay')`)
	mustFail(ctx, t, pool, "both an interval and a cron expression", `INSERT INTO schedule
		(name, interval_minutes, cron) VALUES ('x', 5, '0 0 * * * *')`)

	// Removing the movie keeps the record.
	_, err = pool.Exec(ctx, `UPDATE download SET movie_id = $1 WHERE info_hash = 'aa'`, movieID)
	must(t, err)
	_, err = pool.Exec(ctx, `DELETE FROM movie_library WHERE id = $1`, movieID)
	must(t, err)
	var kept int
	must(t, pool.QueryRow(ctx, `SELECT count(*) FROM download WHERE movie_id IS NULL`).Scan(&kept))
	if kept != 2 {
		t.Errorf("kept %d records, want 2", kept)
	}
}
