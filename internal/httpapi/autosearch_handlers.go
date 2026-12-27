package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/go-chi/chi/v5"
)

// handleAutoSearchMovie implements POST /api/v1/movies/{id}/search (#246):
// the Wanted page's "Search" trigger — the automatic counterpart to the
// magnifying-glass icon that already opens an interactive, pick-your-own
// release modal (components/MovieWanted). This just enqueues the same
// search+grab task #244's periodic scan runs and returns immediately; the
// result shows up in Activity > Queue/History once internal/autosearch's
// worker handler finds and grabs a match.
func (s *Server) handleAutoSearchMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if _, err := db.GetMovieLibraryEntry(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusNotFound, "Movie not found in the library.")
		return
	}
	if s.Queue == nil {
		writeError(w, http.StatusServiceUnavailable, "The search queue isn't available.")
		return
	}
	if err := autosearch.EnqueueMovieManual(s.Queue, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to start the search.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
