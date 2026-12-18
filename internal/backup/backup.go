// Package backup implements #199's Settings -> Backup: a full PostgreSQL dump/restore via the
// pg_dump/pg_restore binaries (deploy/docker/Dockerfile copies the exact version-matched ones
// from the official postgres image -- see that file's own comment for why Alpine's own package
// repo doesn't work here), stored as files under a configured directory. Deliberately outside
// Postgres itself -- not a database table -- so a backup survives total database loss, the
// actual disaster-recovery case this exists for. See internal/api/backup.go for the HTTP surface
// and the post-restore migration step (kept out of this package so it has no internal/db
// dependency, just the two external binaries).
package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Info is one backup file as the Settings -> Backup tab lists it.
type Info struct {
	Filename  string    `json:"filename"`
	SizeBytes int64     `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
}

// filenamePattern is also the boundary that keeps a URL path parameter (an untrusted filename)
// from ever becoming a path-traversal or arbitrary-file read/delete -- anything not matching
// this is rejected before it reaches the filesystem.
var filenamePattern = regexp.MustCompile(`^castrarium_backup_v[A-Za-z0-9.\-]+_\d{4}\.\d{2}\.\d{2}_\d{2}\.\d{2}\.\d{2}\.dump$`)

// pgCustomFormatMagic is the literal first bytes of a pg_dump --format=custom archive --
// confirmed against a real dump this session, not assumed. Used to reject an uploaded "restore
// this" file that isn't actually one, before ever handing it to pg_restore.
var pgCustomFormatMagic = []byte("PGDMP")

// ErrToolNotFound is returned by Create/Restore when pg_dump/pg_restore isn't on PATH. Callers
// (and tests, via errors.Is) should treat this as "unavailable in this environment", not a fatal
// bug -- true on the maintainers' own dev machines, which have neither installed natively, and
// matches this codebase's existing t.Skipf("postgres not reachable...") pattern for missing
// local infrastructure.
var ErrToolNotFound = errors.New("pg_dump/pg_restore not found on PATH")

// ErrInvalidFilename is returned by Path/Delete for a filename that doesn't match the backup
// naming convention -- never attempted against the filesystem at all.
var ErrInvalidFilename = errors.New("invalid backup filename")

// ErrNotACustomFormatDump is returned by ValidateUpload for a file that doesn't start with
// pg_dump custom format's own magic bytes.
var ErrNotACustomFormatDump = errors.New("not a pg_dump custom-format archive")

// Service runs pg_dump/pg_restore against DatabaseURL, storing archives under Dir.
type Service struct {
	Dir         string
	DatabaseURL string
	// Version is the running Castrarium build's version (same source as api.AboutHandler.Version)
	// -- embedded in each backup's filename, informational only (not parsed back on restore; the
	// restored schema_migrations table plus the post-restore db.Migrate() call, done by the
	// caller, is what actually matters for "migrate to latest on recovery").
	Version string

	// PgDumpPath/PgRestorePath are overridable for tests; default to resolving the binaries on
	// PATH, matching where deploy/docker/Dockerfile installs them in the real image.
	PgDumpPath    string
	PgRestorePath string
}

func (s *Service) pgDumpPath() string {
	if s.PgDumpPath != "" {
		return s.PgDumpPath
	}
	return "pg_dump"
}

func (s *Service) pgRestorePath() string {
	if s.PgRestorePath != "" {
		return s.PgRestorePath
	}
	return "pg_restore"
}

func lookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrToolNotFound, name)
	}
	return path, nil
}

// sanitizeVersion keeps a running version string filesystem-safe -- "dev" and a real tag
// (v0.1.6) are both already safe, this only guards against something unexpected.
func sanitizeVersion(v string) string {
	if v == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// Create runs pg_dump into a new timestamped archive under Dir, returning its Info.
func (s *Service) Create(ctx context.Context) (*Info, error) {
	tool, err := lookPath(s.pgDumpPath())
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating backup directory: %w", err)
	}

	filename := fmt.Sprintf("castrarium_backup_v%s_%s.dump", sanitizeVersion(s.Version), time.Now().UTC().Format("2006.01.02_15.04.05"))
	path := filepath.Join(s.Dir, filename)

	// --format=custom is already compressed -- no separate zip step needed (a deliberate
	// simplification over the Servarr family's zip-of-{db,config.xml}, which bundles more than
	// one artifact; Castrarium's backup is one coherent Postgres dump).
	cmd := exec.CommandContext(ctx, tool, s.DatabaseURL, "--format=custom", "--file="+path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("pg_dump failed: %w: %s", err, strings.TrimSpace(string(output)))
	}

	return s.statFile(filename)
}

// List returns every backup under Dir, newest first. An absent directory (nothing backed up
// yet) is an empty list, not an error.
func (s *Service) List() ([]Info, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Info{}, nil
		}
		return nil, fmt.Errorf("reading backup directory: %w", err)
	}

	infos := make([]Info, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !filenamePattern.MatchString(e.Name()) {
			continue
		}
		info, err := s.statFile(e.Name())
		if err != nil {
			continue
		}
		infos = append(infos, *info)
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].CreatedAt.After(infos[j].CreatedAt) })
	return infos, nil
}

func (s *Service) statFile(filename string) (*Info, error) {
	fi, err := os.Stat(filepath.Join(s.Dir, filename))
	if err != nil {
		return nil, fmt.Errorf("stat backup file: %w", err)
	}
	return &Info{Filename: filename, SizeBytes: fi.Size(), CreatedAt: fi.ModTime()}, nil
}

// Path returns filename's full filesystem path, after validating it against the backup naming
// convention -- the boundary that keeps a URL path parameter from ever reaching the filesystem
// as a path-traversal or arbitrary-file reference.
func (s *Service) Path(filename string) (string, error) {
	if !filenamePattern.MatchString(filename) {
		return "", ErrInvalidFilename
	}
	return filepath.Join(s.Dir, filename), nil
}

// Delete removes an existing backup by filename.
func (s *Service) Delete(filename string) error {
	path, err := s.Path(filename)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("deleting backup: %w", err)
	}
	return nil
}

// ValidateUpload checks that content actually looks like a pg_dump custom-format archive before
// it's ever accepted as a restore source -- matches Bazarr's own magic-byte check practice
// (confirmed this session, not assumed) for an admin-uploaded restore file.
func ValidateUpload(content []byte) error {
	if len(content) < len(pgCustomFormatMagic) || string(content[:len(pgCustomFormatMagic)]) != string(pgCustomFormatMagic) {
		return ErrNotACustomFormatDump
	}
	return nil
}

// SaveUpload validates and writes an uploaded restore file into Dir as a regular backup --
// unifying "restore from the list" and "restore from an uploaded file" into one path: an upload
// always lands as a normal backup entry first, then gets restored like any other.
func (s *Service) SaveUpload(content []byte) (*Info, error) {
	if err := ValidateUpload(content); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating backup directory: %w", err)
	}

	filename := fmt.Sprintf("castrarium_backup_v%s_%s.dump", sanitizeVersion("uploaded"), time.Now().UTC().Format("2006.01.02_15.04.05"))
	path := filepath.Join(s.Dir, filename)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return nil, fmt.Errorf("saving uploaded backup: %w", err)
	}
	return s.statFile(filename)
}

// Restore runs pg_restore --clean --if-exists against an existing backup file (already under
// Dir, from List/Path, or just-saved via SaveUpload) -- it does not run migrations afterward;
// the caller (internal/api/backup.go) does that immediately after, using the already-open
// *pgxpool.Pool and migrations.FS this package has no dependency on, keeping this package's only
// external dependency the pg_restore binary itself.
func (s *Service) Restore(ctx context.Context, path string) error {
	tool, err := lookPath(s.pgRestorePath())
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, tool, "--clean", "--if-exists", "-d", s.DatabaseURL, path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pg_restore failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// DeleteOlderThan removes every backup older than cutoff -- the retention half of #199's
// scheduled-backup job.
func (s *Service) DeleteOlderThan(cutoff time.Time) error {
	infos, err := s.List()
	if err != nil {
		return err
	}
	for _, info := range infos {
		if info.CreatedAt.Before(cutoff) {
			if err := s.Delete(info.Filename); err != nil {
				return fmt.Errorf("deleting expired backup %s: %w", info.Filename, err)
			}
		}
	}
	return nil
}
