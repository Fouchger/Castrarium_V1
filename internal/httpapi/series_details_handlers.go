package httpapi

// The back end of Sonarr's series page (issue #475): the series and its
// episodes, season and episode monitoring, deleting episode files, history and
// importing season packs. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

type seriesDetails struct {
	models.SeriesIndexItem
	Overview     string `json:"overview"`
	BackdropPath string `json:"backdropPath,omitempty"`
	ImdbID       string `json:"imdbId,omitempty"`
	TvdbID       int    `json:"tvdbId,omitempty"`
	FirstAired   string `json:"firstAired,omitempty"`
}

// handleGetSeries implements GET /api/v1/series/{id}. What only the page
// shows is read from TMDB, and left empty if TMDB cannot be reached.
func (s *Server) handleGetSeries(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id); err == nil {
		s.reconcileSeriesFiles(r.Context(), series)
	}
	items, err := db.ListSeriesIndex(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the series.")
		return
	}
	for _, item := range items {
		if item.ID != id {
			continue
		}
		item.Path = seriesDir(item.SeriesLibraryEntry)
		out := seriesDetails{SeriesIndexItem: item}
		if d, err := tmdb.GetTvDetails(item.TmdbID); err == nil {
			out.Overview, out.BackdropPath, out.ImdbID, out.TvdbID, out.FirstAired =
				d.Overview, d.BackdropPath, d.ImdbID, d.TvdbID, d.FirstAirDate
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeError(w, http.StatusNotFound, "Series not found.")
}

func (s *Server) handleListSeriesEpisodes(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id); err == nil {
		s.reconcileSeriesFiles(r.Context(), series)
	}
	episodes, err := db.ListSeriesEpisodes(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve episodes.")
		return
	}
	writeJSON(w, http.StatusOK, episodes)
}

func (s *Server) handleSetSeasonMonitored(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	season, seasonErr := strconv.Atoi(chi.URLParam(r, "season"))
	var body struct {
		Monitored bool `json:"monitored"`
	}
	if err != nil || seasonErr != nil || json.NewDecoder(r.Body).Decode(&body) != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if err := db.SetSeasonMonitored(r.Context(), s.DB, id, season, body.Monitored); err != nil {
		writeError(w, http.StatusNotFound, "Season not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetEpisodesMonitored(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EpisodeIDs []int `json:"episodeIds"`
		Monitored  bool  `json:"monitored"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.EpisodeIDs) == 0 {
		writeError(w, http.StatusBadRequest, "A valid episodeIds is required.")
		return
	}
	if err := db.SetEpisodesMonitored(r.Context(), s.DB, body.EpisodeIDs, body.Monitored); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update monitoring.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteEpisodeFiles implements DELETE /api/v1/series/{id}/episodefiles:
// removes the files of the chosen episodes from disk.
func (s *Server) handleDeleteEpisodeFiles(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	var body struct {
		EpisodeIDs []int `json:"episodeIds"`
	}
	if err != nil || json.NewDecoder(r.Body).Decode(&body) != nil || len(body.EpisodeIDs) == 0 {
		writeError(w, http.StatusBadRequest, "A valid episodeIds is required.")
		return
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}
	episodes, err := db.ListSeriesEpisodes(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve episodes.")
		return
	}
	wanted := map[int]bool{}
	for _, id := range body.EpisodeIDs {
		wanted[id] = true
	}
	deleted := map[string]bool{}
	defer func() {
		s.deletedEpisodeFiles(r.Context(), series, episodes, func(path string) bool { return deleted[path] })
	}()
	for _, e := range episodes {
		if !wanted[e.ID] || e.Path == "" || deleted[e.Path] {
			continue
		}
		if !s.insideRootFolder(r.Context(), e.Path) {
			writeError(w, http.StatusBadRequest, "The file is not inside a folder from Settings > Folders.")
			return
		}
		if err := mediamanage.Current().Delete(e.Path); err != nil {
			applog.Warnf("Series", "deleting %s: %v", e.Path, err)
			writeError(w, http.StatusInternalServerError, "Unable to delete the file.")
			return
		}
		deleted[e.Path] = true
	}
	s.scanSeries(r.Context(), series)
	mediamanage.Current().RemoveEmptyFolders(seriesDir(series), true)
	w.WriteHeader(http.StatusNoContent)
}

// handleSeriesHistory implements GET /api/v1/series/{id}/history, optionally
// ?season= or ?episodeId=.
func (s *Server) handleSeriesHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	episodeID, _ := strconv.Atoi(r.URL.Query().Get("episodeId"))
	history, err := db.ListSeriesHistory(r.Context(), s.DB, id, queryInt(r, "season"), episodeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve history.")
		return
	}
	writeJSON(w, http.StatusOK, history)
}

// queryInt reads an optional number from the query string.
func queryInt(r *http.Request, name string) *int {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return nil
	}
	return &n
}

// replaceable reports whether a pack may replace the file of episode: one below
// the cutoff, or one of unknown quality if the pack was picked by hand.
func replaceable(episode models.Episode, byHand bool) bool {
	if !models.QualityKnown(episode.FileQuality) {
		return byHand
	}
	return episode.Profile.CutoffUnmet(episode.FileQuality)
}

// alreadyImported reports whether the library file at path is source, linked
// or copied there.
func alreadyImported(path, source string) bool {
	if path == "" {
		return false
	}
	held, err := os.Stat(path)
	if err != nil {
		return false
	}
	wanted, err := os.Stat(source)
	return err == nil && (os.SameFile(held, wanted) || held.Size() == wanted.Size())
}

// importSeasonPack imports the episodes in a finished download that is a
// folder, which a season pack is. handled is false for anything else, leaving
// it to the single-file import; failed means it was not imported, and refused
// that it never will be automatically, for a file of unknown quality.
func (s *Server) importSeasonPack(ctx context.Context, series models.SeriesLibraryEntry, contentPath, quality, release string, byHand bool) (handled, failed, refused bool) {
	info, err := os.Stat(contentPath)
	if err != nil || !info.IsDir() {
		return false, false, false
	}
	files, err := seriesVideoFiles(contentPath)
	if err != nil {
		return false, false, false
	}
	type match struct {
		file   string
		season int
		number int
	}
	var matches []match
	for _, file := range files {
		season, numbers, ok := episodeNumbers(filepath.Base(file))
		if ok {
			matches = append(matches, match{file, season, numbers[0]})
		}
	}
	if len(matches) == 0 {
		return false, false, false
	}
	listed, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		applog.Warnf("Series", "listing the episodes of %d: %v", series.ID, err)
		return true, true, false
	}
	paths := map[int]string{}
	for _, e := range listed {
		paths[e.ID] = e.Path
	}
	// inPlace: a file of this pack is already in the library, from an
	// earlier run which did not get as far as recategorizing the torrent.
	imported, inPlace := false, false
	for _, m := range matches {
		episode, err := db.FindEpisode(ctx, s.DB, series.ID, m.season, m.number)
		if err != nil {
			continue
		}
		if alreadyImported(paths[episode.ID], m.file) {
			inPlace = true
			continue
		}
		if episode.HasFile && !replaceable(episode, byHand) {
			refused = refused || !byHand && !models.QualityKnown(episode.FileQuality)
			continue
		}
		// Each file of a pack is named after itself, not the pack.
		scene := strings.TrimSuffix(filepath.Base(m.file), filepath.Ext(m.file))
		if _, err := s.importEpisode(ctx, series, episode.ID, m.file, quality, scene, byHand); err != nil {
			applog.Warnf("Series", "importing %s: %v", m.file, err)
			// Refused for good: retrying would only import the rest again.
			if errors.Is(err, errFileHoldsOtherEpisodes) || errors.Is(err, errUnknownQualityFile) {
				refused = refused || errors.Is(err, errUnknownQualityFile)
				continue
			}
			failed = true
			continue
		}
		if err := db.MarkEpisodeImported(ctx, s.DB, episode.ID, quality); err != nil {
			applog.Warnf("Series", "marking episode %d imported: %v", episode.ID, err)
			failed = true
			continue
		}
		imported = true
	}
	if imported {
		s.scanSeries(ctx, series)
	}
	errored := failed
	// A pack of which nothing was taken has not been imported.
	if !imported && !inPlace {
		failed = true
	}
	// Refused for good only if that alone is why nothing was taken.
	refused = refused && !imported && !inPlace && !errored
	return true, failed, refused
}
