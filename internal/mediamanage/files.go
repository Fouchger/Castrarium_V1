package mediamanage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// LinkFile is os.Link, replaceable so tests can force the copy fallback.
var LinkFile = os.Link

// Transfer puts a copy of src at dest, which must not exist: a hardlink if
// asked for and possible, else a full copy.
func (s Settings) Transfer(src, dest string) error {
	if s.CopyUsingHardlinks && LinkFile(src, dest) == nil {
		return nil
	}
	return Copy(src, dest)
}

// Copy copies a file and flushes it.
func Copy(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening %s: %w", src, err)
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dest, err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copying %s to %s: %w", src, dest, err)
	}
	if err := out.Sync(); err != nil {
		return fmt.Errorf("flushing %s: %w", dest, err)
	}
	return out.Close()
}

// RunImportScript runs the import script, which puts src at dest itself. It
// gets both as arguments, as the apps give them, and as environment variables.
func (s Settings) RunImportScript(ctx context.Context, src, dest string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.ScriptImportPath, src, dest)
	mode := "Copy"
	if s.CopyUsingHardlinks {
		mode = "HardLink"
	}
	cmd.Env = append(os.Environ(), "Castrarium_SourcePath="+src, "Castrarium_DestinationPath="+dest, "Castrarium_TransferMode="+mode)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("import script %s: %w: %s", s.ScriptImportPath, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// move renames from to to, copying when they are on different filesystems.
func move(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if err := Copy(from, to); err != nil {
			return err
		}
		return os.Remove(from)
	}
	err = filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		return Copy(path, filepath.Join(to, rel))
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(from)
}

// freeName is path, or path with a number when it is taken.
func freeName(path string) string {
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return path
		}
		path = stem + "_" + strconv.Itoa(i) + ext
	}
}

// Delete removes a file, or a folder with all in it, to the recycle bin when
// there is one. A missing path is not an error.
func (s Settings) Delete(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.RecycleBin == "" || Under(s.RecycleBin, path) {
		if info.IsDir() {
			return os.RemoveAll(path)
		}
		return os.Remove(path)
	}
	dest := filepath.Join(s.RecycleBin, filepath.Base(path))
	if !info.IsDir() {
		// Keep the folder's name, so it is known what the file was.
		dest = filepath.Join(s.RecycleBin, filepath.Base(filepath.Dir(path)), filepath.Base(path))
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("recycle bin: %w", err)
	}
	dest = freeName(dest)
	if err := move(path, dest); err != nil {
		return fmt.Errorf("moving %s to the recycle bin: %w", path, err)
	}
	// Age in the bin counts from now.
	now := time.Now()
	return filepath.WalkDir(dest, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			_ = os.Chtimes(p, now, now)
		}
		return nil
	})
}

// CleanRecycleBin removes what has been in the bin for longer than the
// configured days, and the folders that leaves empty. 0 days keeps it all.
func (s Settings) CleanRecycleBin(rootFolders []string, now time.Time) error {
	if s.RecycleBin == "" || s.RecycleBinCleanupDays <= 0 {
		return nil
	}
	if problem := RecycleBinProblem(s.RecycleBin, rootFolders); problem != "" {
		return fmt.Errorf("not emptying the recycle bin %s: %s", s.RecycleBin, problem)
	}
	before := now.AddDate(0, 0, -s.RecycleBinCleanupDays)
	var dirs []string
	err := filepath.WalkDir(s.RecycleBin, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().Before(before) {
			return os.Remove(p)
		}
		return nil
	})
	if os.IsNotExist(err) {
		return nil
	}
	slices.Reverse(dirs)
	for _, dir := range dirs {
		if dir != s.RecycleBin {
			_ = os.Remove(dir) // fails unless empty
		}
	}
	return err
}

// RemoveEmptyFolders removes the empty folders in dir, and dir itself when
// keep is false and nothing is left, if empty folders are to be deleted.
func (s Settings) RemoveEmptyFolders(dir string, keep bool) {
	if !s.DeleteEmptyFolders {
		return
	}
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Reverse(dirs)
	for _, d := range dirs {
		if d != dir || !keep {
			_ = os.Remove(d) // fails unless empty
		}
	}
}

// ApplyPermissions sets the configured mode and group on a file or folder. A
// file gets the folder's mode without the right to run it.
func (s Settings) ApplyPermissions(path string) error {
	if !s.SetPermissionsLinux {
		return nil
	}
	mode, err := strconv.ParseUint(s.ChmodFolder, 8, 32)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	perm := os.FileMode(mode & 0o777)
	if !info.IsDir() {
		perm &^= 0o111
	}
	if mode&0o2000 != 0 && info.IsDir() {
		perm |= os.ModeSetgid
	}
	if err := os.Chmod(path, perm); err != nil {
		return err
	}
	if s.ChownGroup == "" {
		return nil
	}
	gid, err := strconv.Atoi(s.ChownGroup)
	if err != nil {
		group, err := user.LookupGroup(s.ChownGroup)
		if err != nil {
			return err
		}
		if gid, err = strconv.Atoi(group.Gid); err != nil {
			return err
		}
	}
	return os.Chown(path, -1, gid)
}

// ImportExtras copies the files named after a video, such as subtitles, beside
// the imported video.
func (s Settings) ImportExtras(src, dest string) error {
	if !s.ImportExtraFiles {
		return nil
	}
	wanted := Extensions(s.ExtraFileExtensions)
	stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	newStem := strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
	entries, err := os.ReadDir(filepath.Dir(src))
	if err != nil {
		return err
	}
	var failed error
	for _, e := range entries {
		rest, named := strings.CutPrefix(e.Name(), stem+".")
		if !named || e.IsDir() || !slices.Contains(wanted, strings.ToLower(filepath.Ext(e.Name()))) ||
			!(IsSubtitle(e.Name()) || IsVideo(e.Name())) {
			continue
		}
		to := filepath.Join(filepath.Dir(dest), newStem+"."+rest)
		if _, err := os.Lstat(to); !os.IsNotExist(err) {
			continue
		}
		if err := s.Transfer(filepath.Join(filepath.Dir(src), e.Name()), to); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		failed = errors.Join(failed, s.ApplyPermissions(to))
	}
	return failed
}

// SetFileDate changes a file's modification time, unless when is zero.
func SetFileDate(path string, when time.Time) error {
	if when.IsZero() {
		return nil
	}
	return os.Chtimes(path, when, when)
}

// DateOf reads a "2006-01-02" date for a file, zero if there is none or it is
// before what a file can hold.
func DateOf(date string, local bool) time.Time {
	zone := time.UTC
	if local {
		zone = time.Local
	}
	t, err := time.ParseInLocation("2006-01-02", date[:min(len(date), 10)], zone)
	if err != nil || t.Year() < 1970 {
		return time.Time{}
	}
	return t
}

// HasRoom reports whether dir's filesystem keeps the minimum free space after
// size more bytes. It assumes so when that cannot be told.
func (s Settings) HasRoom(dir string, size int64) bool {
	for {
		free, err := freeSpace(dir)
		if err == nil {
			return free-size >= int64(s.MinimumFreeSpaceWhenImporting)<<20
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return true
		}
		dir = parent
	}
}

// Rejected returns the first of paths with an extension the user rejects.
func (s Settings) Rejected(paths []string) string {
	rejected := Extensions(s.UserRejectedExtensions)
	for _, p := range paths {
		if slices.Contains(rejected, strings.ToLower(filepath.Ext(p))) {
			return p
		}
	}
	return ""
}

// FreeSpace is the free space of dir's filesystem in bytes, 0 when unknown.
func FreeSpace(dir string) int64 {
	free, err := freeSpace(dir)
	if err != nil {
		return 0
	}
	return free
}
