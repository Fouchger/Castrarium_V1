package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

// handleAutoSearchMovie implements POST /api/v1/movies/{id}/search (#246):
// the Wanted page's "Search" trigger, the same MoviesSearch command as the
// movie page's "Search Movie". It returns at once.
func (s *Server) handleAutoSearchMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	movie, err := db.GetMovieLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found in the library.")
		return
	}
	s.searchMovies([]models.MovieLibraryEntry{movie}, true)
	w.WriteHeader(http.StatusAccepted)
}
