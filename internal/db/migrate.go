package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// migrationLock is the Postgres advisory lock held while migrating, so two
// processes starting together cannot apply the same file.
const migrationLock = 0x43617374 // "Cast"

type migration struct {
	name, sql, checksum string
}

func newMigration(name, content string) migration {
	// A Windows checkout has CRLF; its image must agree with a Linux one.
	content = strings.ReplaceAll(content, "\r\n", "\n")
	sum := sha256.Sum256([]byte(content))
	return migration{name: name, sql: content, checksum: hex.EncodeToString(sum[:])}
}

// embeddedMigrations returns the migrations built into this binary, in the
// order they apply.
func embeddedMigrations() ([]migration, error) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	migrations := make([]migration, 0, len(names))
	for _, name := range names {
		content, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		migrations = append(migrations, newMigration(name, string(content)))
	}
	return migrations, nil
}

// Migrate applies every embedded .sql migration in filename order, tracking
// applied ones and their checksums in schema_migrations. It changes nothing if
// the database was written by a newer version, or an applied file was edited.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrations, err := embeddedMigrations()
	if err != nil {
		return err
	}
	return migrate(ctx, pool, migrations)
}

func migrate(ctx context.Context, pool *pgxpool.Pool, migrations []migration) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLock); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}
	// The connection goes back to the pool, so the lock must be dropped by hand.
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLock)

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum TEXT`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	rows, err := conn.Query(ctx, `SELECT filename, COALESCE(checksum, '') FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("list applied migrations: %w", err)
	}
	applied := map[string]string{}
	var name, checksum string
	if _, err := pgx.ForEachRow(rows, []any{&name, &checksum}, func() error {
		applied[name] = checksum
		return nil
	}); err != nil {
		return fmt.Errorf("list applied migrations: %w", err)
	}

	if err := checkKnown(applied, migrations); err != nil {
		return err
	}
	for _, m := range migrations {
		if sum := applied[m.name]; sum != "" && sum != m.checksum {
			return fmt.Errorf("migration %s was changed after this database applied it; "+
				"add a new migration instead of editing one", m.name)
		}
	}

	for _, m := range migrations {
		if sum, done := applied[m.name]; done {
			// Applied before checksums were recorded.
			if sum == "" {
				if _, err := conn.Exec(ctx, `UPDATE schema_migrations SET checksum = $2 WHERE filename = $1`,
					m.name, m.checksum); err != nil {
					return fmt.Errorf("record checksum of %s: %w", m.name, err)
				}
			}
			continue
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin tx for %s: %w", m.name, err)
		}
		if _, err := tx.Exec(ctx, m.sql); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("apply migration %s: %w", m.name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)`, m.name, m.checksum,
		); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", m.name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", m.name, err)
		}
	}

	return nil
}

// checkKnown refuses a database holding migrations this binary does not have.
func checkKnown(applied map[string]string, migrations []migration) error {
	var unknown []string
	for name := range applied {
		if !slices.ContainsFunc(migrations, func(m migration) bool { return m.name == name }) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return fmt.Errorf("the database has migrations this version does not know (%s): a newer version of "+
		"Castrarium wrote it. Run that version or later, or restore a backup taken before the upgrade",
		strings.Join(unknown, ", "))
}

// WaitForSchema blocks until another process has applied every migration this
// binary expects. It is for services that use the schema but do not own it.
func WaitForSchema(ctx context.Context, pool *pgxpool.Pool) error {
	migrations, err := embeddedMigrations()
	if err != nil {
		return err
	}
	return waitForSchema(ctx, pool, migrations, time.Second)
}

func waitForSchema(ctx context.Context, pool *pgxpool.Pool, migrations []migration, interval time.Duration) error {
	for {
		applied, err := appliedNames(ctx, pool)
		if err != nil {
			return err
		}
		if err := checkKnown(applied, migrations); err != nil {
			return err
		}
		if len(applied) == len(migrations) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

// appliedNames is empty while schema_migrations does not exist yet.
func appliedNames(ctx context.Context, pool *pgxpool.Pool) (map[string]string, error) {
	applied := map[string]string{}
	rows, err := pool.Query(ctx, `SELECT filename FROM schema_migrations`)
	if err == nil {
		var name string
		_, err = pgx.ForEachRow(rows, []any{&name}, func() error {
			applied[name] = ""
			return nil
		})
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P01" { // undefined_table
		return applied, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list applied migrations: %w", err)
	}
	return applied, nil
}

// SchemaState reports how many migrations the database has applied and how many
// this binary would add. It refuses a database written by a newer version.
func SchemaState(ctx context.Context, pool *pgxpool.Pool) (applied, pending int, err error) {
	migrations, err := embeddedMigrations()
	if err != nil {
		return 0, 0, err
	}
	names, err := appliedNames(ctx, pool)
	if err != nil {
		return 0, 0, err
	}
	if err := checkKnown(names, migrations); err != nil {
		return 0, 0, err
	}
	return len(names), len(migrations) - len(names), nil
}
