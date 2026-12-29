package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// backupBeforeUpdate keeps a copy of an existing database before migrations
// change it. Migrations cannot be undone, so if the copy fails nothing is
// migrated. BACKUP_BEFORE_UPDATE=false skips it, for development without
// pg_dump.
func backupBeforeUpdate(ctx context.Context, pool *pgxpool.Pool, backups *backup.Service) error {
	applied, pending, err := db.SchemaState(ctx, pool)
	if err != nil || applied == 0 || pending == 0 || os.Getenv("BACKUP_BEFORE_UPDATE") == "false" {
		return err
	}
	made, err := backups.Create(ctx, backup.Update)
	if err != nil {
		return fmt.Errorf("back up before %d pending migrations: %w", pending, err)
	}
	applog.Infof("Backup", "saved %s before applying %d migrations", made.ID, pending)
	return nil
}

// restore is "castrarium restore <file>": for an install the app cannot start
// on, or a new one. The app must be stopped.
func restore(ctx context.Context, pool *pgxpool.Pool, backups *backup.Service, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: castrarium restore <backup.zip>")
	}
	return backups.Restore(ctx, args[0])
}
