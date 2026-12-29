package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tvdb"
)

type renumberEpisode struct {
	Title      string `json:"title"`
	Season     int    `json:"season"`
	Episode    int    `json:"episode"`
	NewSeason  int    `json:"newSeason"`
	NewEpisode int    `json:"newEpisode"`
	// Removed is set on an unmatched episode which the refresh after renumbering removes.
	Removed bool `json:"removed,omitempty"`
}

// renumberPlan is what renumbering a series to TVDB's numbers would do (#800).
type renumberPlan struct {
	// Changes are the episodes which get another number.
	Changes []renumberEpisode `json:"changes"`
	// Unmapped are the episodes TVDB has no single counterpart for. They keep their numbers.
	Unmapped []renumberEpisode `json:"unmapped"`
	// Blockers say why the series cannot be renumbered now.
	Blockers []string `json:"blockers"`
	// Downloads counts the episodes with a download not yet imported. The user may give up on them to renumber.
	Downloads int `json:"downloads"`

	mapping []db.EpisodeNumbering
}

var errCannotRenumber = errors.New("cannot renumber")

// planRenumber scans the series, so that its files are recorded, and works out the renumbering.
func (s *Server) planRenumber(ctx context.Context, series models.SeriesLibraryEntry) (renumberPlan, error) {
	plan := renumberPlan{Changes: []renumberEpisode{}, Unmapped: []renumberEpisode{}, Blockers: []string{}}
	switch {
	case series.Numbering == "tvdb":
		return plan, fmt.Errorf("%w: it is already numbered by TheTVDB", errCannotRenumber)
	case series.TvdbID == 0:
		return plan, fmt.Errorf("%w: it has no TheTVDB id. Refresh it first", errCannotRenumber)
	}
	remote, err := tvdbEpisodes(series.TvdbID)
	if err != nil || len(remote) == 0 {
		applog.Warnf("Series", "renumbering %s: reading TheTVDB: %v", series.Title, err)
		return plan, fmt.Errorf("%w: TheTVDB's episode list could not be read", errCannotRenumber)
	}
	s.scanSeries(ctx, series)
	rows, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		return plan, err
	}

	library := make([]tvdb.LibraryEpisode, len(rows))
	unrecorded := 0
	for i, e := range rows {
		library[i] = tvdb.LibraryEpisode{ID: e.ID, Season: e.SeasonNumber, Number: e.EpisodeNumber, Title: e.Title, AirDate: e.AirDate}
		if e.HasFile && e.Path == "" {
			unrecorded++
		}
	}
	// A file without a recorded path is still found by the numbers in its name, also to delete it.
	if unrecorded > 0 {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("Episodes with a file whose path is not recorded: %d. Make its folder available and run Refresh & Scan.", unrecorded))
	}
	if plan.Downloads, err = db.CountPendingEpisodeGrabs(ctx, s.DB, series.ID); err != nil {
		return plan, err
	}

	match := tvdb.Match(library, remote)
	listed := map[[2]int]bool{}
	for _, e := range remote {
		listed[[2]int{e.SeasonNumber, e.EpisodeNumber}] = true
	}
	for _, e := range rows {
		to, ok := match.Episodes[e.ID]
		if !ok {
			continue
		}
		plan.mapping = append(plan.mapping, db.EpisodeNumbering{EpisodeID: e.ID, Season: to.SeasonNumber, Number: to.EpisodeNumber,
			Absolute: to.AbsoluteNumber, TvdbID: to.ID, Title: to.Name, AirDate: to.AirDate})
		if to.SeasonNumber != e.SeasonNumber || to.EpisodeNumber != e.EpisodeNumber {
			plan.Changes = append(plan.Changes, renumberEpisode{Title: e.Title, Season: e.SeasonNumber, Episode: e.EpisodeNumber,
				NewSeason: to.SeasonNumber, NewEpisode: to.EpisodeNumber})
		}
	}
	hasFile := map[int]bool{}
	for _, e := range rows {
		hasFile[e.ID] = e.HasFile
	}
	for _, e := range match.Unmapped {
		plan.Unmapped = append(plan.Unmapped, renumberEpisode{Title: e.Title, Season: e.Season, Episode: e.Number,
			Removed: !hasFile[e.ID]})
		// The next refresh would write TheTVDB's episode of this number onto the row and its file. A row without a file
		// is simply replaced.
		if hasFile[e.ID] && listed[[2]int{e.Season, e.Number}] {
			plan.Blockers = append(plan.Blockers, fmt.Sprintf("S%02dE%02d %q matches nothing, and TheTVDB has another episode at that number. Move its file out of the series folder, or delete it, and run Refresh & Scan.", e.Season, e.Number, e.Title))
		}
	}
	return plan, nil
}

// renumberTarget reads the series of a renumber request, answering it when there is none.
func (s *Server) renumberTarget(w http.ResponseWriter, r *http.Request) (models.SeriesLibraryEntry, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return models.SeriesLibraryEntry{}, false
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return series, false
	}
	return series, true
}

func writeRenumberError(w http.ResponseWriter, err error) {
	if errors.Is(err, errCannotRenumber) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	applog.Warnf("Series", "renumbering: %v", err)
	writeError(w, http.StatusInternalServerError, "Unable to renumber this series.")
}

// handlePreviewRenumber implements GET /api/v1/series/{id}/renumber.
func (s *Server) handlePreviewRenumber(w http.ResponseWriter, r *http.Request) {
	series, ok := s.renumberTarget(w, r)
	if !ok {
		return
	}
	reconcileSeries.Lock()
	defer reconcileSeries.Unlock()
	plan, err := s.planRenumber(r.Context(), series)
	if err != nil {
		writeRenumberError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleRenumberSeries implements POST /api/v1/series/{id}/renumber.
func (s *Server) handleRenumberSeries(w http.ResponseWriter, r *http.Request) {
	series, ok := s.renumberTarget(w, r)
	if !ok {
		return
	}
	// A dropped request must not stop it between the renumbering and the refresh.
	ctx := context.WithoutCancel(r.Context())
	reconcileSeries.Lock()
	defer reconcileSeries.Unlock()
	plan, err := s.planRenumber(ctx, series)
	if err != nil {
		writeRenumberError(w, err)
		return
	}
	// An import reads a file name against the episode numbers, and can replace files.
	giveUp := r.URL.Query().Get("giveUpDownloads") == "true"
	if plan.Downloads > 0 && !giveUp {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("Downloads not yet imported: %d. Wait for them, or give up on them.", plan.Downloads))
	}
	if len(plan.Blockers) == 0 && len(plan.mapping) == 0 {
		plan.Blockers = append(plan.Blockers, "No episode could be matched with TheTVDB.")
	}
	if len(plan.Blockers) > 0 {
		writeJSON(w, http.StatusConflict, plan)
		return
	}
	// Requests made while TheTVDB was the provider already hold its season numbers.
	convertRequests := true
	if details, err := tvDetails(series.TmdbID); err == nil {
		convertRequests = metadataProvider(ctx, s.DB, details.Keywords) != settingsapi.MetadataProviderTvdb
	}
	if plan.Downloads > 0 {
		if err := db.GiveUpEpisodeGrabs(ctx, s.DB, series.ID); err != nil {
			writeRenumberError(w, err)
			return
		}
	}
	blocked, err := db.RenumberSeries(ctx, s.DB, series.ID, plan.mapping, convertRequests)
	if err != nil {
		writeRenumberError(w, err)
		return
	}
	if len(blocked) > 0 {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("Episodes which hold a wanted number: %d.", len(blocked)))
		writeJSON(w, http.StatusConflict, plan)
		return
	}
	syncTVDBEpisodes(ctx, s.DB, series.ID, series.TvdbID)
	writeJSON(w, http.StatusOK, plan)
}
