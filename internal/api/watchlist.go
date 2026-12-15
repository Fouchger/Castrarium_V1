// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/discover.ts (the GET /watchlist handler; HTTP surface shape adapted, not
// transliterated), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under
// MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/watchlist"
)

// WatchlistHandler exposes #48's watchlist sync over HTTP.
type WatchlistHandler struct {
	Watchlist *watchlist.Service
}

// Get handles GET /watchlist -- always the authenticated requester's own, never another
// user's (there is no :id in this route for that reason).
func (h *WatchlistHandler) Get(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}

	result, err := h.Watchlist.GetWatchlist(r.Context(), requester, page)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
