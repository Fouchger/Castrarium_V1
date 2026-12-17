// Original Castrarium work -- not a port. Upstream's PUT /user/:id/settings/main (and its
// watchlistSyncMovies/watchlistSyncTv fields) is a general per-user settings endpoint Castrarium
// has no equivalent of at all; rather than build that whole surface for #154, this is a single,
// narrowly-scoped, self-only endpoint for just the two new toggles.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
)

// WatchlistSyncHandler serves the self-service watchlist-sync toggle (#154).
type WatchlistSyncHandler struct {
	Users *db.UserRepository
}

type updateWatchlistSyncRequest struct {
	WatchlistSyncMovies bool `json:"watchlistSyncMovies"`
	WatchlistSyncTV     bool `json:"watchlistSyncTv"`
}

// Update handles PUT /user/{id}/watchlist-sync. Self-only -- unlike the quota/watchlist-view
// routes, there is no admin-override case here: an admin wanting to change another user's sync
// preference has no established "manage another user's own settings" precedent in Castrarium to
// extend, and upstream's own PUT /user/:id/settings/main is likewise only ever called by the
// signed-in user on their own id.
func (h *WatchlistSyncHandler) Update(w http.ResponseWriter, r *http.Request) {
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
	if requester.ID != id {
		writeJSONError(w, http.StatusForbidden, "you may only change your own watchlist sync settings")
		return
	}

	var req updateWatchlistSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := h.Users.UpdateWatchlistSync(r.Context(), id, req.WatchlistSyncMovies, req.WatchlistSyncTV)
	switch {
	case errors.Is(err, db.ErrUserNotFound):
		writeJSONError(w, http.StatusNotFound, "user not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, user)
	}
}
