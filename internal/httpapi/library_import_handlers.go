// Ported from Radarr's Library Import (GPL-3.0),
// https://github.com/Radarr/Radarr:
// src/Radarr.Api.V3/RootFolders/RootFolderController.cs,
// src/Radarr.Api.V3/Movies/MovieImportController.cs and
// src/NzbDrone.Core/Movies/AddMovieService.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// folderTitlePattern matches the "Title (Year)" folder convention, used by
// the series Library Import.
var folderTitlePattern = regexp.MustCompile(`^(.+?)\s*\((\d{4})\)\s*$`)

var videoExtensions = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".mov": true, ".ts": true, ".wmv": true,
}

// guessFolderQuality looks one level into folder for a video file and
// parses a quality label from its name.
func guessFolderQuality(folder string) string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return models.QualityUnknown
	}
	for _, entry := range entries {
		if !entry.IsDir() && videoExtensions[strings.ToLower(filepath.Ext(entry.Name()))] {
			return models.ParseQuality(entry.Name())
		}
	}
	return models.QualityUnknown
}

type libraryImportFolder struct {
	models.RootFolder
	UnmappedFolders []unmappedFolder `json:"unmappedFolders"`
}

// movieRootFolders returns the Settings > Folders entries of type Movies.
func (s *Server) movieRootFolders(r *http.Request) ([]models.RootFolder, error) {
	all, err := db.ListRootFolders(r.Context(), s.DB)
	if err != nil {
		return nil, err
	}
	out := []models.RootFolder{}
	for _, f := range all {
		if f.MediaType == "movie" {
			out = append(out, f)
		}
	}
	return out, nil
}

// handleListLibraryImportFolders implements GET
// /api/v1/libraryimport/folders: every movie folder with its free space and
// the subfolders not yet in the library.
func (s *Server) handleListLibraryImportFolders(w http.ResponseWriter, r *http.Request) {
	roots, err := s.movieRootFolders(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	mapped, err := db.ListMovieFolderPaths(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
		return
	}
	out := make([]libraryImportFolder, 0, len(roots))
	for _, root := range roots {
		folder := libraryImportFolder{RootFolder: root, UnmappedFolders: []unmappedFolder{}}
		folder.Accessible, folder.FreeSpaceBytes = statRootFolder(root.Path)
		if folder.Accessible {
			if unmapped, err := listUnmappedFolders(root.Path, mapped); err != nil {
				applog.Warnf("LibraryImport", "Unable to list unmapped folders in %s: %v", root.Path, err)
			} else {
				folder.UnmappedFolders = unmapped
			}
		}
		out = append(out, folder)
	}
	writeJSON(w, http.StatusOK, out)
}

type movieLookupResult struct {
	TmdbID     int    `json:"tmdbId"`
	Title      string `json:"title"`
	Year       int    `json:"year,omitempty"`
	Studio     string `json:"studio,omitempty"`
	PosterPath string `json:"posterPath,omitempty"`
	IsExisting bool   `json:"isExisting"`
}

func releaseYear(date string) int {
	if len(date) < 4 {
		return 0
	}
	year, _ := strconv.Atoi(date[:4])
	return year
}

// lookupMovies resolves a term the way Radarr's SearchForNewMovie does: an
// id in the term is looked up directly, otherwise title and year are
// searched.
func lookupMovies(term string) ([]movieLookupResult, error) {
	q := parseMovieTerm(term)
	if q.ImdbID != "" {
		id, _, err := tmdb.FindByExternalID(q.ImdbID, "imdb_id")
		if err != nil || id == 0 {
			return []movieLookupResult{}, err
		}
		q.TmdbID = id
	}
	if q.TmdbID > 0 {
		details, err := tmdb.GetMovieDetails(q.TmdbID)
		if err != nil {
			return nil, err
		}
		return []movieLookupResult{withStudio(movieLookupResult{
			TmdbID: details.ID, Title: details.Title, Year: releaseYear(details.ReleaseDate), PosterPath: details.PosterPath,
		})}, nil
	}
	if q.Title == "" {
		return []movieLookupResult{}, nil
	}
	page, err := tmdb.SearchMovies(q.Title, q.Year)
	if err == nil && len(page.Results) == 0 && q.Year > 0 {
		page, err = tmdb.SearchMovies(q.Title, 0)
	}
	if err != nil {
		return nil, err
	}
	out := make([]movieLookupResult, 0, len(page.Results))
	for _, res := range page.Results {
		out = append(out, movieLookupResult{TmdbID: res.ID, Title: res.Title, Year: releaseYear(res.ReleaseDate), PosterPath: res.PosterPath})
	}
	if len(out) > 0 {
		out[0] = withStudio(out[0])
	}
	return out, nil
}

// withStudio fills in the studio label from the movie's details, if TMDB
// has one.
func withStudio(m movieLookupResult) movieLookupResult {
	if details, err := tmdb.GetMovieDetails(m.TmdbID); err == nil && len(details.ProductionCompanies) > 0 {
		m.Studio = details.ProductionCompanies[0].Name
	}
	return m
}

// handleLookupLibraryImport implements GET
// /api/v1/libraryimport/lookup?term=.
func (s *Server) handleLookupLibraryImport(w http.ResponseWriter, r *http.Request) {
	results, err := lookupMovies(r.URL.Query().Get("term"))
	if err != nil {
		applog.Warnf("LibraryImport", "Movie lookup failed: %v", err)
		writeError(w, http.StatusBadGateway, "Search failed. Please try again later.")
		return
	}
	for i := range results {
		if _, err := db.GetMovieLibraryEntryByTmdbID(r.Context(), s.DB, results[i].TmdbID); err == nil {
			results[i].IsExisting = true
		} else if !errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
			return
		}
	}
	writeJSON(w, http.StatusOK, results)
}

type libraryImportItem struct {
	RootFolderID        int    `json:"rootFolderId"`
	RelativePath        string `json:"relativePath"`
	TmdbID              int    `json:"tmdbId"`
	QualityProfileID    int    `json:"qualityProfileId"`
	Monitored           bool   `json:"monitored"`
	MonitorCollection   bool   `json:"monitorCollection"`
	MinimumAvailability string `json:"minimumAvailability"`
}

type libraryImportBody struct {
	Items []libraryImportItem `json:"items"`
}

type libraryImportResult struct {
	RootFolderID int    `json:"rootFolderId"`
	RelativePath string `json:"relativePath"`
	Imported     bool   `json:"imported"`
	Error        string `json:"error,omitempty"`
}

var minimumAvailabilities = map[string]bool{"announced": true, "inCinemas": true, "released": true}

// validRelativePath reports whether name is a direct child of a root folder.
func validRelativePath(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name
}

// handleRunLibraryImport implements POST /api/v1/libraryimport: adds each
// confirmed folder to the library and, if it holds a video file, marks the
// movie as downloaded. Nothing on disk is moved or renamed.
func (s *Server) handleRunLibraryImport(w http.ResponseWriter, r *http.Request) {
	var body libraryImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	roots, err := s.movieRootFolders(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	pathByID := make(map[int]string, len(roots))
	for _, f := range roots {
		pathByID[f.ID] = f.Path
	}

	results := make([]libraryImportResult, 0, len(body.Items))
	for _, item := range body.Items {
		result := libraryImportResult{RootFolderID: item.RootFolderID, RelativePath: item.RelativePath}
		if msg := s.importMovieFolder(r, pathByID[item.RootFolderID], item); msg != "" {
			result.Error = msg
		} else {
			result.Imported = true
		}
		results = append(results, result)
	}
	writeJSON(w, http.StatusOK, results)
}

// importMovieFolder imports one folder, returning why it couldn't or "".
func (s *Server) importMovieFolder(r *http.Request, rootPath string, item libraryImportItem) string {
	if rootPath == "" {
		return "Unknown movie folder."
	}
	if !validRelativePath(item.RelativePath) || !minimumAvailabilities[item.MinimumAvailability] {
		return "Invalid request."
	}
	path := filepath.Join(rootPath, item.RelativePath)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return "That folder no longer exists."
	}
	details, err := tmdb.GetMovieDetails(item.TmdbID)
	if err != nil {
		return "TMDB lookup failed."
	}
	entry, err := db.AddMovieToLibrary(r.Context(), s.DB, item.TmdbID, details.Title, releaseYear(details.ReleaseDate), details.PosterPath, item.QualityProfileID, rootPath)
	if errors.Is(err, db.ErrAlreadyInLibrary) {
		return "This movie is already in the library."
	}
	if err != nil {
		applog.Warnf("LibraryImport", "Adding tmdbId %d failed: %v", item.TmdbID, err)
		return "Unable to add to the library."
	}
	if err := db.SetMovieImportOptions(r.Context(), s.DB, entry.ID, path, item.Monitored, item.MinimumAvailability); err != nil {
		applog.Warnf("LibraryImport", "Saving import options for tmdbId %d failed: %v", item.TmdbID, err)
		return "Added, but its import options could not be saved."
	}
	if err := db.RemoveImportExclusion(r.Context(), s.DB, item.TmdbID); err != nil {
		applog.Warnf("LibraryImport", "Removing the exclusion of tmdbId %d failed: %v", item.TmdbID, err)
	}
	if err := db.SetMovieMetadata(r.Context(), s.DB, entry.ID, movieMetadata(details)); err != nil {
		applog.Warnf("LibraryImport", "Saving metadata for tmdbId %d failed: %v", item.TmdbID, err)
	}
	if item.MonitorCollection && details.Collection != nil {
		if err := s.monitorCollection(r.Context(), models.MovieCollection{
			TmdbID: details.Collection.ID, QualityProfileID: item.QualityProfileID,
			RootFolder: rootPath, MinimumAvailability: item.MinimumAvailability,
		}); err != nil {
			applog.Warnf("LibraryImport", "Monitoring collection %d failed: %v", details.Collection.ID, err)
			return "Added, but its collection could not be monitored."
		}
	}
	file := findMovieFile(path)
	if file == "" {
		return ""
	}
	if err := db.MarkMovieImported(r.Context(), s.DB, entry.ID, models.ParseQuality(filepath.Base(file))); err != nil {
		applog.Warnf("LibraryImport", "MarkMovieImported for tmdbId %d failed: %v", item.TmdbID, err)
		return "Added, but it could not be marked as downloaded."
	}
	if err := setMovieFileSize(r.Context(), s.DB, entry.ID, file); err != nil {
		applog.Warnf("LibraryImport", "Recording the file size of tmdbId %d failed: %v", item.TmdbID, err)
	}
	plexsync.CompleteAndNotify(r.Context(), s.DB, "movie", item.TmdbID, false)
	return ""
}
