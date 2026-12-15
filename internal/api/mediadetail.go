// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), files
// server/routes/movie.ts, tv.ts, media.ts (directory listing read this session; HTTP surface
// shape adapted, not transliterated), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/media"
)

// MediaDetailHandler exposes #46's detail pages over HTTP.
type MediaDetailHandler struct {
	Service *media.Service
}

// Movie handles GET /movie/{id} (a TMDB id).
func (h *MediaDetailHandler) Movie(w http.ResponseWriter, r *http.Request) {
	tmdbID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid movie id")
		return
	}
	detail, err := h.Service.GetMovieDetail(r.Context(), tmdbID, r.URL.Query().Get("language"))
	if err != nil {
		// TMDB's own client has no sentinel distinguishing "no such id" from a transient
		// failure -- treat any error here as internal, matching #19's search handler's own
		// posture on TMDB errors, rather than guessing at a 404.
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// TV handles GET /tv/{id} (a TMDB id).
func (h *MediaDetailHandler) TV(w http.ResponseWriter, r *http.Request) {
	tmdbID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid tv show id")
		return
	}
	detail, err := h.Service.GetTVShowDetail(r.Context(), tmdbID, r.URL.Query().Get("language"))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// Media handles GET /media/{id} (Castrarium's own internal Media id, not a TMDB id).
func (h *MediaDetailHandler) Media(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid media id")
		return
	}
	view, err := h.Service.GetMediaByID(r.Context(), id)
	switch {
	case errors.Is(err, db.ErrMediaNotFound):
		writeJSONError(w, http.StatusNotFound, "media not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, view)
	}
}
