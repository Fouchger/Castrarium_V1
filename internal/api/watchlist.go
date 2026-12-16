// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/discover.ts (the GET /watchlist handler; HTTP surface shape adapted, not
// transliterated), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under
// MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/watchlist"
)

// WatchlistHandler exposes #48's watchlist sync over HTTP.
type WatchlistHandler struct {
	Watchlist *watchlist.Service
	// Auth resolves the target user for GetForUser; nil is fine if that route is never
	// registered (e.g. in a test that only exercises Get).
	Auth *auth.Service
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

// GetForUser handles GET /user/{id}/watchlist -- an admin viewing another account's own Plex
// watchlist from that account's user-detail page (#122), wrapped in
// RequirePermission(..., PermissionManageUsers) by the caller same as every other /user/{id}
// route. GetWatchlist itself is unchanged -- it already takes a *db.User to act on, not
// necessarily "the authenticated requester"; this just resolves that argument from the path
// instead of from the request context.
func (h *WatchlistHandler) GetForUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	target, err := h.Auth.GetUserByID(r.Context(), id)
	switch {
	case errors.Is(err, db.ErrUserNotFound):
		writeJSONError(w, http.StatusNotFound, "user not found")
		return
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}

	result, err := h.Watchlist.GetWatchlist(r.Context(), target, page)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
