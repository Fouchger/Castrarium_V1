// Package backup makes and restores copies of everything Castrarium cannot
// recreate: the database and .env. It follows Radarr's BackupService: manual,
// scheduled and pre-update backups, with old automatic ones removed.
//
// Behaviour from Radarr src/NzbDrone.Core/Backup/BackupService.cs.
package backup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/version"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kind is why a backup was made. It is also its folder name.
type Kind string

const (
	Manual    Kind = "manual"
	Scheduled Kind = "scheduled"
	Update    Kind = "update" // taken before a migration or a restore
)

var kinds = []Kind{Manual, Scheduled, Update}

const (
	// Radarr's defaults: a backup every 7 days, kept for 28.
	Interval  = 7 * 24 * time.Hour
	Retention = 28 * 24 * time.Hour

	dumpEntry = "castrarium.dump"
	envEntry  = ".env"
)

// ErrNotFound means no backup has that ID.
var ErrNotFound = errors.New("backup not found")

// Backup is one backup file. ID is "<kind>/<file name>".
type Backup struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Type Kind      `json:"type"`
	Size int64     `json:"size"`
	Time time.Time `json:"time"`
}

// Service makes backups of the database behind pool.
type Service struct {
	pool    *pgxpool.Pool
	Dir     string
	EnvFile string

	mu sync.Mutex // one backup or restore at a time
}

// New returns a service writing under the install folder, which the compose
// files mount at COMPOSE_PROJECT_DIR, or under BACKUP_DIR when set.
func New(pool *pgxpool.Pool) *Service {
	project := os.Getenv("COMPOSE_PROJECT_DIR")
	if project == "" {
		project = "."
		if info, err := os.Stat("/workspace"); err == nil && info.IsDir() {
			project = "/workspace"
		}
	}
	dir := os.Getenv("BACKUP_DIR")
	if dir == "" {
		dir = filepath.Join(project, "appdata", "backups", "castrarium")
	}
	return &Service{pool: pool, Dir: dir, EnvFile: filepath.Join(project, ".env")}
}

// Create writes a new backup and, for automatic kinds, removes expired ones.
func (s *Service) Create(ctx context.Context, kind Kind) (Backup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	made, err := s.create(ctx, kind)
	if err != nil || kind == Manual {
		return made, err
	}
	if err := s.prune(kind); err != nil {
		return Backup{}, fmt.Errorf("remove old backups: %w", err)
	}
	return made, nil
}

// create makes a backup and removes nothing: a restore uses it, and the file it
// is restoring from may be old enough to be pruned.
func (s *Service) create(ctx context.Context, kind Kind) (Backup, error) {
	dir := filepath.Join(s.Dir, string(kind))
	// Backups hold passwords and API keys.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Backup{}, err
	}
	work, err := os.MkdirTemp(dir, ".work-")
	if err != nil {
		return Backup{}, err
	}
	defer os.RemoveAll(work)

	dump := filepath.Join(work, dumpEntry)
	cfg := s.pool.Config().ConnConfig
	if err := s.pgTool(ctx, "pg_dump", "--format=custom", "--no-owner", "--file="+dump, "--dbname="+cfg.Database); err != nil {
		return Backup{}, err
	}

	commit := version.CommitSHA
	if len(commit) > 7 {
		commit = commit[:7]
	}
	name := fmt.Sprintf("castrarium_backup_v%s_%s.zip", commit, time.Now().Format("2006.01.02_15.04.05.000"))
	archive := filepath.Join(work, name)
	if err := writeZip(archive, map[string]string{dumpEntry: dump, envEntry: s.EnvFile}); err != nil {
		return Backup{}, err
	}
	final := filepath.Join(dir, name)
	if err := os.Rename(archive, final); err != nil {
		return Backup{}, err
	}
	info, err := os.Stat(final)
	if err != nil {
		return Backup{}, err
	}
	return describe(kind, info), nil
}

// writeZip stores each source file under its entry name, skipping missing ones.
func writeZip(path string, entries map[string]string) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	w := zip.NewWriter(f)
	for name, source := range entries {
		in, err := os.Open(source)
		if errors.Is(err, fs.ErrNotExist) && name != dumpEntry {
			continue
		}
		if err != nil {
			return err
		}
		out, err := w.Create(name)
		if err == nil {
			_, err = io.Copy(out, in)
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	return errors.Join(w.Close(), f.Sync())
}

func describe(kind Kind, info fs.FileInfo) Backup {
	return Backup{ID: string(kind) + "/" + info.Name(), Name: info.Name(), Type: kind, Size: info.Size(), Time: info.ModTime().UTC()}
}

// List returns every backup, newest first.
func (s *Service) List() ([]Backup, error) {
	backups := []Backup{}
	for _, kind := range kinds {
		entries, err := os.ReadDir(filepath.Join(s.Dir, string(kind)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return nil, err
			}
			backups = append(backups, describe(kind, info))
		}
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Time.After(backups[j].Time) })
	return backups, nil
}

// Path returns the file for a backup ID, refusing anything outside Dir.
func (s *Service) Path(id string) (string, error) {
	kind, name, _ := strings.Cut(id, "/")
	if !slices.Contains(kinds, Kind(kind)) || name != filepath.Base(name) || !strings.HasSuffix(name, ".zip") {
		return "", ErrNotFound
	}
	path := filepath.Join(s.Dir, kind, name)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return "", ErrNotFound
	}
	return path, nil
}

// Delete removes one backup.
func (s *Service) Delete(id string) error {
	path, err := s.Path(id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (s *Service) prune(kind Kind) error {
	backups, err := s.List()
	if err != nil {
		return err
	}
	for _, b := range backups {
		if b.Type == kind && time.Since(b.Time) > Retention {
			if err := s.Delete(b.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// RunScheduled makes a scheduled backup if the last one is older than
// Interval. Checking often, rather than sleeping for a week, survives restarts.
func (s *Service) RunScheduled(ctx context.Context) error {
	backups, err := s.List()
	if err != nil {
		return err
	}
	for _, b := range backups {
		if b.Type == Scheduled && time.Since(b.Time) < Interval {
			return nil
		}
	}
	_, err = s.Create(ctx, Scheduled)
	return err
}

// pgTool runs pg_dump or pg_restore against the pool's server. The password
// goes in the environment, where other users cannot read it.
func (s *Service) pgTool(ctx context.Context, tool string, args ...string) error {
	cfg := s.pool.Config().ConnConfig
	// TLS with a plain fallback is libpq's "prefer".
	sslMode := "disable"
	if cfg.TLSConfig != nil {
		sslMode = "require"
		for _, f := range cfg.Fallbacks {
			if f.TLSConfig == nil {
				sslMode = "prefer"
			}
		}
	}
	cmd := exec.CommandContext(ctx, tool, append([]string{"--no-password"}, args...)...)
	cmd.Env = append(os.Environ(),
		"PGHOST="+cfg.Host, "PGPORT="+strconv.Itoa(int(cfg.Port)),
		"PGUSER="+cfg.User, "PGPASSWORD="+cfg.Password, "PGSSLMODE="+sslMode)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", tool, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// connectTo opens a pool on another database of the same server.
func (s *Service) connectTo(ctx context.Context, database string) (*pgxpool.Pool, error) {
	cfg := s.pool.Config()
	cfg.ConnConfig.Database = database
	cfg.MinConns = 0
	return pgxpool.NewWithConfig(ctx, cfg)
}

func quote(name string) string { return pgx.Identifier{name}.Sanitize() }
