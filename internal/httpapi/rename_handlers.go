package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
)

// handleRenameEpisode implements POST
// /api/v1/series/episodes/{id}/rename (#392): RenameMovie's per-episode
// counterpart.
func (s *Server) handleRenameEpisode(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	episode, err := db.GetEpisodeByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Episode not found.")
		return
	}
	if !episode.HasFile {
		writeError(w, http.StatusBadRequest, "This episode has no file to rename.")
		return
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, episode.SeriesID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}

	plan, err := s.episodeRenames(r.Context(), series, nil, episode.ID)
	if err == nil {
		_, err = s.renameEpisodeFiles(r.Context(), series, plan)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to rename the file.")
		return
	}

	writeJSON(w, http.StatusOK, struct {
		Path string `json:"path"`
	}{Path: renamedPath(plan)})
}

// handleRenameSeries implements POST /api/v1/series/{id}/rename (#392): a
// series has no single file of its own, so this renames every episode it
// already has a file for, in one action.
func (s *Server) handleRenameSeries(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}
	plan, err := s.episodeRenames(r.Context(), series, queryInt(r, "season"), 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to list this series' episodes.")
		return
	}
	renamed, err := s.renameEpisodeFiles(r.Context(), series, plan)
	if err != nil {
		applog.Warnf("Series", "handleRenameSeries: %v", err)
	}
	s.scanSeries(r.Context(), series)

	writeJSON(w, http.StatusOK, struct {
		Renamed int `json:"renamed"`
		Total   int `json:"total"`
	}{Renamed: renamed, Total: len(plan)})
}

// renamedPath is where the one file of a plan went, "" if there was nothing
// to rename.
func renamedPath(plan []episodeRename) string {
	if len(plan) == 0 {
		return ""
	}
	return plan[0].renamed
}
