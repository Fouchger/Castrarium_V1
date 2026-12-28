package httpapi

// The back end of Sonarr's Series index (issue #474): its commands, series
// editor, delete options, rename preview and tags.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// rssSyncJobID is the job "RSS Sync" runs: Castrarium's periodic search for
// wanted episodes.
const rssSyncJobID = "series-auto-search"

func (s *Server) handleListSeriesLibrary(w http.ResponseWriter, r *http.Request) {
	items, err := db.ListSeriesIndex(r.Context(), s.DB)
	if err != nil {
		applog.Warnf("Series", "listing the library: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the series library.")
		return
	}
	for i := range items {
		items[i].Path = seriesDir(items[i].SeriesLibraryEntry)
	}
	writeJSON(w, http.StatusOK, items)
}

// seriesMetadata maps TMDB's details onto what the index shows.
func seriesMetadata(d tmdb.TvDetails) db.SeriesMetadata {
	m := db.SeriesMetadata{
		Title: d.Name, PosterPath: d.PosterPath, Certification: d.Certification,
		OriginalLanguage: d.OriginalLanguage, Rating: d.VoteAverage, Status: "continuing",
	}
	switch d.Status {
	case "Ended", "Canceled":
		m.Status = "ended"
	case "Planned", "In Production", "Pilot":
		if d.FirstAirDate == "" || d.FirstAirDate > time.Now().Format("2006-01-02") {
			m.Status = "upcoming"
		}
	}
	if len(d.Networks) > 0 {
		m.Network = d.Networks[0].Name
	}
	if len(d.ProductionCountries) > 0 {
		m.OriginalCountry = d.ProductionCountries[0].Iso31661
	}
	for _, g := range d.Genres {
		m.Genres = append(m.Genres, g.Name)
	}
	return m
}

// refreshSeries re-reads a series from TMDB.
func refreshSeries(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry) error {
	details, err := tmdb.GetTvDetails(series.TmdbID)
	if err != nil {
		return err
	}
	if err := db.SetSeriesMetadata(ctx, pool, series.ID, seriesMetadata(details)); err != nil {
		return err
	}
	setSeriesExternalIDs(ctx, pool, &series, details.TvdbID, details.ImdbID, false)
	syncSeriesEpisodes(ctx, pool, series.ID, series.TmdbID, details)
	return nil
}

// RefreshUnrefreshedSeries fills in series added before their metadata was
// stored.
func RefreshUnrefreshedSeries(ctx context.Context, pool *pgxpool.Pool) {
	ids, err := db.ListUnrefreshedSeriesIDs(ctx, pool)
	if err != nil {
		applog.Warnf("Series", "listing series to refresh: %v", err)
		return
	}
	for _, id := range ids {
		series, err := db.GetSeriesLibraryEntry(ctx, pool, id)
		if err == nil {
			err = refreshSeries(ctx, pool, series)
		}
		if err != nil {
			applog.Warnf("Series", "refreshing series %d: %v", id, err)
		}
	}
}

// seriesCommands counts the commands in progress, by name.
var seriesCommands = struct {
	sync.Mutex
	running map[string]int
}{running: map[string]int{}}

func runSeriesCommand(name string, run func(context.Context)) {
	seriesCommands.Lock()
	seriesCommands.running[name]++
	seriesCommands.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				applog.Errorf("Series", "%s: recovered from panic: %v", name, r)
			}
			seriesCommands.Lock()
			if seriesCommands.running[name]--; seriesCommands.running[name] <= 0 {
				delete(seriesCommands.running, name)
			}
			seriesCommands.Unlock()
		}()
		run(context.Background())
	}()
}

// handleListSeriesCommands implements GET /api/v1/series/commands, what the
// toolbar spins on.
func (s *Server) handleListSeriesCommands(w http.ResponseWriter, _ *http.Request) {
	seriesCommands.Lock()
	running := []string{}
	for name := range seriesCommands.running {
		running = append(running, name)
	}
	seriesCommands.Unlock()
	if job := jobs.ByID(rssSyncJobID); job != nil && job.Status().Running {
		running = append(running, "RssSync")
	}
	writeJSON(w, http.StatusOK, running)
}

func (s *Server) seriesByIDs(ctx context.Context, ids []int) ([]models.SeriesLibraryEntry, error) {
	out := make([]models.SeriesLibraryEntry, 0, len(ids))
	for _, id := range ids {
		series, err := db.GetSeriesLibraryEntry(ctx, s.DB, id)
		if err != nil {
			return nil, fmt.Errorf("series %d: %w", id, err)
		}
		out = append(out, series)
	}
	return out, nil
}

// handleSeriesCommand implements POST /api/v1/series/commands: Sonarr's
// RefreshSeries, SeriesSearch, RssSync and DeleteSeriesFiles.
func (s *Server) handleSeriesCommand(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string `json:"name"`
		SeriesIDs []int  `json:"seriesIds"`
		// SeasonNumber narrows SeriesSearch to one season.
		SeasonNumber *int `json:"seasonNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if body.Name == "RssSync" {
		job := jobs.ByID(rssSyncJobID)
		if job == nil {
			writeError(w, http.StatusServiceUnavailable, "The search job is not running.")
			return
		}
		job.RunNow()
		w.WriteHeader(http.StatusAccepted)
		return
	}

	library, err := s.seriesByIDs(r.Context(), body.SeriesIDs)
	if err != nil || len(library) == 0 {
		writeError(w, http.StatusBadRequest, "A valid seriesIds is required.")
		return
	}
	switch body.Name {
	case "RefreshSeries":
		runSeriesCommand(body.Name, func(ctx context.Context) {
			for _, series := range library {
				if err := refreshSeries(ctx, s.DB, series); err != nil {
					applog.Warnf("Series", "refreshing %q: %v", series.Title, err)
				}
				if mediamanage.Current().RescanAfterRefresh != "never" {
					s.scanSeries(ctx, series)
				}
			}
		})
	case "SeriesSearch":
		if s.Queue == nil {
			writeError(w, http.StatusServiceUnavailable, "Search is not ready yet.")
			return
		}
		missing, err := db.ListMissingEpisodes(r.Context(), s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to list missing episodes.")
			return
		}
		for _, episode := range missing {
			if !slices.Contains(body.SeriesIDs, episode.SeriesID) ||
				(body.SeasonNumber != nil && *body.SeasonNumber != episode.SeasonNumber) {
				continue
			}
			if err := autosearch.EnqueueUserEpisodeSearch(s.Queue, episode.ID); err != nil {
				applog.Warnf("Series", "queueing search for episode %d: %v", episode.ID, err)
			}
		}
	case "DeleteSeriesFiles":
		if err := s.checkDeletable(r.Context(), library); err != nil {
			writeSeriesDeleteError(w, err, "no files were deleted.")
			return
		}
		runSeriesCommand(body.Name, func(ctx context.Context) {
			for _, series := range library {
				s.deleteEpisodeFiles(ctx, series)
			}
		})
	default:
		writeError(w, http.StatusBadRequest, "Unknown command.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// insideRootFolder reports whether dir is strictly inside a registered root
// folder, the only place Castrarium deletes from.
func (s *Server) insideRootFolder(ctx context.Context, dir string) bool {
	roots, err := db.ListRootFolders(ctx, s.DB)
	if err != nil {
		return false
	}
	for _, root := range roots {
		rel, err := filepath.Rel(filepath.Clean(root.Path), filepath.Clean(dir))
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// deleteEpisodeFiles removes a series' video files, keeping its folder.
func (s *Server) deleteEpisodeFiles(ctx context.Context, series models.SeriesLibraryEntry) {
	dir, err := s.ownSeriesDir(ctx, series)
	if err != nil {
		applog.Warnf("Series", "not deleting files of %q: %v", series.Title, err)
		return
	}
	files, err := seriesVideoFiles(dir)
	if err != nil {
		applog.Warnf("Series", "listing files of %q: %v", series.Title, err)
		return
	}
	before, _ := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	deleted := map[string]bool{}
	for _, file := range files {
		if err := mediamanage.Current().Delete(file); err != nil {
			applog.Warnf("Series", "deleting %s: %v", file, err)
			continue
		}
		deleted[file] = true
	}
	s.deletedEpisodeFiles(ctx, series, before, func(path string) bool { return deleted[path] })
	s.scanSeries(ctx, series)
	mediamanage.Current().RemoveEmptyFolders(dir, true)
}

// deleteSeries removes a series from the library and, if asked, its folder.
func (s *Server) deleteSeries(ctx context.Context, id int, deleteFiles bool) error {
	series, err := db.GetSeriesLibraryEntry(ctx, s.DB, id)
	if err != nil {
		return err
	}
	if deleteFiles {
		dir, err := s.ownSeriesDir(ctx, series)
		if err != nil {
			return err
		}
		if err := mediamanage.Current().Delete(dir); err != nil {
			return err
		}
	}
	media := connectSeries(ctx, s.DB, series)
	if err := db.RemoveSeriesFromLibrary(ctx, s.DB, id); err != nil {
		return err
	}
	publishSeriesDeleted(media, s.DB, deleteFiles)
	return nil
}

// handleRemoveSeries implements DELETE /api/v1/series/{id}?deleteFiles=true.
func (s *Server) handleRemoveSeries(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if err := s.deleteSeries(r.Context(), id, r.URL.Query().Get("deleteFiles") == "true"); err != nil {
		applog.Warnf("Series", "deleting series %d: %v", id, err)
		if errors.Is(err, errSharedSeriesFolder) {
			writeError(w, http.StatusBadRequest, errSharedSeriesFolder.Error()+", so it was not deleted. Untick Delete Series Files to remove it from the library only.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete this series.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteSeriesBulk implements DELETE /api/v1/series/editor.
func (s *Server) handleDeleteSeriesBulk(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SeriesIDs   []int `json:"seriesIds"`
		DeleteFiles bool  `json:"deleteFiles"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.SeriesIDs) == 0 {
		writeError(w, http.StatusBadRequest, "A valid seriesIds is required.")
		return
	}
	// Check every folder first, so that a refusal deletes nothing.
	if body.DeleteFiles {
		library, err := s.seriesByIDs(r.Context(), body.SeriesIDs)
		if err == nil {
			err = s.checkDeletable(r.Context(), library)
		}
		if err != nil {
			applog.Warnf("Series", "deleting series: %v", err)
			writeSeriesDeleteError(w, err, "nothing was deleted. Untick Delete Series Files to remove the series from the library only.")
			return
		}
	}
	for _, id := range body.SeriesIDs {
		if err := s.deleteSeries(r.Context(), id, body.DeleteFiles); err != nil {
			applog.Warnf("Series", "deleting series %d: %v", id, err)
			writeError(w, http.StatusInternalServerError, "Unable to delete every selected series.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

type seriesEditorBody struct {
	SeriesIDs        []int   `json:"seriesIds"`
	Monitored        *bool   `json:"monitored"`
	MonitorNewItems  *string `json:"monitorNewItems"`
	SeasonFolder     *bool   `json:"seasonFolder"`
	QualityProfileID *int    `json:"qualityProfileId"`
	SeriesType       *string `json:"seriesType"`
	Language         *string `json:"language"`
	RootFolder       *string `json:"rootFolderPath"`
	Path             *string `json:"path"`
	MoveFiles        bool    `json:"moveFiles"`
	Tags             []int   `json:"tags"`
	ApplyTags        string  `json:"applyTags"`
}

func (b seriesEditorBody) valid(ctx context.Context, pool *pgxpool.Pool) error {
	if len(b.SeriesIDs) == 0 {
		return fmt.Errorf("A valid seriesIds is required.")
	}
	if b.MonitorNewItems != nil && *b.MonitorNewItems != "all" && *b.MonitorNewItems != "none" {
		return fmt.Errorf("Invalid monitorNewItems.")
	}
	if b.SeriesType != nil && !slices.Contains([]string{"standard", "daily", "anime"}, *b.SeriesType) {
		return fmt.Errorf("Invalid seriesType.")
	}
	if b.ApplyTags != "" && !slices.Contains([]string{"add", "remove", "replace"}, b.ApplyTags) {
		return fmt.Errorf("Invalid applyTags.")
	}
	if b.QualityProfileID != nil {
		if _, err := db.GetLibraryQualityProfile(ctx, pool, *b.QualityProfileID, models.MediaSeries); err != nil {
			return fmt.Errorf("Invalid qualityProfileId.")
		}
	}
	if b.Path != nil && len(b.SeriesIDs) != 1 {
		return fmt.Errorf("A path can only be set on one series.")
	}
	return nil
}

// handleEditSeries implements PUT /api/v1/series/editor, for one series or
// many, as Sonarr's Edit dialogs and Set Tags do.
func (s *Server) handleEditSeries(w http.ResponseWriter, r *http.Request) {
	var body seriesEditorBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	ctx := r.Context()
	if err := body.valid(ctx, s.DB); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	library, err := s.seriesByIDs(ctx, body.SeriesIDs)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}
	for _, series := range library {
		from := seriesDir(series)
		set(&series.Monitored, body.Monitored)
		set(&series.MonitorNewItems, body.MonitorNewItems)
		set(&series.SeasonFolder, body.SeasonFolder)
		set(&series.QualityProfileID, body.QualityProfileID)
		set(&series.SeriesType, body.SeriesType)
		set(&series.Language, body.Language)

		to := from
		if body.RootFolder != nil && *body.RootFolder != series.RootFolder {
			root, err := resolveRootFolder(ctx, s.DB, *body.RootFolder)
			if err != nil || *body.RootFolder == "" {
				writeError(w, http.StatusBadRequest, "Invalid rootFolderPath.")
				return
			}
			series.RootFolder, to = root, filepath.Join(root, filepath.Base(from))
			series.FolderPath = to
		}
		if body.Path != nil && filepath.Clean(*body.Path) != filepath.Clean(from) {
			to = filepath.Clean(*body.Path)
			if !s.insideRootFolder(ctx, to) {
				writeError(w, http.StatusBadRequest, "The path must be inside a folder from Settings > Folders.")
				return
			}
			series.FolderPath = to
		}
		if to != from {
			if err := s.checkSeriesPath(ctx, series.ID, to); err != nil {
				writeError(w, http.StatusBadRequest, "Invalid path: "+err.Error())
				return
			}
		}
		if to != from && body.MoveFiles {
			// Moving a shared folder would take the other titles with it.
			if _, err := os.Stat(from); err == nil {
				roots, others, err := s.otherFolders(ctx, series.ID)
				if err == nil {
					err = deleteConflict(from, roots, others)
				}
				if err != nil {
					writeError(w, http.StatusBadRequest, "Unable to move the series folder: "+err.Error())
					return
				}
			}
			if err := s.moveSeriesFolder(ctx, from, to); err != nil {
				applog.Warnf("Series", "moving %q: %v", series.Title, err)
				writeError(w, http.StatusBadRequest, "Unable to move the series folder: "+err.Error())
				return
			}
		}
		if err := db.UpdateSeries(ctx, s.DB, series); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to update this series.")
			return
		}
		if body.ApplyTags != "" {
			if err := db.ApplySeriesTags(ctx, s.DB, series.ID, body.Tags, body.ApplyTags); err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to update tags.")
				return
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func set[T any](field *T, value *T) {
	if value != nil {
		*field = *value
	}
}

func (s *Server) moveSeriesFolder(ctx context.Context, from, to string) error {
	if _, err := os.Stat(from); err != nil {
		return nil // nothing on disk to move
	}
	if !s.insideRootFolder(ctx, from) {
		return fmt.Errorf("%s is not inside a root folder", from)
	}
	if _, err := os.Stat(to); err == nil {
		return fmt.Errorf("%s already exists", to)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.Rename(from, to)
}

// handleMonitorSeries implements POST /api/v1/series/monitor, Sonarr's
// "Update Monitoring".
func (s *Server) handleMonitorSeries(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SeriesIDs []int  `json:"seriesIds"`
		Monitor   string `json:"monitor"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.SeriesIDs) == 0 || !db.ValidEpisodeMonitor(body.Monitor) {
		writeError(w, http.StatusBadRequest, "A valid seriesIds and monitor are required.")
		return
	}
	for _, id := range body.SeriesIDs {
		if err := db.ApplyEpisodeMonitor(r.Context(), s.DB, id, body.Monitor); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to update monitoring.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

type seriesRename struct {
	SeriesID      int    `json:"seriesId"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	ExistingPath  string `json:"existingPath"`
	NewPath       string `json:"newPath"`
}

// handlePreviewSeriesRename implements GET /api/v1/series/rename?ids=1,2: the
// files Organize would rename.
func (s *Server) handlePreviewSeriesRename(w http.ResponseWriter, r *http.Request) {
	var ids []int
	for _, raw := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id, err := strconv.Atoi(raw); err == nil {
			ids = append(ids, id)
		}
	}
	library, err := s.seriesByIDs(r.Context(), ids)
	if err != nil || len(library) == 0 {
		writeError(w, http.StatusBadRequest, "A valid ids is required.")
		return
	}
	out := []seriesRename{}
	for _, series := range library {
		plan, err := s.episodeRenames(r.Context(), series, queryInt(r, "season"), 0)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to list episodes.")
			return
		}
		for _, p := range plan {
			out = append(out, seriesRename{series.ID, p.episodes[0].SeasonNumber, p.episodes[0].EpisodeNumber, p.existing, p.renamed})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	tags, err := db.ListTags(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve tags.")
		return
	}
	writeJSON(w, http.StatusOK, tags)
}

func (s *Server) handleAddTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Label) == "" {
		writeError(w, http.StatusBadRequest, "A label is required.")
		return
	}
	tag, err := db.AddTag(r.Context(), s.DB, body.Label)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to add the tag.")
		return
	}
	writeJSON(w, http.StatusOK, tag)
}
