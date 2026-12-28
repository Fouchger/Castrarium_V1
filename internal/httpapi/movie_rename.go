// Radarr's Preview Rename and Organize for movies.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MediaFiles/RenameMovieFileService.cs and
// src/Radarr.Api.V3/Movies/RenameMovieController.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
	"github.com/go-chi/chi/v5"
)

type movieRename struct {
	MovieID     int `json:"movieId"`
	MovieFileID int `json:"movieFileId"`
	// Path is the movie's folder, which the other two are relative to.
	Path         string `json:"path"`
	ExistingPath string `json:"existingPath"`
	NewPath      string `json:"newPath"`
}

// renamePreviews are the recorded files whose names are not the canonical
// one.
func renamePreviews(movie models.MovieLibraryEntry, named naming.Movie, files []models.MovieFile) []movieRename {
	dir := movieDir(movie)
	var out []movieRename
	for _, f := range files {
		existing := relativeVideoPath(dir, f)
		renamed := mediaimport.MovieRenamePath(existing, dir, named, movieRecordFile(f))
		if renamed != existing {
			newPath, _ := filepath.Rel(dir, renamed)
			out = append(out, movieRename{movie.ID, f.ID, dir, f.RelativePath, filepath.ToSlash(newPath)})
		}
	}
	return out
}

// handlePreviewMovieRename implements GET /api/v1/movies/rename?ids=1,2: the
// files Organize would rename.
func (s *Server) handlePreviewMovieRename(w http.ResponseWriter, r *http.Request) {
	var ids []int
	for _, raw := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id, err := strconv.Atoi(raw); err == nil {
			ids = append(ids, id)
		}
	}
	library, err := s.moviesByIDs(r.Context(), ids)
	if err != nil || len(library) == 0 {
		writeError(w, http.StatusBadRequest, "A valid ids is required.")
		return
	}
	out := []movieRename{}
	for _, movie := range library {
		files, err := s.movieFileRecords(r.Context(), movie)
		if err != nil {
			applog.Warnf("Movies", "previewing the rename of %q: %v", movie.Title, err)
			writeError(w, http.StatusInternalServerError, "Error loading previews")
			return
		}
		out = append(out, renamePreviews(movie, db.MovieNaming(r.Context(), s.DB, movie), files)...)
	}
	writeJSON(w, http.StatusOK, out)
}

// renameSidecars renames what is named after a video beside it, such as
// "stem.en.srt" and "stem.nfo", as Radarr renames a file's extras. Nothing is
// replaced.
func renameSidecars(video, renamed string) {
	dir := filepath.Dir(video)
	stem := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	newStem := strings.TrimSuffix(filepath.Base(renamed), filepath.Ext(renamed))
	entries, err := os.ReadDir(dir)
	if err != nil {
		applog.Warnf("Movies", "listing the extra files of %s: %v", video, err)
		return
	}
	// Another video's own sidecars stay with it, e.g. "stem.cd2.mkv".
	var others []string
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if videoExtensions[strings.ToLower(ext)] && e.Name() != filepath.Base(renamed) {
			others = append(others, strings.TrimSuffix(e.Name(), ext)+".")
		}
	}
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), stem+".")
		if !ok || e.IsDir() || videoExtensions[strings.ToLower(filepath.Ext(e.Name()))] ||
			slices.ContainsFunc(others, func(o string) bool { return len(o) > len(stem)+1 && strings.HasPrefix(e.Name(), o) }) {
			continue
		}
		from, to := filepath.Join(dir, e.Name()), filepath.Join(filepath.Dir(renamed), newStem+"."+rest)
		if _, err := os.Lstat(to); !os.IsNotExist(err) {
			continue
		}
		if err := os.Rename(from, to); err != nil {
			applog.Warnf("Movies", "renaming %s: %v", from, err)
		}
	}
}

// renameMovieFiles renames the recorded files with the given ids, or all of
// them when ids is nil, keeping their records and History. It returns how
// many were renamed, and what stopped the others.
func (s *Server) renameMovieFiles(ctx context.Context, movie models.MovieLibraryEntry, ids []int) (int, error) {
	dir, err := s.ownMovieDir(ctx, movie)
	if err != nil {
		applog.Warnf("Movies", "renaming the files of %q: %v", movie.Title, err)
		return 0, fmt.Errorf("%w, so nothing was renamed.", errSharedFolder)
	}
	records, err := s.movieFileRecords(ctx, movie)
	if err != nil {
		return 0, err
	}
	renamed := 0
	var failed error
	var files []connect.File
	defer func() {
		if len(files) > 0 {
			publishMovie(ctx, s.DB, movie, connect.Event{Trigger: connect.OnRename, Files: files, Title: "Movie File Renamed", Message: movie.Title})
		}
	}()
	named := db.MovieNaming(ctx, s.DB, movie)
	for i, f := range records {
		if ids != nil && !slices.Contains(ids, f.ID) {
			continue
		}
		existing := relativeVideoPath(dir, f)
		if !within(dir, existing) {
			continue
		}
		newPath := mediaimport.MovieRenamePath(existing, dir, named, movieRecordFile(f))
		if err := mediaimport.Rename(existing, newPath); err != nil {
			applog.Warnf("Movies", "renaming %s: %v", existing, err)
			if errors.Is(err, mediaimport.ErrDestinationExists) {
				err = fmt.Errorf("File not renamed, there is already a file at the destination: %s", newPath)
			} else {
				err = fmt.Errorf("Failed to rename file: %s", existing)
			}
			failed = errors.Join(failed, err)
			continue
		}
		if newPath == existing {
			continue
		}
		renamed++
		file := connectFile(dir, newPath, f.Quality, f.Size)
		file.PreviousPath = existing
		files = append(files, file)
		renameSidecars(existing, newPath)
		// Radarr removes the folders a rename leaves empty.
		for sub := filepath.Dir(existing); sub != dir && within(dir, sub); sub = filepath.Dir(sub) {
			if os.Remove(sub) != nil {
				break
			}
		}
		relative, _ := filepath.Rel(dir, newPath)
		f.RelativePath = filepath.ToSlash(relative)
		if err := db.SetMovieFileOnDisk(ctx, s.DB, f); err != nil {
			failed = errors.Join(failed, fmt.Errorf("Renamed, but unable to record the new name of %s", newPath))
			applog.Warnf("Movies", "recording the new name of %s: %v", newPath, err)
		}
		data := models.HistoryData{SourcePath: existing, Path: newPath, RelativePath: relative}
		data.SourceRelativePath, _ = filepath.Rel(dir, existing)
		if err := db.AddMovieHistory(ctx, s.DB, movie.ID, models.DownloadEventRenamed, relative,
			f.Quality, "", "", data); err != nil {
			applog.Warnf("Movies", "recording history of movie %d: %v", movie.ID, err)
		}
		// The torrent follows the movie's own file.
		if i == 0 {
			if grab, err := db.FindLatestGrab(ctx, s.DB, movie.ID); err == nil {
				relocateTorrentIfGrabbed(ctx, grab.TorrentHash, existing, newPath)
			}
		}
	}
	return renamed, failed
}

// renameFilesCommand is Radarr's RenameFiles command.
func (s *Server) renameFilesCommand(movie models.MovieLibraryEntry, ids []int) int {
	return runMovieCommand("RenameFiles", []int{movie.ID}, func(ctx context.Context, progress func(string)) (string, error) {
		progress(fmt.Sprintf("Renaming %d files for %s", len(ids), movie.Title))
		renamed, err := s.renameMovieFiles(ctx, movie, ids)
		return fmt.Sprintf("%d selected movie files renamed for %s", renamed, movie.Title), err
	})
}

// handleRenameMovie implements POST /api/v1/movies/{id}/rename (#392): every
// file of a movie, as the bulk editor's Organize does.
func (s *Server) handleRenameMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	movie, err := db.GetMovieLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	if !movie.HasFile {
		writeError(w, http.StatusBadRequest, "This movie has no file to rename.")
		return
	}
	renamed, err := s.renameMovieFiles(r.Context(), movie, nil)
	switch {
	case errors.Is(err, errSharedFolder):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil && renamed == 0:
		applog.Warnf("Movies", "renaming movie %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Unable to rename the file.")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Path string `json:"path"`
	}{Path: mainMovieFile(r.Context(), s.DB, movie, movieDir(movie))})
}

// movieFolderName is the folder name the naming pattern gives a movie.
func movieFolderName(named naming.Movie) string {
	return naming.Current().MovieFolder(named)
}

// handleMovieFolderName implements GET /api/v1/movies/{id}/folder, what
// Radarr's Update Movie Path appends to a root folder.
func (s *Server) handleMovieFolderName(w http.ResponseWriter, r *http.Request) {
	if movie, ok := s.movieForFiles(w, r); ok {
		writeJSON(w, http.StatusOK, map[string]string{"folder": movieFolderName(db.MovieNaming(r.Context(), s.DB, movie))})
	}
}
