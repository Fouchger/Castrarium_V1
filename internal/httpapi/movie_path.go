// The Path of Radarr's Edit Movie: what it may be, browsing for it and moving
// the folder there.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Validation/Paths/{RootFolderValidator,MoviePathValidation,
// MovieAncestorValidator}.cs, src/NzbDrone.Core/Movies/MoveMovieService.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// moviePathProblem is why a movie's path cannot be set to path, or "". others
// are the other movies' folders.
func moviePathProblem(path string, roots, others []string) (root, problem string) {
	if !filepath.IsAbs(path) {
		return "", "Invalid Path"
	}
	for _, r := range roots {
		r = filepath.Clean(r)
		if r == path {
			return "", fmt.Sprintf("Path '%s' is already configured as a root folder", path)
		}
		// The innermost root folder holding it.
		if within(r, path) && len(r) > len(root) {
			root = r
		}
	}
	for _, other := range others {
		other = filepath.Clean(other)
		if other == path {
			return "", fmt.Sprintf("Path '%s' is already configured for an existing movie", path)
		}
		if within(path, other) {
			return "", fmt.Sprintf("Path '%s' is an ancestor of an existing movie", path)
		}
	}
	if root == "" {
		return "", "The path must be inside a folder from Settings > Folders."
	}
	return root, ""
}

// newMoviePath validates a movie's new path and returns the root folder it
// is in.
func (s *Server) newMoviePath(ctx context.Context, movieID int, path string) (string, string) {
	folders, err := db.ListRootFolders(ctx, s.DB)
	if err != nil {
		return "", "Unable to retrieve the root folders."
	}
	movies, err := db.ListMovieLibrary(ctx, s.DB)
	if err != nil {
		return "", "Unable to retrieve the movie library."
	}
	var roots, others []string
	for _, f := range folders {
		roots = append(roots, f.Path)
	}
	for _, m := range movies {
		if m.ID != movieID {
			others = append(others, movieDir(m))
		}
	}
	root, problem := moviePathProblem(path, roots, others)
	shows, err := db.ListSeriesLibrary(ctx, s.DB)
	if err != nil {
		return "", "Unable to retrieve the series library."
	}
	for _, show := range shows {
		if dir := seriesDir(show); problem == "" && (within(dir, path) || within(path, dir)) {
			problem = fmt.Sprintf("Path '%s' is shared with the series %q", path, show.Title)
		}
	}
	// Keep the root folder as it was written in Settings.
	for _, f := range roots {
		if filepath.Clean(f) == root {
			root = f
		}
	}
	return root, problem
}

var renameFolder = os.Rename

// moveMovieFolder moves a movie's folder to to. across reports that to is on
// another drive, so the folder has to be copied there instead.
func (s *Server) moveMovieFolder(ctx context.Context, movie models.MovieLibraryEntry, to string) (across bool, err error) {
	from := movieDir(movie)
	if _, err := os.Stat(from); err != nil {
		return false, nil // nothing on disk to move
	}
	if _, err := s.ownMovieDir(ctx, movie); err != nil {
		return false, fmt.Errorf("%s is not this movie's own folder", from)
	}
	if _, err := os.Lstat(to); err == nil {
		return false, fmt.Errorf("%s already exists", to)
	}
	if within(from, to) {
		return false, fmt.Errorf("%s is inside %s", to, from)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return false, err
	}
	err = renameFolder(from, to)
	if errors.Is(err, syscall.EXDEV) {
		return true, nil
	}
	return false, err
}

// transferFolder copies from to to, which must not exist, and removes from
// once every file is there. A failure leaves from as it was.
func transferFolder(from, to string) (err error) {
	if err := os.Mkdir(to, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if cleanup := os.RemoveAll(to); cleanup != nil {
				applog.Warnf("Movies", "removing the partial copy %s: %v", to, cleanup)
			}
		}
	}()
	err = filepath.WalkDir(from, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(from, path)
		if err != nil || relative == "." {
			return err
		}
		target := filepath.Join(to, relative)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.Mkdir(target, info.Mode().Perm()|0o700)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case !d.Type().IsRegular():
			return fmt.Errorf("%s is not a file", path)
		}
		return copyWhole(path, target, info)
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(from)
}

func copyWhole(from, to string, info fs.FileInfo) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	n, err := io.Copy(out, in)
	if err != nil {
		return err
	}
	if n != info.Size() {
		return fmt.Errorf("%s was only partly copied", from)
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}

// moveMovieCommand is Radarr's MoveMovie command, for a move to another
// drive. movie still has its old path.
func (s *Server) moveMovieCommand(movie models.MovieLibraryEntry, to string) int {
	from := movieDir(movie)
	return runMovieCommand("MoveMovie", []int{movie.ID}, func(ctx context.Context, progress func(string)) (string, error) {
		progress(fmt.Sprintf("Moving %s from '%s' to '%s'", movie.Title, from, to))
		failed := fmt.Errorf("Unable to move movie from '%s' to '%s'. Try moving files manually", from, to)
		if err := transferFolder(from, to); err != nil {
			applog.Warnf("Movies", "moving %q: %v", movie.Title, err)
			// The new folder is left only when the old one could not be
			// removed; the movie is then there.
			if !isDir(to) {
				return "", failed
			}
		}
		root, problem := s.newMoviePath(ctx, movie.ID, to)
		if problem != "" {
			return "", errors.New(problem)
		}
		if err := db.SetMovieLocation(ctx, s.DB, movie.ID, root, to); err != nil {
			applog.Warnf("Movies", "recording the new path of %q: %v", movie.Title, err)
			return "", fmt.Errorf("%s was moved to %s, but the new path could not be saved", movie.Title, to)
		}
		return fmt.Sprintf("%s moved successfully to %s", movie.Title, to), nil
	})
}

var errOutsideMovieFolders = errors.New("Only folders inside your movie folders (Settings > Folders) can be browsed.")

// listMovieFolders lists the subfolders of a folder in one of roots; "" and
// "/" list the roots themselves.
func listMovieFolders(roots []string, path string) (browseFilesystemResponse, error) {
	if path == "" || filepath.Clean(path) == "/" {
		resp := browseFilesystemResponse{Path: "/", Directories: []string{}}
		for _, r := range roots {
			if isDir(r) {
				resp.Directories = append(resp.Directories, filepath.Clean(r))
			}
		}
		sort.Strings(resp.Directories)
		return resp, nil
	}
	path = filepath.Clean(path)
	resp := browseFilesystemResponse{Path: path, Directories: []string{}}
	// Neither the path nor what it links to may leave the root folders.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return resp, errHostNotDirectory
	}
	root := ""
	for _, r := range roots {
		target, err := filepath.EvalSymlinks(r)
		if err == nil && within(r, path) && within(target, resolved) {
			root = filepath.Clean(r)
		}
	}
	if root == "" {
		return resp, errOutsideMovieFolders
	}
	entries, err := os.ReadDir(resolved)
	if err != nil {
		return resp, errHostNotDirectory
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			resp.Directories = append(resp.Directories, e.Name())
		}
	}
	sort.Strings(resp.Directories)
	parent := filepath.Dir(path)
	if slices.ContainsFunc(roots, func(r string) bool { return filepath.Clean(r) == path }) {
		parent = "/"
	}
	resp.Parent = &parent
	return resp, nil
}

// handleBrowseMovieFolders is the ?root=movies mode of the folder browser.
func (s *Server) handleBrowseMovieFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := db.ListRootFolders(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the root folders.")
		return
	}
	var roots []string
	for _, f := range folders {
		if f.MediaType != "tv" {
			roots = append(roots, f.Path)
		}
	}
	resp, err := listMovieFolders(roots, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
