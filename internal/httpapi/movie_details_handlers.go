package httpapi

// The back end of Radarr's movie page (issue #477): the movie, its files and
// its history. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

type movieDetails struct {
	models.MovieIndexItem
	BackdropPath        string                  `json:"backdropPath,omitempty"`
	CollectionMonitored bool                    `json:"collectionMonitored"`
	AlternativeTitles   []tmdb.AlternativeTitle `json:"alternativeTitles"`
	Cast                []tmdb.Cast             `json:"cast"`
	Crew                []tmdb.Crew             `json:"crew"`
}

// handleGetMovie implements GET /api/v1/movies/{id}. What only the page shows
// is read from TMDB, and left empty if TMDB cannot be reached.
func (s *Server) handleGetMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	items, err := s.movieIndex(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie.")
		return
	}
	i := slices.IndexFunc(items, func(m models.MovieIndexItem) bool { return m.ID == id })
	if i < 0 {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	out := movieDetails{
		MovieIndexItem:    items[i],
		AlternativeTitles: []tmdb.AlternativeTitle{}, Cast: []tmdb.Cast{}, Crew: []tmdb.Crew{},
	}
	if d, err := tmdb.GetMovieDetails(out.TmdbID); err == nil {
		out.BackdropPath = d.BackdropPath
		out.AlternativeTitles = append(out.AlternativeTitles, d.AlternativeTitles...)
		out.Cast = append(out.Cast, d.Cast...)
		out.Crew = append(out.Crew, d.Crew...)
	}
	if out.Collection != nil {
		collections, err := db.ListMovieCollections(r.Context(), s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve collections.")
			return
		}
		for _, c := range collections {
			if c.TmdbID == out.Collection.TmdbID {
				out.CollectionMonitored = c.Monitored
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type movieFile struct {
	// RelativePath is inside the movie's folder, with forward slashes.
	RelativePath string    `json:"relativePath"`
	Size         int64     `json:"size"`
	Modified     time.Time `json:"modified"`
	// Type is "movie" for a movie file, else the kind of extra file as Radarr
	// names it: "subtitle", "metadata" or "other".
	Type    string `json:"type"`
	Quality string `json:"quality,omitempty"`
}

var subtitleExtensions = map[string]bool{
	".srt": true, ".ass": true, ".ssa": true, ".sub": true, ".idx": true, ".vtt": true, ".smi": true,
}

var metadataExtensions = map[string]bool{
	".nfo": true, ".xml": true, ".jpg": true, ".jpeg": true, ".png": true, ".tbn": true,
}

// listMovieFiles lists everything in a movie's folder. A folder that is not
// there lists nothing.
func listMovieFiles(dir string) []movieFile {
	files := []movieFile{}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		f := movieFile{RelativePath: filepath.ToSlash(rel), Size: info.Size(), Modified: info.ModTime(), Type: "other"}
		ext := strings.ToLower(filepath.Ext(path))
		switch {
		case videoExtensions[ext] && !excludedSubFolders.MatchString(f.RelativePath) && !excludedExtraFiles.MatchString(d.Name()):
			f.Type, f.Quality = "movie", models.ParseQuality(d.Name())
		case subtitleExtensions[ext]:
			f.Type = "subtitle"
		case metadataExtensions[ext]:
			f.Type = "metadata"
		}
		files = append(files, f)
		return nil
	})
	return files
}

// handleListMovieFiles implements GET /api/v1/movies/{id}/files. A folder
// that is not the movie's alone lists nothing, so that no other movie's files
// are shown or deleted as this one's.
func (s *Server) handleListMovieFiles(w http.ResponseWriter, r *http.Request) {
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
	dir, err := s.ownMovieDir(r.Context(), movie)
	if err != nil {
		writeJSON(w, http.StatusOK, []movieFile{})
		return
	}
	files := listMovieFiles(dir)
	// The quality recorded when the file was imported says more than its name.
	if main := findMovieFile(dir); main != "" && movie.FileQuality != "" {
		for i := range files {
			if filepath.Join(dir, filepath.FromSlash(files[i].RelativePath)) == main {
				files[i].Quality = movie.FileQuality
			}
		}
	}
	writeJSON(w, http.StatusOK, files)
}

// handleDeleteMovieFile implements DELETE /api/v1/movies/{id}/files: removes
// the chosen movie files from disk.
func (s *Server) handleDeleteMovieFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	var body struct {
		Paths []string `json:"paths"`
	}
	if err != nil || json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Paths) == 0 {
		writeError(w, http.StatusBadRequest, "A valid paths is required.")
		return
	}
	ctx := r.Context()
	movie, err := db.GetMovieLibraryEntry(ctx, s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	dir, err := s.ownMovieDir(ctx, movie)
	if err != nil {
		applog.Warnf("Movies", "deleting files of %q: %v", movie.Title, err)
		writeError(w, http.StatusBadRequest, "This movie's folder is not its own, so nothing was deleted.")
		return
	}
	// Only a path the listing itself offers is removed.
	known := map[string]bool{}
	for _, f := range listMovieFiles(dir) {
		if f.Type == "movie" {
			known[f.RelativePath] = true
		}
	}
	for _, p := range body.Paths {
		if !known[p] {
			writeError(w, http.StatusBadRequest, "That is not a movie file in this movie's folder.")
			return
		}
	}
	main := findMovieFile(dir)
	for _, p := range body.Paths {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil && !os.IsNotExist(err) {
			applog.Warnf("Movies", "deleting %s: %v", p, err)
			writeError(w, http.StatusInternalServerError, "Unable to delete the file.")
			return
		}
	}
	left := findMovieFile(dir)
	if left == "" {
		err = db.MarkMovieFileMissing(ctx, s.DB, id)
	} else if err = setMovieFileSize(ctx, s.DB, id, left); err == nil && left != main {
		// Another file is now the movie's, so its quality is what counts.
		err = db.MarkMovieImported(ctx, s.DB, id, models.ParseQuality(filepath.Base(left)))
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Deleted, but unable to update the movie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleMovieHistory implements GET /api/v1/movies/{id}/history.
func (s *Server) handleMovieHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	history, err := db.ListMovieHistory(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve history.")
		return
	}
	writeJSON(w, http.StatusOK, history)
}
