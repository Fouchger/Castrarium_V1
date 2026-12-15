package api

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/metadata"
)

// SearchHandler exposes GET /search over HTTP. Register it wrapped in
// RequireAuth(authService, handler.Search) -- search requires an authenticated session, matching
// upstream (GET /search is not a public route).
type SearchHandler struct {
	TMDB *metadata.TMDBClient
}

// Search handles GET /search?query=...&page=...&language=....
func (h *SearchHandler) Search(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("query")
	if query == "" {
		writeJSONError(w, http.StatusBadRequest, "query is required")
		return
	}

	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil || parsed < 1 {
			writeJSONError(w, http.StatusBadRequest, "page must be a positive integer")
			return
		}
		page = parsed
	}

	language := r.URL.Query().Get("language")

	results, err := metadata.Search(r.Context(), h.TMDB, query, page, language)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "unable to retrieve search results")
		return
	}

	writeJSON(w, http.StatusOK, results)
}
