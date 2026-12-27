// Package mediaimport is Castrarium's explicit import step: it hardlinks a
// finished download from qBittorrent's save path into the right root
// folder, using a fixed naming convention, instead of relying on
// qBittorrent's own save-path configuration already pointing at the final
// location (see issue #260 and docs/flowdiagrams/01-current-state.md).
//
// A hardlink keeps the file on disk exactly once (no duplicate space, and
// qBittorrent can keep seeding the original path) as long as the source and
// destination are on the same filesystem, which they normally are: the app
// and qbittorrent containers both mount the same host directory at /data
// (see docker-compose.yml). When they aren't, Movie/Episode fall back to a
// full copy rather than failing the import.
package mediaimport

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrMultiFileTorrent is returned when contentPath is a directory rather
// than a single file. Extracting one episode's file out of a season-pack
// torrent isn't supported yet -- the same stated limitation
// internal/httpapi/download_monitor.go's CheckCompletedEpisodeDownloads
// already documents for grabs.
var ErrMultiFileTorrent = errors.New("mediaimport: multi-file torrents are not supported yet")

var invalidFilenameChars = regexp.MustCompile(`[<>:"/\\|?*]`)

// videoExtensions are the files an import is allowed to delete as the
// superseded copy of a title. Everything else sharing the title's name --
// subtitles, .nfo, artwork -- is a sidecar and is left alone.
var videoExtensions = map[string]bool{
	".avi": true, ".flv": true, ".iso": true, ".m2ts": true, ".m4v": true,
	".mkv": true, ".mov": true, ".mp4": true, ".mpeg": true, ".mpg": true,
	".ts": true, ".webm": true, ".wmv": true,
}

// linkFile is os.Link, replaceable so tests can force the copy fallback.
var linkFile = os.Link

// sanitize strips characters that aren't valid in a filename on common
// filesystems (Windows' restrictions are the strictest, so this also covers
// Linux/macOS hosts).
func sanitize(name string) string {
	return strings.TrimSpace(invalidFilenameChars.ReplaceAllString(name, ""))
}

// Movie imports contentPath (qBittorrent's reported content_path for a
// finished torrent) into rootFolder as "Title (Year)/Title (Year).ext". A
// quality-upgrade re-import (see issue #263) replaces whatever movie file
// is already in that folder, even one with a different container
// extension (a higher-quality release often carries one). If the import
// fails, the existing movie file is left as it was.
func Movie(contentPath, rootFolder, title string, year int) (string, error) {
	return MovieInto(contentPath, MovieFolder(rootFolder, title, year), title, year, 1)
}

// MovieInto is Movie for a movie whose folder is already known.
func MovieInto(contentPath, folder, title string, year, version int) (string, error) {
	ext, err := singleFileExt(contentPath)
	if err != nil {
		return "", err
	}
	return place(contentPath, folder, movieName(title, year, version), ext)
}

// VersionSuffix is what the names of an extra copy of a movie end with.
func VersionSuffix(version int) string {
	if version < 2 {
		return ""
	}
	return fmt.Sprintf(" (Version %d)", version)
}

func movieName(title string, year, version int) string {
	return sanitize(fmt.Sprintf("%s (%d)", title, year)) + VersionSuffix(version)
}

// Episode imports contentPath into rootFolder as
// "Series (Year)/Season NN/Series (Year) - SxxEyy.ext", the per-episode
// equivalent of Movie (including Movie's own upgrade-replace behavior).
func Episode(contentPath, rootFolder, seriesTitle string, year, season, episode int) (string, error) {
	return EpisodeInto(contentPath, SeriesDir(rootFolder, seriesTitle, year), seriesTitle, year, season, episode, true)
}

// SeriesDir is the folder this package's naming gives a series.
func SeriesDir(rootFolder, seriesTitle string, year int) string {
	return filepath.Join(rootFolder, sanitize(fmt.Sprintf("%s (%d)", seriesTitle, year)))
}

// episodePath returns where an episode file goes under seriesDir, and its
// name without extension.
func episodePath(seriesDir, seriesTitle string, year, season, episode int, seasonFolder bool) (dir, baseName string) {
	dir = seriesDir
	if seasonFolder {
		dir = filepath.Join(seriesDir, fmt.Sprintf("Season %02d", season))
	}
	seriesName := sanitize(fmt.Sprintf("%s (%d)", seriesTitle, year))
	return dir, sanitize(fmt.Sprintf("%s - S%02dE%02d", seriesName, season, episode))
}

// EpisodeInto is Episode for a series whose folder and Season Folder setting
// are already known.
func EpisodeInto(contentPath, seriesDir, seriesTitle string, year, season, episode int, seasonFolder bool) (string, error) {
	ext, err := singleFileExt(contentPath)
	if err != nil {
		return "", err
	}
	dir, baseName := episodePath(seriesDir, seriesTitle, year, season, episode, seasonFolder)
	return place(contentPath, dir, baseName, ext)
}

// MovieRenamePath is where RenameMovie would put existingPath.
func MovieRenamePath(existingPath, movieDir, title string, year, version int) string {
	return filepath.Join(movieDir, movieName(title, year, version)+filepath.Ext(existingPath))
}

// ErrDestinationExists is why a movie file is not renamed onto another.
var ErrDestinationExists = errors.New("there is already a file at the destination")

// RenameMovie renames a movie's file to its canonical name in the movie's
// folder -- "Preview Rename" and "Organize" (#392, #495). As in Radarr, the
// folder keeps its name and no existing file is ever replaced.
func RenameMovie(existingPath, movieDir, title string, year, version int) (string, error) {
	dest := MovieRenamePath(existingPath, movieDir, title, year, version)
	if dest == existingPath {
		return dest, nil
	}
	from, err := os.Stat(existingPath)
	if err != nil {
		return "", fmt.Errorf("mediaimport: statting %s: %w", existingPath, err)
	}
	// The same file is a change of case only, on a filesystem that ignores it.
	if to, err := os.Lstat(dest); err == nil && !os.SameFile(from, to) {
		return "", fmt.Errorf("mediaimport: %s: %w", dest, ErrDestinationExists)
	} else if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("mediaimport: statting %s: %w", dest, err)
	}
	if err := os.Rename(existingPath, dest); err != nil {
		return "", fmt.Errorf("mediaimport: renaming %s to %s: %w", existingPath, dest, err)
	}
	return dest, nil
}

// RenameEpisode is RenameMovie's per-episode counterpart, using Episode's
// own naming convention.
func RenameEpisode(existingPath, seriesDir, seriesTitle string, year, season, episode int, seasonFolder bool) (string, error) {
	ext := filepath.Ext(existingPath)
	dir, baseName := episodePath(seriesDir, seriesTitle, year, season, episode, seasonFolder)
	return renamePlace(existingPath, dir, baseName, ext)
}

// renamePlace is place's in-place-rename counterpart: it moves src to
// dir/baseName+ext (creating dir first) instead of linking/copying a
// separate source file in. A no-op when src is already at that path.
func renamePlace(src, dir, baseName, ext string) (string, error) {
	dest := filepath.Join(dir, baseName+ext)
	if dest == src {
		return dest, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("mediaimport: creating %s: %w", dir, err)
	}
	if err := os.Rename(src, dest); err != nil {
		return "", fmt.Errorf("mediaimport: renaming %s to %s: %w", src, dest, err)
	}
	if err := removeOtherVideos(dest, baseName); err != nil {
		return "", err
	}
	return dest, nil
}

// place puts src at dir/baseName+ext, then removes any superseded video of
// the same name. The order matters: nothing existing is touched until the
// new file is completely in place.
func place(src, dir, baseName, ext string) (string, error) {
	dest := filepath.Join(dir, baseName+ext)
	if err := linkOrCopy(src, dest); err != nil {
		return "", err
	}
	if err := removeOtherVideos(dest, baseName); err != nil {
		return "", err
	}
	return dest, nil
}

// removeOtherVideos removes the video files beside dest that are named
// baseName with a different extension, so that a quality-upgrade import
// (#263) doesn't leave the file it replaces behind as an orphan --
// mediaimport keeps no separate record of a title's previous file, only the
// naming convention itself. Names are compared literally rather than by
// glob, as titles may contain "[" and "]". It does nothing when dest itself
// isn't a video, which would otherwise delete the only playable copy.
func removeOtherVideos(dest, baseName string) error {
	if !videoExtensions[strings.ToLower(filepath.Ext(dest))] {
		return nil
	}
	destInfo, err := os.Stat(dest)
	if err != nil {
		return fmt.Errorf("mediaimport: statting %s: %w", dest, err)
	}
	dir := filepath.Dir(dest)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("mediaimport: checking %s for an existing file: %w", dir, err)
	}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if e.IsDir() || !videoExtensions[strings.ToLower(ext)] || strings.TrimSuffix(e.Name(), ext) != baseName {
			continue
		}
		path := filepath.Join(dir, e.Name())
		// Skip dest itself, including under another spelling on a
		// case-insensitive filesystem.
		if info, err := os.Stat(path); err == nil && os.SameFile(info, destInfo) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("mediaimport: removing existing %s: %w", path, err)
		}
	}
	return nil
}

// singleFileExt confirms contentPath is a single file (not a season-pack
// directory) and returns its extension.
func singleFileExt(contentPath string) (string, error) {
	info, err := os.Stat(contentPath)
	if err != nil {
		return "", fmt.Errorf("mediaimport: statting %s: %w", contentPath, err)
	}
	if info.IsDir() {
		return "", ErrMultiFileTorrent
	}
	return filepath.Ext(contentPath), nil
}

// linkOrCopy hardlinks src to dest, creating dest's parent directories
// first. It falls back to a full copy when src and dest aren't on the same
// filesystem, since a hardlink can't span filesystems. The file is built
// under a temporary name and renamed over dest, so an existing dest is
// either replaced whole or, on failure, left untouched. dest is derived
// entirely from the title/year/season/episode being imported, so anything
// already there is either this same import retried or an older file for the
// same title.
func linkOrCopy(src, dest string) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mediaimport: creating %s: %w", dir, err)
	}
	tmp, err := tempName(dir)
	if err != nil {
		return err
	}
	// Also needed after a successful rename: renaming one hardlink of a file
	// onto another (a repeated import) succeeds but leaves tmp in place.
	defer os.Remove(tmp)

	if err := linkFile(src, tmp); err != nil {
		if err := copyFile(src, tmp); err != nil {
			return err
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

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("mediaimport: opening %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("mediaimport: creating %s: %w", dest, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("mediaimport: copying %s to %s: %w", src, dest, err)
	}
	// Flush before the rename replaces the old file with this copy.
	if err := out.Sync(); err != nil {
		return fmt.Errorf("mediaimport: flushing %s: %w", dest, err)
	}
	return out.Close()
}

// MovieFolder is the folder Movie imports a title into.
func MovieFolder(rootFolder, title string, year int) string {
	return filepath.Join(rootFolder, sanitize(fmt.Sprintf("%s (%d)", title, year)))
}
