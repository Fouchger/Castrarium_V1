// Add Series. The options and what applies them are ported from Sonarr
// (GPL-3.0), commit f8e9c8e: src/NzbDrone.Core/Tv/AddSeriesService.cs and
// frontend/src/Utilities/Series/getNewSeries.ts. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type addSeriesBody struct {
	TmdbID           int    `json:"tmdbId"`
	QualityProfileID int    `json:"qualityProfileId"`
	RootFolder       string `json:"rootFolder"`
	Monitor          string `json:"monitor"`
	SeriesType       string `json:"seriesType"`
	SeasonFolder     *bool  `json:"seasonFolder"`
	Tags             []int  `json:"tags"`
	SearchForMissing bool   `json:"searchForMissingEpisodes"`
	SearchForCutoff  bool   `json:"searchForCutoffUnmetEpisodes"`
}

// applyDefaults fills in what the caller left out, and refuses what is not a
// choice. A series without a root folder goes to a series one (#630).
func (b *addSeriesBody) applyDefaults(ctx context.Context, pool *pgxpool.Pool) error {
	if b.Monitor == "" {
		b.Monitor = "all"
	}
	if !db.ValidEpisodeMonitor(b.Monitor) {
		return errors.New("Invalid monitor.")
	}
	if b.SeriesType == "" {
		b.SeriesType = "standard"
	}
	if !slices.Contains([]string{"standard", "daily", "anime"}, b.SeriesType) {
		return errors.New("Invalid seriesType.")
	}
	var err error
	if b.RootFolder == "" {
		b.RootFolder, err = defaultRootFolder(ctx, pool, "tv")
	} else {
		b.RootFolder, err = resolveRootFolder(ctx, pool, b.RootFolder)
	}
	if err != nil {
		return errors.New("Invalid rootFolder. Add one under Settings > Root Folders first.")
	}
	return nil
}

// handleAddSeries implements POST /api/v1/series: adds a title to the
// library by TMDB id, monitored by default. Looks up the title/year/poster
// from TMDB itself rather than trusting the request body, same reasoning
// as handleAddMovie (movies_handlers.go). Falls back to the default
// quality profile if the caller didn't pick one.
func (s *Server) handleAddSeries(w http.ResponseWriter, r *http.Request) {
	var body addSeriesBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.TmdbID == 0 {
		writeError(w, http.StatusBadRequest, "A valid tmdbId is required.")
		return
	}

	if err := body.applyDefaults(r.Context(), s.DB); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	details, err := tmdb.GetTvDetails(body.TmdbID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Unable to look up that series on TMDB.")
		return
	}

	year := 0
	if len(details.FirstAirDate) >= 4 {
		if y, err := strconv.Atoi(details.FirstAirDate[:4]); err == nil {
			year = y
		}
	}

	qualityProfileID, err := resolveQualityProfileID(r.Context(), s.DB, body.QualityProfileID, models.MediaSeries)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid qualityProfileId.")
		return
	}

	candidate := newSeries(body.TmdbID, year, details, body.RootFolder)
	if err := s.checkNewSeriesFolder(r.Context(), candidate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	entry, err := db.AddSeriesToLibrary(r.Context(), s.DB, body.TmdbID, details.Name, year, details.PosterPath, qualityProfileID, body.RootFolder)
	if err != nil {
		if errors.Is(err, db.ErrSeriesAlreadyInLibrary) {
			writeError(w, http.StatusConflict, "This series is already in the library.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to add this series.")
		return
	}
	// The series is added now, so a dropped request must not leave it half set
	// up, with every episode monitored.
	ctx := context.WithoutCancel(r.Context())
	entry, err = db.GetSeriesLibraryEntry(ctx, s.DB, entry.ID)
	if err == nil {
		// Sonarr monitors the series whatever is chosen for its episodes.
		entry.SeriesType, entry.Monitored = body.SeriesType, true
		if body.SeasonFolder != nil {
			entry.SeasonFolder = *body.SeasonFolder
		}
		err = db.UpdateSeries(ctx, s.DB, entry)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "The series was added, but its options could not be saved.")
		return
	}
	setSeriesExternalIDs(ctx, s.DB, &entry, details.TvdbID, details.ImdbID, true)
	if mediamanage.Current().CreateEmptySeriesFolders {
		createEmptyFolder(entry.RootFolder, seriesDir(entry))
	}
	syncSeriesEpisodes(ctx, s.DB, entry.ID, body.TmdbID, details)
	s.applyAddOptions(ctx, entry, body)
	publishSeriesAdded(ctx, s.DB, entry)
	writeJSON(w, http.StatusOK, entry)
}

// newSeries is a series as it will be once added: its folder name may use any of this.
func newSeries(tmdbID, year int, details tmdb.TvDetails, root string) models.SeriesLibraryEntry {
	return models.SeriesLibraryEntry{TmdbID: tmdbID, TvdbID: details.TvdbID, ImdbID: details.ImdbID,
		Title: details.Name, Year: year, PosterPath: details.PosterPath, RootFolder: root}
}

// checkNewSeriesFolder refuses a new series whose folder another title uses.
// One already in the library is left for the add to report as such.
func (s *Server) checkNewSeriesFolder(ctx context.Context, series models.SeriesLibraryEntry) error {
	if _, err := db.GetSeriesLibraryEntryByTmdbID(ctx, s.DB, series.TmdbID); err == nil {
		return nil
	}
	return s.checkSeriesPath(ctx, 0, seriesDir(series))
}

// applyAddOptions applies the choices which need the episodes to exist, in
// Sonarr's order: files already there, monitoring, then the searches.
func (s *Server) applyAddOptions(ctx context.Context, series models.SeriesLibraryEntry, body addSeriesBody) {
	if len(body.Tags) > 0 {
		if err := db.ApplySeriesTags(ctx, s.DB, series.ID, body.Tags, "replace"); err != nil {
			applog.Warnf("Series", "tagging series %d: %v", series.ID, err)
		}
	}
	s.scanSeries(ctx, series)
	if err := db.ApplyEpisodeMonitor(ctx, s.DB, series.ID, body.Monitor); err != nil {
		applog.Warnf("Series", "monitoring the episodes of %d: %v", series.ID, err)
		return // a search now could grab what was not asked for
	}
	if s.Queue == nil {
		return
	}
	var wanted []models.Episode
	for _, search := range []struct {
		asked bool
		list  func(context.Context, *pgxpool.Pool) ([]models.Episode, error)
	}{{body.SearchForMissing, db.ListMissingEpisodes}, {body.SearchForCutoff, db.ListCutoffUnmetEpisodes}} {
		if !search.asked {
			continue
		}
		episodes, err := search.list(ctx, s.DB)
		if err != nil {
			applog.Warnf("Series", "listing the wanted episodes of %d: %v", series.ID, err)
		}
		wanted = append(wanted, episodes...)
	}
	for _, episode := range wanted {
		if episode.SeriesID != series.ID {
			continue
		}
		if err := autosearch.EnqueueUserEpisodeSearch(s.Queue, episode.ID); err != nil {
			applog.Warnf("Series", "queueing search for episode %d: %v", episode.ID, err)
		}
	}
}

// syncSeriesEpisodes populates season/episode rows (see
// 0020_series_episodes.sql) for a newly added series from TMDB's own
// season/episode list -- this is what lets Wanted/Missing and Calendar
// (issue #251) work without a separate "scan episodes" step. Runs
// synchronously on add (no background job queue dependency for this
// phase; a show with many seasons means a correspondingly slower add
// request, same tradeoff movie_library's own TMDB lookups already
// accept). Best-effort per season: one season's TMDB lookup failing
// doesn't fail the add or block the rest. A TVDB numbered series reads
// TVDB instead (see syncTVDBEpisodes).
func syncSeriesEpisodes(ctx context.Context, pool *pgxpool.Pool, seriesID, tmdbID int, details tmdb.TvDetails) {
	if err := db.SetSeriesRuntime(ctx, pool, seriesID, details.EpisodeRunTime); err != nil {
		applog.Warnf("Series", "syncSeriesEpisodes: runtime of series %d: %v", seriesID, err)
	}
	numbering, tvdbID, err := db.SeriesNumbering(ctx, pool, seriesID)
	if err != nil {
		applog.Warnf("Series", "syncSeriesEpisodes: numbering of series %d: %v", seriesID, err)
		return
	}
	// A new series takes the numbering its title page showed (#684).
	if numbering == "tmdb" && metadataProvider(ctx, pool, details.Keywords) == settingsapi.MetadataProviderTvdb {
		used, err := db.UseTVDBNumbering(ctx, pool, seriesID)
		if err != nil {
			applog.Warnf("Series", "syncSeriesEpisodes: numbering of series %d: %v", seriesID, err)
			return
		}
		if used {
			numbering = "tvdb"
		}
	}
	if numbering == "tvdb" {
		syncTVDBEpisodes(ctx, pool, seriesID, tvdbID)
		return
	}
	var seasons []int
	listed := map[int][]int{}
	for _, season := range details.Seasons {
		seasons = append(seasons, season.SeasonNumber)
		seasonID, err := db.AddSeason(ctx, pool, seriesID, season.SeasonNumber)
		if err != nil {
			applog.Warnf("Series", "syncSeriesEpisodes: add season %d for series %d: %v", season.SeasonNumber, seriesID, err)
			continue
		}
		seasonDetails, err := tmdb.GetTvSeasonDetails(tmdbID, season.SeasonNumber)
		if err != nil {
			applog.Warnf("Series", "syncSeriesEpisodes: TMDB season %d lookup for tmdbId %d failed: %v", season.SeasonNumber, tmdbID, err)
			continue
		}
		for _, ep := range seasonDetails.Episodes {
			listed[season.SeasonNumber] = append(listed[season.SeasonNumber], ep.EpisodeNumber)
			if err := db.AddEpisode(ctx, pool, seasonID, ep.EpisodeNumber, ep.Name, ep.AirDate, ep.Overview, ep.Runtime); err != nil {
				applog.Warnf("Series", "syncSeriesEpisodes: add episode S%02dE%02d for series %d: %v", season.SeasonNumber, ep.EpisodeNumber, seriesID, err)
			}
		}
	}
	if err := db.PruneEpisodes(ctx, pool, seriesID, seasons, listed); err != nil {
		applog.Warnf("Series", "syncSeriesEpisodes: removing episodes of series %d: %v", seriesID, err)
	}
}

type setSeriesMonitoredBody struct {
	Monitored bool `json:"monitored"`
}

// handleSetSeriesMonitored implements PUT /api/v1/series/{id}/monitor: the
// library grid's Monitored toggle.
func (s *Server) handleSetSeriesMonitored(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body setSeriesMonitoredBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if err := db.SetSeriesMonitored(r.Context(), s.DB, id, body.Monitored); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update this series.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type setSeriesQualityProfileBody struct {
	QualityProfileID int `json:"qualityProfileId"`
}

// handleSetSeriesQualityProfile implements PUT /api/v1/series/{id}/qualityprofile.
func (s *Server) handleSetSeriesQualityProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body setSeriesQualityProfileBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if _, err := db.GetLibraryQualityProfile(r.Context(), s.DB, body.QualityProfileID, models.MediaSeries); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid qualityProfileId.")
		return
	}
	if err := db.SetSeriesQualityProfile(r.Context(), s.DB, id, body.QualityProfileID); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update this series.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addRequestedSeries returns the library entry for an approved request, adding
// it if it is not there. As in handleAddSeries, a new series is not given a
// folder which another title uses.
func (s *Server) addRequestedSeries(ctx context.Context, series models.SeriesLibraryEntry, qualityProfileID int) (models.SeriesLibraryEntry, bool, error) {
	if err := s.checkNewSeriesFolder(ctx, series); err != nil {
		return models.SeriesLibraryEntry{}, false, err
	}
	entry, err := db.AddSeriesToLibrary(ctx, s.DB, series.TmdbID, series.Title, series.Year, series.PosterPath, qualityProfileID, series.RootFolder)
	if errors.Is(err, db.ErrSeriesAlreadyInLibrary) {
		entry, err = db.GetSeriesLibraryEntryByTmdbID(ctx, s.DB, series.TmdbID)
		return entry, false, err
	}
	return entry, err == nil, err
}

// addApprovedSeriesToLibrary mirrors addApprovedMovieToLibrary
// (movies_handlers.go) for the "tv" media type: approving a series request
// hands it to Castrarium's own series library the same way an approved
// movie request does.
func (s *Server) addApprovedSeriesToLibrary(req models.MediaRequest) {
	if req.MediaType != "tv" || req.Media == nil {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				applog.Errorf("Series", "addApprovedSeriesToLibrary: recovered from panic: %v", r)
			}
		}()

		details, err := tmdb.GetTvDetails(req.Media.TmdbID)
		if err != nil {
			applog.Warnf("Series", "addApprovedSeriesToLibrary: TMDB lookup for %d failed: %v", req.Media.TmdbID, err)
			return
		}
		year := 0
		if len(details.FirstAirDate) >= 4 {
			if y, err := strconv.Atoi(details.FirstAirDate[:4]); err == nil {
				year = y
			}
		}
		qualityProfileID, err := db.DefaultQualityProfileID(context.Background(), s.DB, models.MediaSeries)
		if err != nil {
			applog.Warnf("Series", "addApprovedSeriesToLibrary: no default quality profile: %v", err)
			return
		}
		rootFolder, err := defaultRootFolder(context.Background(), s.DB, "tv")
		if err != nil {
			applog.Warnf("Series", "addApprovedSeriesToLibrary: no root folder registered: %v", err)
			return
		}
		entry, newlyAdded, err := s.addRequestedSeries(context.Background(), newSeries(req.Media.TmdbID, year, details, rootFolder), qualityProfileID)
		if err != nil {
			applog.Warnf("Series", "addApprovedSeriesToLibrary: failed to add tmdbId %d: %v", req.Media.TmdbID, err)
			return
		}
		setSeriesExternalIDs(context.Background(), s.DB, &entry, details.TvdbID, details.ImdbID, newlyAdded)
		syncSeriesEpisodes(context.Background(), s.DB, entry.ID, req.Media.TmdbID, details)
		if newlyAdded {
			publishSeriesAdded(context.Background(), s.DB, entry)
		}
		if err := db.MonitorRequestedSeasons(context.Background(), s.DB, entry.ID, req.Seasons, newlyAdded); err != nil {
			applog.Warnf("Series", "addApprovedSeriesToLibrary: monitoring requested seasons of %q: %v", entry.Title, err)
		}
		// Already on disk: the request is fulfilled straight away.
		plexsync.CompleteAndNotify(context.Background(), s.DB, "tv", req.Media.TmdbID, false)

		// Enqueue an immediate search for the requested seasons' missing
		// episodes, rather than leaving them for the next hourly "Series
		// Auto Search" scan (see issue #15) -- only the seasons this
		// request actually asked for, not the whole show.
		if s.Queue == nil {
			return
		}
		episodes, err := db.ListMissingEpisodesForSeasons(context.Background(), s.DB, entry.ID, req.Seasons)
		if err != nil {
			applog.Warnf("Series", "addApprovedSeriesToLibrary: listing missing episodes for %q: %v", entry.Title, err)
			return
		}
		for _, ep := range episodes {
			if err := autosearch.EnqueueEpisode(s.Queue, ep.ID); err != nil {
				applog.Warnf("Series", "addApprovedSeriesToLibrary: enqueueing search for %s S%02dE%02d: %v", entry.Title, ep.SeasonNumber, ep.EpisodeNumber, err)
			}
		}
	}()
}

// RefreshMonitoredSeries re-reads TMDB for every series, so metadata stays
// current and newly announced episodes and seasons show up.
func RefreshMonitoredSeries(ctx context.Context, pool *pgxpool.Pool) {
	all, err := db.ListSeriesLibrary(ctx, pool)
	if err != nil {
		applog.Warnf("Series", "refresh: listing series: %v", err)
		return
	}
	for _, series := range all {
		if ctx.Err() != nil {
			return
		}
		if err := refreshSeries(ctx, pool, series); err != nil {
			applog.Warnf("Series", "refresh: %q: %v", series.Title, err)
		}
		if mediamanage.Current().RescanAfterRefresh == "always" {
			(&Server{DB: pool}).scanSeries(ctx, series)
		}
	}
}
