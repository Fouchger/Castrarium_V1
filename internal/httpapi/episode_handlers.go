package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

// handleListMissingEpisodes implements GET /api/v1/wanted/episodes/missing,
// the episode-level counterpart to handleListMissingMovies
// (movies_handlers.go) -- see issue #251 for why series needs its own
// Wanted list rather than reusing the movie one.
func (s *Server) handleListMissingEpisodes(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListMissingEpisodes(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve missing episodes.")
		return
	}
	if entries == nil {
		entries = []models.Episode{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// handleListCutoffUnmetEpisodes implements GET /api/v1/wanted/episodes/cutoffunmet.
func (s *Server) handleListCutoffUnmetEpisodes(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListCutoffUnmetEpisodes(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve cutoff-unmet episodes.")
		return
	}
	if entries == nil {
		entries = []models.Episode{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// handleAutoSearchEpisode implements POST /api/v1/series/episodes/{id}/search
// (#252): the episode Wanted page's "Search" trigger, the automatic
// counterpart to the magnifying-glass icon's interactive search -- same
// fire-and-enqueue shape as handleAutoSearchMovie.
func (s *Server) handleAutoSearchEpisode(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if _, err := db.GetEpisodeByID(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusNotFound, "Episode not found.")
		return
	}
	if s.Queue == nil {
		writeError(w, http.StatusServiceUnavailable, "The search queue isn't available.")
		return
	}
	if err := autosearch.EnqueueUserEpisodeSearch(s.Queue, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to start the search.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
