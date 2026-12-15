// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/blocklist.ts (HTTP surface shape adapted, not transliterated), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: DELETE /blocklist/{tmdbId} takes mediaType as a query parameter, matching
// upstream's own DELETE /blocklist/:id handler exactly (it reads mediaType the same way).
// Collection-level routes (POST/DELETE /blocklist/collection/:id) are not ported -- see
// internal/blocklist/service.go's doc comment.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/blocklist"
	"github.com/Fouchger/Castrarium/internal/db"
)

// BlocklistHandler exposes #51's blocklist workflow over HTTP. Every method requires the
// caller already be authenticated (RequireAuth) -- permission checks happen in
// blocklist.Service itself.
type BlocklistHandler struct {
	Blocklist *blocklist.Service
}

type createBlocklistEntryRequest struct {
	TMDBID    int64        `json:"tmdbId"`
	MediaType db.MediaType `json:"mediaType"`
	Title     *string      `json:"title,omitempty"`
}

// Create handles POST /blocklist.
func (h *BlocklistHandler) Create(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var req createBlocklistEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TMDBID == 0 || req.MediaType == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	entry, err := h.Blocklist.Block(r.Context(), requester, req.TMDBID, req.MediaType, req.Title)
	switch {
	case errors.Is(err, blocklist.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, "you do not have permission to do that")
	case errors.Is(err, db.ErrAlreadyBlocklisted):
		// Matches upstream's own (unusual) choice of 412 for this case.
		writeJSONError(w, http.StatusPreconditionFailed, "this title is already blocklisted")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusCreated, entry)
	}
}

// List handles GET /blocklist.
func (h *BlocklistHandler) List(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	entries, err := h.Blocklist.List(r.Context(), requester)
	switch {
	case errors.Is(err, blocklist.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, "you do not have permission to do that")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, entries)
	}
}

// Delete handles DELETE /blocklist/{tmdbId}?mediaType=movie|tv.
func (h *BlocklistHandler) Delete(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	tmdbID, err := strconv.ParseInt(r.PathValue("tmdbId"), 10, 64)
	mediaType := db.MediaType(r.URL.Query().Get("mediaType"))
	if err != nil || (mediaType != db.MediaTypeMovie && mediaType != db.MediaTypeTV) {
		writeJSONError(w, http.StatusBadRequest, "invalid or missing mediaType query parameter")
		return
	}

	err = h.Blocklist.Unblock(r.Context(), requester, tmdbID, mediaType)
	switch {
	case errors.Is(err, blocklist.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, "you do not have permission to do that")
	case errors.Is(err, db.ErrBlocklistEntryNotFound):
		writeJSONError(w, http.StatusNotFound, "blocklist entry not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
