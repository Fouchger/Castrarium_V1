// Ported from Sonarr's Library Import (GPL-3.0),
// https://github.com/Sonarr/Sonarr (commit f8e9c8e):
// src/NzbDrone.Core/RootFolders/RootFolderService.cs (GetUnmappedFolders),
// src/NzbDrone.Core/Tv/AddSeriesService.cs and
// src/Sonarr.Api.V3/Series/SeriesImportController.cs.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

var (
	seriesImdbIDPattern = regexp.MustCompile(`(?i)\btt\d{7,8}\b`)
	seriesDbIDPattern   = regexp.MustCompile(`(?i)\b(tmdb|tvdb)(?:id)?[-_=: ]*(\d+)\b`)
	seriesYearPattern   = regexp.MustCompile(`[([]((?:19|20)\d{2})[)\]]\s*$`)
	seriesTagPattern    = regexp.MustCompile(`[([{](?:(?i:tt)\d+|(?i:tmdb|tvdb|imdb)[^)\]}]*)[)\]}]`)
)

// seriesLookupTerm is what a folder name or typed search term asks for.
type seriesLookupTerm struct {
	Title    string
	Year     int
	Source   string // "imdb_id", "tvdb_id", "tmdb" or "" for a title search
	ExternID string
}

// parseSeriesTerm reads an IMDb, TVDB or TMDB id, or a title and year. An id
// wins over the title.
func parseSeriesTerm(term string) seriesLookupTerm {
	if id := seriesImdbIDPattern.FindString(term); id != "" {
		return seriesLookupTerm{Source: "imdb_id", ExternID: strings.ToLower(id)}
	}
	if m := seriesDbIDPattern.FindStringSubmatch(term); m != nil {
		source := "tmdb"
		if strings.EqualFold(m[1], "tvdb") {
			source = "tvdb_id"
		}
		return seriesLookupTerm{Source: source, ExternID: m[2]}
	}
	title := strings.TrimSpace(seriesTagPattern.ReplaceAllString(term, ""))
	var out seriesLookupTerm
	if m := seriesYearPattern.FindStringSubmatchIndex(title); m != nil && m[0] > 0 {
		out.Year, _ = strconv.Atoi(title[m[2]:m[3]])
		title = title[:m[0]]
	}
	out.Title = strings.Join(strings.Fields(strings.NewReplacer(".", " ", "_", " ").Replace(title)), " ")
	return out
}

// ignoredSeriesFolders are Sonarr's RootFolderService.SpecialFolders.
var ignoredSeriesFolders = map[string]bool{
	"$recycle.bin": true, "system volume information": true, "recycler": true,
	"lost+found": true, ".appledb": true, ".appledesktop": true,
	".appledouble": true, "@eadir": true, ".grab": true,
}

type seriesUnmappedFolder struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
}

// listUnmappedSeriesFolders returns root's subfolders that no library series
// lives in, sorted by name.
func listUnmappedSeriesFolders(root string, mapped map[string]bool) ([]seriesUnmappedFolder, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := []seriesUnmappedFolder{}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(root, name)
		if !entry.IsDir() || ignoredSeriesFolders[strings.ToLower(name)] || mapped[path] {
			continue
		}
		out = append(out, seriesUnmappedFolder{Name: name, Path: path, RelativePath: name})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// seriesDir is the folder a library series lives in: the one it was imported
// from, else the one Castrarium's own naming gives it.
func seriesDir(s models.SeriesLibraryEntry) string {
	if s.FolderPath != "" {
		return s.FolderPath
	}
	return mediaimport.SeriesDir(s.RootFolder, namingSeries(s))
}

// seriesRootFolders returns the Settings > Folders entries of type Series.
func (s *Server) seriesRootFolders(ctx context.Context) ([]models.RootFolder, error) {
	all, err := db.ListRootFolders(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	out := []models.RootFolder{}
	for _, f := range all {
		if f.MediaType == "tv" {
			out = append(out, f)
		}
	}
	return out, nil
}

type seriesImportFolder struct {
	models.RootFolder
	UnmappedFolders []seriesUnmappedFolder `json:"unmappedFolders"`
}

// handleListSeriesImportFolders implements GET
// /api/v1/libraryimport/series/folders: every series folder with its free
// space and the subfolders not yet in the library.
func (s *Server) handleListSeriesImportFolders(w http.ResponseWriter, r *http.Request) {
	roots, err := s.seriesRootFolders(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	library, err := db.ListSeriesLibrary(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the series library.")
		return
	}
	mapped := map[string]bool{}
	for _, series := range library {
		mapped[seriesDir(series)] = true
	}
	out := make([]seriesImportFolder, 0, len(roots))
	for _, root := range roots {
		folder := seriesImportFolder{RootFolder: root, UnmappedFolders: []seriesUnmappedFolder{}}
		folder.Accessible, folder.FreeSpaceBytes = statRootFolder(root.Path)
		if folder.Accessible {
			if unmapped, err := listUnmappedSeriesFolders(root.Path, mapped); err != nil {
				applog.Warnf("LibraryImport", "Unable to list unmapped folders in %s: %v", root.Path, err)
			} else {
				folder.UnmappedFolders = unmapped
			}
		}
		out = append(out, folder)
	}
	writeJSON(w, http.StatusOK, out)
}

type seriesLookupResult struct {
	TmdbID     int    `json:"tmdbId"`
	Title      string `json:"title"`
	Year       int    `json:"year,omitempty"`
	Network    string `json:"network,omitempty"`
	PosterPath string `json:"posterPath,omitempty"`
	IsExisting bool   `json:"isExisting"`
}

func firstAirYear(date string) int {
	if len(date) < 4 {
		return 0
	}
	year, _ := strconv.Atoi(date[:4])
	return year
}

func seriesResult(d tmdb.TvDetails) seriesLookupResult {
	out := seriesLookupResult{TmdbID: d.ID, Title: d.Name, Year: firstAirYear(d.FirstAirDate), PosterPath: d.PosterPath}
	if len(d.Networks) > 0 {
		out.Network = d.Networks[0].Name
	}
	return out
}

// lookupSeries resolves a term as Sonarr's series lookup does: an id is
// looked up directly, otherwise title and year are searched.
func lookupSeries(term, language string) ([]seriesLookupResult, error) {
	q := parseSeriesTerm(term)
	if q.Source != "" {
		id := 0
		var err error
		if q.Source == "tmdb" {
			id, err = strconv.Atoi(q.ExternID)
		} else {
			_, id, err = tmdb.FindByExternalID(q.ExternID, q.Source)
		}
		if err != nil || id == 0 {
			return []seriesLookupResult{}, err
		}
		details, err := tmdb.GetTvDetails(id)
		if err != nil {
			return nil, err
		}
		return []seriesLookupResult{seriesResult(details)}, nil
	}
	if q.Title == "" {
		return []seriesLookupResult{}, nil
	}
	page, err := tmdb.SearchTV(q.Title, q.Year, language)
	if err == nil && len(page.Results) == 0 && q.Year > 0 {
		page, err = tmdb.SearchTV(q.Title, 0, language)
	}
	if err != nil {
		return nil, err
	}
	out := make([]seriesLookupResult, 0, len(page.Results))
	for _, res := range page.Results {
		out = append(out, seriesLookupResult{TmdbID: res.ID, Title: res.Name, Year: firstAirYear(res.FirstAirDate), PosterPath: res.PosterPath})
	}
	// Only the best match gets its network filled in: one request per row.
	if len(out) > 0 {
		if details, err := tmdb.GetTvDetails(out[0].TmdbID); err == nil && len(details.Networks) > 0 {
			out[0].Network = details.Networks[0].Name
		}
	}
	return out, nil
}

// handleLookupSeriesImport implements GET
// /api/v1/libraryimport/series/lookup?term=&language=.
func (s *Server) handleLookupSeriesImport(w http.ResponseWriter, r *http.Request) {
	results, err := lookupSeries(r.URL.Query().Get("term"), r.URL.Query().Get("language"))
	if err != nil {
		applog.Warnf("LibraryImport", "Series lookup failed: %v", err)
		writeError(w, http.StatusBadGateway, "Search failed. Please try again later.")
		return
	}
	for i := range results {
		if _, err := db.GetSeriesLibraryEntryByTmdbID(r.Context(), s.DB, results[i].TmdbID); err == nil {
			results[i].IsExisting = true
		} else if !errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve the series library.")
			return
		}
	}
	writeJSON(w, http.StatusOK, results)
}

type seriesImportItem struct {
	RootFolderID     int    `json:"rootFolderId"`
	RelativePath     string `json:"relativePath"`
	TmdbID           int    `json:"tmdbId"`
	QualityProfileID int    `json:"qualityProfileId"`
	Monitor          string `json:"monitor"`
	SeriesType       string `json:"seriesType"`
	SeasonFolder     bool   `json:"seasonFolder"`
	Language         string `json:"language"`
}

type seriesImportBody struct {
	Items []seriesImportItem `json:"items"`
}

type seriesImportResult struct {
	RootFolderID int    `json:"rootFolderId"`
	RelativePath string `json:"relativePath"`
	Imported     bool   `json:"imported"`
	Error        string `json:"error,omitempty"`
}

var (
	seriesTypes     = map[string]bool{"standard": true, "daily": true, "anime": true}
	languagePattern = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)
)

type addedSeries struct {
	id      int
	details tmdb.TvDetails
	monitor string
}

// handleRunSeriesLibraryImport implements POST /api/v1/libraryimport/series:
// adds each confirmed folder to the library. Like Sonarr, episodes are then
// fetched, monitored and scanned from disk in the background. Nothing on
// disk is moved or renamed.
func (s *Server) handleRunSeriesLibraryImport(w http.ResponseWriter, r *http.Request) {
	var body seriesImportBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	roots, err := s.seriesRootFolders(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	pathByID := make(map[int]string, len(roots))
	for _, f := range roots {
		pathByID[f.ID] = f.Path
	}

	results := make([]seriesImportResult, 0, len(body.Items))
	var added []addedSeries
	for _, item := range body.Items {
		result := seriesImportResult{RootFolderID: item.RootFolderID, RelativePath: item.RelativePath}
		series, msg := s.importSeriesFolder(r.Context(), pathByID[item.RootFolderID], item)
		if msg != "" {
			result.Error = msg
		} else {
			result.Imported = true
			added = append(added, series)
		}
		results = append(results, result)
	}

	if len(added) > 0 {
		go s.finishSeriesImport(context.Background(), added)
	}
	writeJSON(w, http.StatusOK, results)
}

// importSeriesFolder adds one folder's series, returning why it couldn't or "".
func (s *Server) importSeriesFolder(ctx context.Context, rootPath string, item seriesImportItem) (addedSeries, string) {
	var none addedSeries
	if rootPath == "" {
		return none, "Unknown series folder."
	}
	name := item.RelativePath
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name ||
		!db.ValidEpisodeMonitor(item.Monitor) || !seriesTypes[item.SeriesType] || !languagePattern.MatchString(item.Language) {
		return none, "Invalid request."
	}
	if _, err := db.GetLibraryQualityProfile(ctx, s.DB, item.QualityProfileID, models.MediaSeries); err != nil {
		return none, "Invalid quality profile."
	}
	path := filepath.Join(rootPath, name)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return none, "That folder no longer exists."
	}
	if err := s.checkSeriesPath(ctx, 0, path); err != nil {
		return none, "That folder cannot be used: " + err.Error()
	}
	details, err := tmdb.GetTvDetails(item.TmdbID)
	if err != nil {
		return none, "TMDB lookup failed."
	}
	entry, err := db.AddSeriesToLibrary(ctx, s.DB, item.TmdbID, details.Name, firstAirYear(details.FirstAirDate), details.PosterPath, item.QualityProfileID, rootPath)
	if errors.Is(err, db.ErrSeriesAlreadyInLibrary) {
		return none, "This series is already in the library."
	}
	if err != nil {
		applog.Warnf("LibraryImport", "Adding tmdbId %d failed: %v", item.TmdbID, err)
		return none, "Unable to add to the library."
	}
	if err := db.SetSeriesImportOptions(ctx, s.DB, entry.ID, path, item.SeriesType, item.SeasonFolder, item.Language, item.Monitor != "none"); err != nil {
		applog.Warnf("LibraryImport", "Saving import options for tmdbId %d failed: %v", item.TmdbID, err)
		return none, "Added, but its import options could not be saved."
	}
	entry.FolderPath, entry.SeriesType = path, item.SeriesType
	setSeriesExternalIDs(ctx, s.DB, &entry, details.TvdbID, details.ImdbID, true)
	publishSeriesAdded(ctx, s.DB, entry)
	return addedSeries{id: entry.ID, details: details, monitor: item.Monitor}, ""
}

// finishSeriesImport fetches each new series' episodes, finds their files on
// disk and then applies Monitor, which can depend on which have one.
func (s *Server) finishSeriesImport(ctx context.Context, added []addedSeries) {
	for _, a := range added {
		syncSeriesEpisodes(ctx, s.DB, a.id, a.details.ID, a.details)
		series, err := db.GetSeriesLibraryEntry(ctx, s.DB, a.id)
		if err != nil {
			applog.Warnf("LibraryImport", "Looking up series %d: %v", a.id, err)
			continue
		}
		s.scanSeries(ctx, series)
		if err := db.ApplyEpisodeMonitor(ctx, s.DB, a.id, a.monitor); err != nil {
			applog.Warnf("LibraryImport", "Applying monitoring to series %d: %v", a.id, err)
		}
	}
}
