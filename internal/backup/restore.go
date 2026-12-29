package backup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dotenv"
	"github.com/jackc/pgx/v5/pgxpool"
)

// hostDirKey is where the install lives on this host. A backup from another
// machine must not change it.
const hostDirKey = "CASTRARIUM_HOST_DIR"

// Restore replaces the database, and .env, with the contents of the zip at
// path. The backup is loaded into a new database which takes the current one's
// name only once that has fully succeeded, so a bad file changes nothing. The
// process must restart afterwards.
func (s *Service) Restore(ctx context.Context, path string) error {
	// A restore runs to the end: a dropped connection or a closed browser tab must
	// not stop it between moving the old database aside and the new one in.
	ctx = context.WithoutCancel(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()

	work, err := os.MkdirTemp("", "castrarium-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	found, err := extract(path, work)
	if err != nil {
		return fmt.Errorf("read backup: %w", err)
	}
	if !found[dumpEntry] {
		return fmt.Errorf("read backup: no %s in it", dumpEntry)
	}

	current := s.pool.Config().ConnConfig.Database
	staging := current + "_restore"
	// A database cannot be renamed from a connection to itself.
	maintenance := "postgres"
	if current == maintenance {
		return errors.New("cannot restore over the postgres database; give Castrarium its own")
	}
	admin, err := s.connectTo(ctx, maintenance)
	if err != nil {
		return err
	}
	defer admin.Close()

	drop := "DROP DATABASE IF EXISTS " + quote(staging) + " WITH (FORCE)"
	for _, q := range []string{drop, "CREATE DATABASE " + quote(staging)} {
		if _, err := admin.Exec(ctx, q); err != nil {
			return fmt.Errorf("prepare restore database: %w", err)
		}
	}
	// A no-op once the staging database has been renamed into place.
	defer admin.Exec(context.Background(), drop)

	if err := s.pgTool(ctx, "pg_restore", "--exit-on-error", "--no-owner", "--dbname="+staging,
		filepath.Join(work, dumpEntry)); err != nil {
		return err
	}
	if err := s.checkRestored(ctx, staging); err != nil {
		return err
	}

	// Keep what is about to be replaced, unless there is nothing there yet.
	if applied, _, err := db.SchemaState(ctx, s.pool); err != nil || applied > 0 {
		if _, err := s.create(ctx, Update); err != nil {
			return fmt.Errorf("back up the current database: %w", err)
		}
	}
	if err := swap(ctx, admin, current, staging); err != nil {
		return err
	}
	if found[envEntry] {
		if err := s.restoreEnv(filepath.Join(work, envEntry)); err != nil {
			return fmt.Errorf("the database was restored but .env was not: %w", err)
		}
	}
	return nil
}

// checkRestored refuses a dump that is not a Castrarium database this version
// can run.
func (s *Service) checkRestored(ctx context.Context, database string) error {
	restored, err := s.connectTo(ctx, database)
	if err != nil {
		return err
	}
	defer restored.Close()
	applied, _, err := db.SchemaState(ctx, restored)
	if err != nil {
		return err
	}
	if applied == 0 {
		return errors.New("that backup does not hold a Castrarium database")
	}
	return nil
}

// swap renames staging to current, keeping current intact until it has.
func swap(ctx context.Context, admin *pgxpool.Pool, current, staging string) (err error) {
	old := current + "_replaced"
	exec := func(q string, args ...any) error {
		_, err := admin.Exec(ctx, q, args...)
		return err
	}
	if err := exec("DROP DATABASE IF EXISTS " + quote(old) + " WITH (FORCE)"); err != nil {
		return err
	}
	if err := exec("ALTER DATABASE " + quote(current) + " ALLOW_CONNECTIONS false"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, exec("ALTER DATABASE "+quote(current)+" ALLOW_CONNECTIONS true"))
		}
	}()

	// Terminated connections take a moment to go.
	for attempt := 0; ; attempt++ {
		if err = exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity
			WHERE datname = $1 AND pid <> pg_backend_pid()`, current); err != nil {
			return err
		}
		if err = exec("ALTER DATABASE " + quote(current) + " RENAME TO " + quote(old)); err == nil {
			break
		}
		if attempt == 50 {
			return fmt.Errorf("move the current database aside: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err = exec("ALTER DATABASE " + quote(staging) + " RENAME TO " + quote(current)); err != nil {
		return errors.Join(fmt.Errorf("move the restored database into place: %w", err),
			exec("ALTER DATABASE "+quote(old)+" RENAME TO "+quote(current)))
	}
	// The data is also in the backup taken above.
	return exec("DROP DATABASE " + quote(old) + " WITH (FORCE)")
}

// extract copies the two entries a backup may hold into dir. Other entries are
// ignored, so a crafted zip cannot write elsewhere.
func extract(path, dir string) (map[string]bool, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	found := map[string]bool{}
	for _, f := range r.File {
		if f.Name != dumpEntry && f.Name != envEntry {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile(filepath.Join(dir, f.Name), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err == nil {
			_, err = io.Copy(out, in)
			err = errors.Join(err, out.Close())
		}
		in.Close()
		if err != nil {
			return nil, err
		}
		found[f.Name] = true
	}
	return found, nil
}

func (s *Service) restoreEnv(source string) error {
	present, err := dotenv.Read(s.EnvFile)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.EnvFile, content, 0o600); err != nil {
		return err
	}
	if dir, ok := present[hostDirKey]; ok {
		return dotenv.Write(s.EnvFile, map[string]string{hostDirKey: dir})
	}
	return nil
}
