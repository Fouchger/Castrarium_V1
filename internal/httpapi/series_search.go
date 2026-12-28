// Sonarr's Interactive Search of an episode or a season.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/Sonarr.Api.V3/Indexers/ReleaseController.cs. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

type episodeReleaseResource struct {
	Indexer     string   `json:"indexer"`
	Title       string   `json:"title"`
	InfoURL     string   `json:"infoUrl,omitempty"`
	DownloadURL string   `json:"downloadUrl"`
	PublishDate string   `json:"publishDate,omitempty"`
	Size        int64    `json:"size"`
	Seeders     *int     `json:"seeders,omitempty"`
	Leechers    *int     `json:"leechers,omitempty"`
	Quality     string   `json:"quality"`
	Rejections  []string `json:"rejections"`
	// EpisodeID is what grabbing the release is recorded against.
	EpisodeID int `json:"episodeId"`
}

func episodeReleaseOf(episodeID int, d autosearch.Decision) episodeReleaseResource {
	url := d.Release.MagnetURL
	if url == "" {
		url = d.Release.DownloadURL
	}
	out := episodeReleaseResource{
		Indexer: d.IndexerName, Title: d.Release.Title, InfoURL: d.Release.InfoURL, DownloadURL: url,
		Size: d.Release.Size, Seeders: d.Release.Seeders, Leechers: d.Release.Leechers,
		Quality: d.Quality, Rejections: append([]string{}, d.Rejections...), EpisodeID: episodeID,
	}
	if !d.Release.PublishDate.IsZero() {
		out.PublishDate = d.Release.PublishDate.UTC().Format("2006-01-02T15:04:05Z")
	}
	return out
}

// handleSearchEpisodeReleases implements GET
// /api/v1/series/{id}/releases?season=&episodeId=: a season's releases, or one
// episode's, the preferred first and with why each may not be grabbed unasked.
func (s *Server) handleSearchEpisodeReleases(w http.ResponseWriter, r *http.Request) {
	seriesID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	season, err := strconv.Atoi(r.URL.Query().Get("season"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "season is required.")
		return
	}
	episodes, err := db.ListSeasonEpisodes(r.Context(), s.DB, seriesID, season)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve episodes.")
		return
	}
	searcher := autosearch.EpisodeSearcher{Pool: s.DB, Search: func(ctx context.Context, ix db.Indexer, query string, categories []int) ([]indexers.Release, error) {
		start := time.Now()
		found, err := SearchIndexer(ctx, s.DB, ix, query, categories, indexers.SearchParams{})
		entry := db.IndexerHistoryEntry{
			IndexerID: ix.ID, EventType: models.IndexerHistoryEventQuery, Source: models.IndexerSourceSearch,
			Query: query, Success: err == nil, ElapsedMs: int(time.Since(start).Milliseconds()), Results: len(found),
		}
		if err != nil {
			entry.ErrorMessage = err.Error()
		}
		_ = db.RecordIndexerHistory(ctx, s.DB, entry)
		return found, err
	}}

	releases := []episodeReleaseResource{}
	var failures []autosearch.IndexerFailure
	if raw := r.URL.Query().Get("episodeId"); raw != "" {
		id, _ := strconv.Atoi(raw)
		found := false
		for _, e := range episodes {
			if e.ID != id {
				continue
			}
			found = true
			var decisions []autosearch.Decision
			decisions, failures, err = searcher.Decisions(r.Context(), e, true)
			for _, d := range decisions {
				releases = append(releases, episodeReleaseOf(e.ID, d))
			}
		}
		if !found {
			writeError(w, http.StatusNotFound, "Episode not found.")
			return
		}
	} else {
		var decisions []autosearch.SeasonDecision
		decisions, failures, err = searcher.SeasonDecisions(r.Context(), episodes)
		for _, d := range decisions {
			releases = append(releases, episodeReleaseOf(d.EpisodeID, d.Decision))
		}
	}
	if err != nil {
		applog.Warnf("Series", "searching releases of series %d: %v", seriesID, err)
		writeError(w, http.StatusInternalServerError, "Unable to search the indexers.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"releases": releases, "errors": failures})
}
