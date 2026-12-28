package httpapi

// Duplicate copies of a movie: what Library Import compares, deletes and
// keeps as extra versions. Radarr has no equivalent.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// hasMovieCopy reports whether a library entry already holds a copy. A folder
// only guessed from the title, as for a movie a collection added, does not
// count until it is imported or scanned.
func hasMovieCopy(m models.MovieLibraryEntry) bool {
	return m.HasFile || m.FolderPath != "" && findMovieFile(m.FolderPath) != ""
}

// mappedMovieFolders returns the folders Library Import must not offer: the
// recorded ones, and those holding the file of a movie with none recorded.
func (s *Server) mappedMovieFolders(ctx context.Context) (map[string]bool, error) {
	movies, err := db.ListMovieLibrary(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range movies {
		if m.FolderPath != "" || m.HasFile {
			out[movieDir(m)] = true
		}
	}
	return out, nil
}

// addImportedMovie puts the movie in folder path into the library, returning
// its entry and folder, or why it couldn't. An entry with no file of its own
// takes the folder; otherwise a second copy needs KeepVersion.
func (s *Server) addImportedMovie(ctx context.Context, rootPath, path string, item libraryImportItem, details tmdb.MovieDetails) (models.MovieLibraryEntry, string, string) {
	var none models.MovieLibraryEntry
	const already = "This movie is already in the library."
	mapped, err := s.mappedMovieFolders(ctx)
	if err != nil {
		return none, path, "Unable to retrieve the movie library."
	}
	versions, err := db.ListMovieVersions(ctx, s.DB, item.TmdbID)
	if err != nil {
		return none, path, "Unable to retrieve the movie library."
	}
	for _, v := range versions {
		if !v.HasFile && (movieDir(v) == path || !hasMovieCopy(v)) && (!mapped[path] || movieDir(v) == path) {
			if err := db.AdoptMovie(ctx, s.DB, v.ID, rootPath, item.QualityProfileID); err != nil {
				return none, path, "Unable to add to the library."
			}
			return v, path, ""
		}
	}
	if mapped[path] {
		return none, path, already
	}

	year := releaseYear(details.ReleaseDate)
	if len(versions) == 0 {
		entry, err := db.AddMovieToLibrary(ctx, s.DB, item.TmdbID, details.Title, year, details.PosterPath, item.QualityProfileID, rootPath)
		if errors.Is(err, db.ErrAlreadyInLibrary) {
			return none, path, already
		}
		if err != nil {
			applog.Warnf("LibraryImport", "Adding tmdbId %d failed: %v", item.TmdbID, err)
			return none, path, "Unable to add to the library."
		}
		entry.FolderPath = path
		publishMovieAdded(ctx, s.DB, entry)
		return entry, path, ""
	}
	if !item.KeepVersion {
		return none, path, already
	}

	version := versions[len(versions)-1].Version + 1
	renamed, version, err := renameAsVersion(path, version)
	if err != nil {
		applog.Warnf("LibraryImport", "Renaming %s as a version failed: %v", path, err)
		return none, path, "Unable to rename the folder: " + err.Error()
	}
	entry, err := db.AddMovieVersion(ctx, s.DB, item.TmdbID, version, details.Title, year, details.PosterPath, item.QualityProfileID, rootPath)
	if err != nil {
		applog.Warnf("LibraryImport", "Adding version %d of tmdbId %d failed: %v", version, item.TmdbID, err)
		return none, renamed, "Renamed, but unable to add to the library."
	}
	entry.FolderPath = renamed
	publishMovieAdded(ctx, s.DB, entry)
	return entry, renamed, ""
}

// renameAsVersion adds " (Version N)" to the names of a movie's folder, its
// video file and that file's sidecars, returning the new folder and the
// number used: the first from version on whose folder name is free.
func renameAsVersion(folder string, version int) (string, int, error) {
	target := folder + naming.VersionSuffix(version)
	for {
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			break
		} else if err != nil {
			return "", 0, err
		}
		version++
		target = folder + naming.VersionSuffix(version)
	}
	if err := os.Rename(folder, target); err != nil {
		return "", 0, err
	}
	video := findMovieFile(target)
	if video == "" {
		return target, version, nil
	}
	dir := filepath.Dir(video)
	stem := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return target, version, nil
	}
	for _, e := range entries {
		// The video and its sidecars: "stem.mkv", "stem.en.srt", "stem.nfo".
		rest, ok := strings.CutPrefix(e.Name(), stem+".")
		if !ok || e.IsDir() {
			continue
		}
		to := filepath.Join(dir, stem+naming.VersionSuffix(version)+"."+rest)
		if _, err := os.Lstat(to); !os.IsNotExist(err) {
			continue
		}
		if err := os.Rename(filepath.Join(dir, e.Name()), to); err != nil {
			applog.Warnf("LibraryImport", "Renaming %s failed: %v", e.Name(), err)
		}
	}
	return target, version, nil
}

type movieCopy struct {
	RootFolderID int       `json:"rootFolderId,omitempty"`
	RelativePath string    `json:"relativePath"`
	Path         string    `json:"path"`
	InLibrary    bool      `json:"inLibrary"`
	Version      int       `json:"version,omitempty"`
	File         string    `json:"file,omitempty"`
	Quality      string    `json:"quality"`
	FileSize     int64     `json:"fileSize"`
	FolderSize   int64     `json:"folderSize"`
	FileCount    int       `json:"fileCount"`
	Subtitles    int       `json:"subtitles"`
	Modified     time.Time `json:"modified"`
}

// inspectCopy describes what a movie folder holds.
func inspectCopy(path string) movieCopy {
	c := movieCopy{Path: path, RelativePath: filepath.Base(path), Quality: models.QualityUnknown}
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			c.FileCount++
			c.FolderSize += info.Size()
			if subtitleExtensions[strings.ToLower(filepath.Ext(d.Name()))] {
				c.Subtitles++
			}
		}
		return nil
	})
	if file := findMovieFile(path); file != "" {
		c.File = filepath.Base(file)
		if info, err := os.Stat(file); err == nil {
			c.FileSize, c.Modified = info.Size(), info.ModTime()
		}
		c.Quality = models.ParseQuality(c.File)
		if c.Quality == models.QualityUnknown {
			c.Quality = models.ParseQuality(filepath.Base(path))
		}
	}
	return c
}

// sortCopies puts the best quality first, the larger file first within one.
func sortCopies(copies []movieCopy) {
	sort.SliceStable(copies, func(i, j int) bool {
		a, b := models.QualityRank(copies[i].Quality), models.QualityRank(copies[j].Quality)
		if a != b {
			return a > b
		}
		return copies[i].FileSize > copies[j].FileSize
	})
}

// importableFolder returns the path of a folder directly inside a movie
// folder of Settings > Folders that belongs to no library movie.
func (s *Server) importableFolder(r *http.Request, rootFolderID int, relativePath string) (string, bool) {
	roots, err := s.movieRootFolders(r)
	if err != nil || !validRelativePath(relativePath) || strings.HasPrefix(relativePath, ".") ||
		specialFolders[strings.ToLower(relativePath)] {
		return "", false
	}
	mapped, err := s.mappedMovieFolders(r.Context())
	if err != nil {
		return "", false
	}
	for _, root := range roots {
		if root.ID != rootFolderID {
			continue
		}
		path := filepath.Join(root.Path, relativePath)
		// Lstat: a link to a folder is not the folder.
		info, err := os.Lstat(path)
		return path, err == nil && info.IsDir() && !mapped[path]
	}
	return "", false
}

// handleListMovieCopies implements POST /api/v1/libraryimport/copies: the
// library's copies of a movie and the listed folders matched to it, best
// quality first.
func (s *Server) handleListMovieCopies(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TmdbID  int `json:"tmdbId"`
		Folders []struct {
			RootFolderID int    `json:"rootFolderId"`
			RelativePath string `json:"relativePath"`
		} `json:"folders"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.TmdbID <= 0 {
		writeError(w, http.StatusBadRequest, "A valid tmdbId is required.")
		return
	}
	versions, err := db.ListMovieVersions(r.Context(), s.DB, body.TmdbID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
		return
	}
	copies := []movieCopy{}
	seen := map[string]bool{}
	for _, v := range versions {
		dir := movieDir(v)
		// An entry with no file is no copy: an import fills it.
		if !hasMovieCopy(v) || findMovieFile(dir) == "" {
			continue
		}
		c := inspectCopy(dir)
		c.InLibrary, c.Version = true, v.Version
		if v.FileQuality != "" {
			c.Quality = v.FileQuality
		}
		copies, seen[dir] = append(copies, c), true
	}
	for _, f := range body.Folders {
		path, ok := s.importableFolder(r, f.RootFolderID, f.RelativePath)
		if !ok || seen[path] {
			continue
		}
		c := inspectCopy(path)
		c.RootFolderID = f.RootFolderID
		copies, seen[path] = append(copies, c), true
	}
	sortCopies(copies)
	writeJSON(w, http.StatusOK, map[string]any{"copies": copies})
}

// deletableFolder refuses a folder that is or holds one from Settings >
// Folders, or that shares anything with a series' folder.
func (s *Server) deletableFolder(ctx context.Context, path string) error {
	roots, err := db.ListRootFolders(ctx, s.DB)
	if err != nil {
		return err
	}
	for _, root := range roots {
		if within(path, root.Path) {
			return errors.New(path + " holds a root folder")
		}
	}
	shows, err := db.ListSeriesLibrary(ctx, s.DB)
	if err != nil {
		return err
	}
	for _, show := range shows {
		if within(path, seriesDir(show)) || within(seriesDir(show), path) {
			return fmt.Errorf("%s is shared with %q", path, show.Title)
		}
	}
	return nil
}

// handleDeleteMovieCopy implements DELETE /api/v1/libraryimport/copies:
// removes one copy's folder and everything in it.
func (s *Server) handleDeleteMovieCopy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TmdbID       int    `json:"tmdbId"`
		Version      int    `json:"version"`
		RootFolderID int    `json:"rootFolderId"`
		RelativePath string `json:"relativePath"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	ctx := r.Context()
	refuse := func(err error) {
		applog.Warnf("LibraryImport", "not deleting a copy of tmdbId %s: %v", strconv.Itoa(body.TmdbID), err)
		writeError(w, http.StatusBadRequest, "That folder cannot be deleted safely, so nothing was deleted.")
	}

	var path string
	var entry *models.MovieLibraryEntry
	if body.Version > 0 {
		// A library copy.
		versions, err := db.ListMovieVersions(ctx, s.DB, body.TmdbID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
			return
		}
		for i := range versions {
			if versions[i].Version == body.Version {
				entry = &versions[i]
			}
		}
		if entry == nil {
			writeError(w, http.StatusNotFound, "Movie not found.")
			return
		}
		if path, err = s.ownMovieDir(ctx, *entry); err != nil {
			refuse(err)
			return
		}
	} else {
		var ok bool
		if path, ok = s.importableFolder(r, body.RootFolderID, body.RelativePath); !ok {
			refuse(errors.New("not an unmapped folder"))
			return
		}
	}
	if err := s.deletableFolder(ctx, path); err != nil {
		refuse(err)
		return
	}

	applog.Infof("LibraryImport", "Deleting the folder %s and its files", path)
	if err := os.RemoveAll(path); err != nil {
		applog.Warnf("LibraryImport", "Deleting %s failed: %v", path, err)
		writeError(w, http.StatusInternalServerError, "Unable to delete the folder.")
		return
	}
	if entry != nil {
		var err error
		if entry.Version > 1 {
			err = db.RemoveMovieFromLibrary(ctx, s.DB, entry.ID)
		} else if entry.HasFile {
			err = db.MarkMovieFileMissing(ctx, s.DB, entry.ID)
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Deleted, but unable to update the movie.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
