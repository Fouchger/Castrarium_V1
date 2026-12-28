// Package mediaimport is Castrarium's explicit import step: it hardlinks a
// finished download from qBittorrent's save path into the right root
// folder, under the names and by the rules of Settings > Media Management,
// instead of relying on qBittorrent's own save-path configuration already
// pointing at the final location (see issue #260 and
// docs/flowdiagrams/01-current-state.md).
//
// A hardlink keeps the file on disk exactly once (no duplicate space, and
// qBittorrent can keep seeding the original path) as long as the source and
// destination are on the same filesystem, which they normally are: the app
// and qbittorrent containers both mount the same host directory at /data
// (see docker-compose.yml). When they aren't, the file is copied rather than
// failing the import.
package mediaimport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/naming"
)

// ErrMultiFileTorrent is returned when contentPath is a directory rather
// than a single file. Extracting one episode's file out of a season-pack
// torrent isn't supported yet -- the same stated limitation
// internal/httpapi/download_monitor.go's CheckCompletedEpisodeDownloads
// already documents for grabs.
var ErrMultiFileTorrent = errors.New("mediaimport: multi-file torrents are not supported yet")

// ErrNoFreeSpace is why nothing is imported onto a nearly full disk.
var ErrNoFreeSpace = errors.New("mediaimport: not enough free space to import")

// ErrRejectedExtension is why a file of a type the user refuses is left alone.
var ErrRejectedExtension = errors.New("mediaimport: the file's extension is rejected")

// videoExtensions are the files an import is allowed to delete as the
// superseded copy of a title. Everything else sharing the title's name --
// subtitles, .nfo, artwork -- is a sidecar and is left alone.
var videoExtensions = map[string]bool{
	".avi": true, ".flv": true, ".iso": true, ".m2ts": true, ".m4v": true,
	".mkv": true, ".mov": true, ".mp4": true, ".mpeg": true, ".mpg": true,
	".ts": true, ".webm": true, ".wmv": true,
}

// MovieFolder is the folder a movie is imported into.
func MovieFolder(rootFolder string, m naming.Movie) string {
	return filepath.Join(rootFolder, naming.Current().MovieFolder(m))
}

// SeriesDir is the folder a series is imported into.
func SeriesDir(rootFolder string, s naming.Series) string {
	return filepath.Join(rootFolder, naming.Current().SeriesFolder(s))
}

// MovieInto imports contentPath (qBittorrent's reported content_path for a
// finished torrent) into a movie's folder and returns the new path. An
// existing file of the same name is replaced; if the import fails, it is left
// as it was. Files of another name which the import replaces are for the
// caller to remove, with RemoveReplaced.
func MovieInto(contentPath, folder string, m naming.Movie, f naming.File) (string, error) {
	ext, err := singleFileExt(contentPath)
	if err != nil {
		return "", err
	}
	if f.Path == "" {
		f.Path = contentPath
	}
	return place(contentPath, folder, naming.Current().MovieFileName(m, f), ext)
}

// episodeBase is where an episode file goes under seriesDir, and its name
// without extension.
func episodeBase(seriesDir string, s naming.Series, episodes []naming.Episode, f naming.File, seasonFolder bool) (dir, baseName string) {
	config := naming.Current()
	dir = seriesDir
	if seasonFolder && len(episodes) > 0 {
		dir = filepath.Join(dir, config.SeasonFolder(s, episodes[0].Season))
	}
	name := config.EpisodeFileName(s, episodes, f)
	return filepath.Join(dir, filepath.Dir(name)), filepath.Base(name)
}

// EpisodeInto is MovieInto for the file holding episodes of a series.
func EpisodeInto(contentPath, seriesDir string, s naming.Series, episodes []naming.Episode, f naming.File, seasonFolder bool) (string, error) {
	ext, err := singleFileExt(contentPath)
	if err != nil {
		return "", err
	}
	if f.Path == "" {
		f.Path = contentPath
	}
	dir, baseName := episodeBase(seriesDir, s, episodes, f, seasonFolder)
	return place(contentPath, dir, baseName, ext)
}

// MovieRenamePath is where the naming puts a movie's existing file.
func MovieRenamePath(existingPath, movieDir string, m naming.Movie, f naming.File) string {
	f.Path = existingPath
	name := naming.Current().MovieFileName(m, f)
	return filepath.Join(movieDir, name+filepath.Ext(existingPath))
}

// EpisodeRenamePath is where the naming puts an existing episode file.
func EpisodeRenamePath(existingPath, seriesDir string, s naming.Series, episodes []naming.Episode, f naming.File, seasonFolder bool) string {
	f.Path = existingPath
	dir, baseName := episodeBase(seriesDir, s, episodes, f, seasonFolder)
	return filepath.Join(dir, baseName+filepath.Ext(existingPath))
}

// ErrDestinationExists is why a file is not renamed onto another.
var ErrDestinationExists = errors.New("there is already a file at the destination")

// Rename moves a file to its new name -- "Preview Rename" and "Organize"
// (#392, #495). No existing file is ever replaced.
func Rename(existingPath, dest string) error {
	if dest == existingPath {
		return nil
	}
	from, err := os.Stat(existingPath)
	if err != nil {
		return fmt.Errorf("mediaimport: statting %s: %w", existingPath, err)
	}
	// The same file is a change of case only, on a filesystem that ignores it.
	if to, err := os.Lstat(dest); err == nil && !os.SameFile(from, to) {
		return fmt.Errorf("mediaimport: %s: %w", dest, ErrDestinationExists)
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("mediaimport: statting %s: %w", dest, err)
	}
	if err := makeDirs(filepath.Dir(dest)); err != nil {
		return err
	}
	if err := os.Rename(existingPath, dest); err != nil {
		return fmt.Errorf("mediaimport: renaming %s to %s: %w", existingPath, dest, err)
	}
	return nil
}

// RemoveReplaced removes the files an import at dest took the place of.
func RemoveReplaced(dest string, replaced ...string) error {
	destInfo, err := os.Stat(dest)
	if err != nil {
		return fmt.Errorf("mediaimport: statting %s: %w", dest, err)
	}
	settings := mediamanage.Current()
	var failed error
	for _, path := range replaced {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || os.SameFile(info, destInfo) {
			continue
		}
		failed = errors.Join(failed, settings.Delete(path))
	}
	return failed
}

// makeDirs creates dir and gives the folders it had to create the configured
// permissions.
func makeDirs(dir string) error {
	var created []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil || filepath.Dir(d) == d {
			break
		}
		created = append(created, d)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mediaimport: creating %s: %w", dir, err)
	}
	for _, d := range created {
		if err := mediamanage.Current().ApplyPermissions(d); err != nil {
			return fmt.Errorf("mediaimport: permissions of %s: %w", d, err)
		}
	}
	return nil
}

// place puts src at dir/baseName+ext, then removes any superseded video of
// the same name. The order matters: nothing existing is touched until the
// new file is completely in place.
func place(src, dir, baseName, ext string) (string, error) {
	if baseName == "" || strings.ContainsRune(baseName, filepath.Separator) {
		return "", fmt.Errorf("mediaimport: the naming format gives no usable name for %s", src)
	}
	settings := mediamanage.Current()
	dest := filepath.Join(dir, baseName+ext)
	if !settings.SkipFreeSpaceCheckWhenImporting {
		if info, err := os.Stat(src); err == nil && !settings.HasRoom(dir, info.Size()) {
			return "", ErrNoFreeSpace
		}
	}
	if err := transfer(settings, src, dest); err != nil {
		return "", err
	}
	// The import has happened; what follows only tidies it.
	err := errors.Join(settings.ApplyPermissions(dest), settings.ImportExtras(src, dest), removeOtherVideos(dest, baseName))
	if err != nil {
		return "", err
	}
	return dest, nil
}

// removeOtherVideos removes the video files beside dest that are named
// baseName with a different extension, so that a quality-upgrade import
// (#263) doesn't leave the file it replaces behind as an orphan. Names are
// compared literally rather than by glob, as titles may contain "[" and "]".
// It does nothing when dest itself isn't a video, which would otherwise
// delete the only playable copy.
func removeOtherVideos(dest, baseName string) error {
	if !videoExtensions[strings.ToLower(filepath.Ext(dest))] {
		return nil
	}
	dir := filepath.Dir(dest)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("mediaimport: checking %s for an existing file: %w", dir, err)
	}
	var others []string
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if !e.IsDir() && videoExtensions[strings.ToLower(ext)] && strings.TrimSuffix(e.Name(), ext) == baseName {
			others = append(others, filepath.Join(dir, e.Name()))
		}
	}
	return RemoveReplaced(dest, others...)
}

// singleFileExt confirms contentPath is a single file (not a season-pack
// directory) of a wanted type and returns its extension.
func singleFileExt(contentPath string) (string, error) {
	info, err := os.Stat(contentPath)
	if err != nil {
		return "", fmt.Errorf("mediaimport: statting %s: %w", contentPath, err)
	}
	if info.IsDir() {
		return "", ErrMultiFileTorrent
	}
	if mediamanage.Current().Rejected([]string{contentPath}) != "" {
		return "", ErrRejectedExtension
	}
	return filepath.Ext(contentPath), nil
}

// transfer puts src at dest, creating dest's parent directories first. The
// file is built under a temporary name and renamed over dest, so an existing
// dest is either replaced whole or, on failure, left untouched. dest is
// derived from what is being imported, so anything already there is either
// this same import retried or an older file for the same title.
func transfer(settings mediamanage.Settings, src, dest string) error {
	dir := filepath.Dir(dest)
	if err := makeDirs(dir); err != nil {
		return err
	}
	tmp, err := tempName(dir)
	if err != nil {
		return err
	}
	// Also needed after a successful rename: renaming one hardlink of a file
	// onto another (a repeated import) succeeds but leaves tmp in place.
	defer os.Remove(tmp)

	if settings.UseScriptImport {
		if err := settings.RunImportScript(context.Background(), src, tmp); err != nil {
			return err
		}
		if _, err := os.Stat(tmp); err != nil {
			return fmt.Errorf("mediaimport: the import script made no file: %w", err)
		}
	} else if err := settings.Transfer(src, tmp); err != nil {
		return err
	}
	// A file being replaced goes to the recycle bin, if there is one.
	if old, err := os.Stat(dest); err == nil && settings.RecycleBin != "" {
		if fresh, err := os.Stat(tmp); err == nil && !os.SameFile(old, fresh) {
			if err := settings.Delete(dest); err != nil {
				return err
			}
		}
	}
	if err := os.Rename(tmp, dest); err != nil {
		return fmt.Errorf("mediaimport: replacing %s: %w", dest, err)
	}
	return nil
}

// tempName returns an unused path in dir. It doesn't end in a video
// extension, so media scanners ignore a half-copied file.
func tempName(dir string) (string, error) {
	f, err := os.CreateTemp(dir, ".import-*.tmp")
	if err != nil {
		return "", fmt.Errorf("mediaimport: creating a temporary file in %s: %w", dir, err)
	}
	f.Close()
	// os.Link needs a path that doesn't exist yet.
	if err := os.Remove(f.Name()); err != nil {
		return "", fmt.Errorf("mediaimport: removing %s: %w", f.Name(), err)
	}
	return f.Name(), nil
}
