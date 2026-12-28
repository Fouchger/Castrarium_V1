package httpapi

// The back end of Radarr's movie page (issue #477): the movie, its files and
// its history. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

import (
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/mediamanage"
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
		case mediamanage.IsVideo(d.Name()) && !excludedSubFolders.MatchString(f.RelativePath) && !excludedExtraFiles.MatchString(d.Name()):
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
	if main := mainMovieFile(r.Context(), s.DB, movie, dir); main != "" && movie.FileQuality != "" {
		for i := range files {
			if filepath.Join(dir, filepath.FromSlash(files[i].RelativePath)) == main {
				files[i].Quality = movie.FileQuality
			}
		}
	}
	writeJSON(w, http.StatusOK, files)
}

// movieHistoryItem is one row of the movie's History, Radarr's
// HistoryResource.
type movieHistoryItem struct {
	models.DownloadHistoryEntry
	Languages           []models.Language `json:"languages"`
	IndexerFlags        []string          `json:"indexerFlags"`
	QualityCutoffNotMet bool              `json:"qualityCutoffNotMet"`
}

// handleMovieHistory implements GET /api/v1/movies/{id}/history.
func (s *Server) handleMovieHistory(w http.ResponseWriter, r *http.Request) {
	movie, ok := s.movieForFiles(w, r)
	if !ok {
		return
	}
	history, err := db.ListMovieHistory(r.Context(), s.DB, movie.ID)
	var original string
	if err == nil {
		original, err = db.MovieOriginalLanguage(r.Context(), s.DB, movie.ID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve history.")
		return
	}
	out := make([]movieHistoryItem, len(history))
	for i, h := range history {
		languages := h.Data.LanguageIDs
		if len(languages) == 0 {
			languages = models.FileLanguages(models.ReleaseTags(h.SourceTitle, movie.Title), original)
		}
		out[i] = movieHistoryItem{
			DownloadHistoryEntry: h,
			Languages:            models.LanguagesByID(languages),
			IndexerFlags:         flagNames(h.Data.IndexerFlags),
			QualityCutoffNotMet:  movie.Profile.CutoffUnmet(h.Quality),
		}
	}
	writeJSON(w, http.StatusOK, out)
}
