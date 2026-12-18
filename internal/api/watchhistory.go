// Original Castrarium work -- not a port of a specific upstream route handler (the HTTP surface
// shape mirrors internal/api/request.go's own Quota handler: a single self-or-ManageUsers route,
// not RequirePermission wrapping the whole route the way watchlist.go's GetForUser does), though
// the underlying self-or-admin gate matches seerr-team/seerr's own isOwnProfileOrAdmin()
// middleware (server/utils/profileMiddleware.ts, read this session, commit 66153957).
package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/watchhistory"
)

// WatchHistoryHandler exposes #170's Recently Watched data over HTTP.
type WatchHistoryHandler struct {
	WatchHistory *watchhistory.Service
	Auth         *auth.Service
}

// Get handles GET /user/{id}/watch-history. Self always allowed; otherwise the caller needs
// PermissionManageUsers -- matching upstream's own isOwnProfileOrAdmin() gate on this same data.
func (h *WatchHistoryHandler) Get(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if requester.ID != id && !auth.HasAny(requester.Permissions, auth.PermissionManageUsers) {
		writeJSONError(w, http.StatusForbidden, "you do not have permission to view this user's watch history")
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

	result, err := h.WatchHistory.GetRecentlyWatched(r.Context(), target)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
