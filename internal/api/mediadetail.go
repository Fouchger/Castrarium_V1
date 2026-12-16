// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), files
// server/routes/movie.ts, tv.ts, media.ts (directory listing read this session; HTTP surface
// shape adapted, not transliterated), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/media"
)

// maxStatusBatchIDs caps how many ids a single GET /media/status request may ask about, so one
// page of carousels can't be used to force an unbounded ANY($2) query.
const maxStatusBatchIDs = 200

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

// Status handles GET /media/status?movie=1,2,3&tv=4,5,6 -- the bulk status lookup discover/
// search/browse cards (#89) use to badge a whole page of posters in one request instead of one
// request per card.
func (h *MediaDetailHandler) Status(w http.ResponseWriter, r *http.Request) {
	movieIDs, err := parseTMDBIDList(r.URL.Query().Get("movie"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid movie id list")
		return
	}
	tvIDs, err := parseTMDBIDList(r.URL.Query().Get("tv"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid tv id list")
		return
	}
	if len(movieIDs) > maxStatusBatchIDs || len(tvIDs) > maxStatusBatchIDs {
		writeJSONError(w, http.StatusBadRequest, "too many ids in one request")
		return
	}

	resp, err := h.Service.GetMediaStatusBatch(r.Context(), movieIDs, tvIDs)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func parseTMDBIDList(raw string) ([]int64, error) {
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]int64, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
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
