// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/request.ts (the create/list/approve/decline handlers; directory listing read
// this session, HTTP surface shape adapted, not transliterated line-by-line), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/requests"
)

// RequestHandler exposes #44's request workflow over HTTP: create, list, approve, decline.
type RequestHandler struct {
	Requests *requests.Service
}

type createRequestRequest struct {
	MediaType  string  `json:"mediaType"` // "movie" or "tv"
	TMDBID     int64   `json:"tmdbId"`
	Is4K       bool    `json:"is4k"`
	Seasons    []int   `json:"seasons,omitempty"`
	AllSeasons bool    `json:"allSeasons,omitempty"`
	ServerID   *int64  `json:"serverId,omitempty"`
	ProfileID  *int64  `json:"profileId,omitempty"`
	RootFolder *string `json:"rootFolder,omitempty"`
}

// Create handles POST /request.
func (h *RequestHandler) Create(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var req createRequestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TMDBID == 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var (
		mediaRequest *db.MediaRequest
		err          error
	)
	switch req.MediaType {
	case "movie":
		mediaRequest, err = h.Requests.CreateMovieRequest(r.Context(), requester, requests.CreateMovieRequestInput{
			TMDBID: req.TMDBID, Is4K: req.Is4K, ServerID: req.ServerID, ProfileID: req.ProfileID, RootFolder: req.RootFolder,
		})
	case "tv":
		mediaRequest, err = h.Requests.CreateTVRequest(r.Context(), requester, requests.CreateTVRequestInput{
			TMDBID: req.TMDBID, Is4K: req.Is4K, Seasons: req.Seasons, AllSeasons: req.AllSeasons,
			ServerID: req.ServerID, ProfileID: req.ProfileID, RootFolder: req.RootFolder,
		})
	default:
		writeJSONError(w, http.StatusBadRequest, "mediaType must be \"movie\" or \"tv\"")
		return
	}

	writeRequestResult(w, http.StatusCreated, mediaRequest, err)
}

// List handles GET /request. A requester with ManageRequests or RequestView sees every
// request; everyone else sees only their own. Every result is enriched (#91) with its
// underlying title/poster and the requester/approver's display name, so a list UI can render
// directly without its own fan-out of per-row calls.
func (h *RequestHandler) List(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var (
		list []*db.MediaRequest
		err  error
	)
	if auth.HasAny(requester.Permissions, auth.PermissionManageRequests, auth.PermissionRequestView) {
		list, err = h.Requests.ListAllRequests(r.Context())
	} else {
		list, err = h.Requests.ListRequestsByUser(r.Context(), requester.ID)
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	views, err := h.Requests.ViewRequests(r.Context(), list)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, views)
}

// Approve handles PUT /request/{id}/approve.
func (h *RequestHandler) Approve(w http.ResponseWriter, r *http.Request) {
	approver, requestID, ok := h.approverAndRequestID(w, r)
	if !ok {
		return
	}
	req, err := h.Requests.ApproveRequest(r.Context(), approver.ID, requestID)
	writeRequestResult(w, http.StatusOK, req, err)
}

// Decline handles PUT /request/{id}/decline.
func (h *RequestHandler) Decline(w http.ResponseWriter, r *http.Request) {
	approver, requestID, ok := h.approverAndRequestID(w, r)
	if !ok {
		return
	}
	req, err := h.Requests.DeclineRequest(r.Context(), approver.ID, requestID)
	writeRequestResult(w, http.StatusOK, req, err)
}

// Delete handles DELETE /request/{id} -- route-level gated to ManageRequests (see app.go), not
// re-checked here.
func (h *RequestHandler) Delete(w http.ResponseWriter, r *http.Request) {
	requestID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request id")
		return
	}
	switch err := h.Requests.DeleteRequest(r.Context(), requestID); {
	case errors.Is(err, db.ErrMediaRequestNotFound):
		writeJSONError(w, http.StatusNotFound, "request not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *RequestHandler) approverAndRequestID(w http.ResponseWriter, r *http.Request) (*db.User, int64, bool) {
	approver, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return nil, 0, false
	}
	requestID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request id")
		return nil, 0, false
	}
	return approver, requestID, true
}

func writeRequestResult(w http.ResponseWriter, successStatus int, req *db.MediaRequest, err error) {
	switch {
	case errors.Is(err, requests.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, requests.ErrQuotaExceeded):
		writeJSONError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, requests.ErrDuplicateRequest):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, requests.ErrNoSeasonsAvailable):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, requests.ErrMediaBlocklisted):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, requests.ErrNoServerConfigured):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, requests.ErrAlreadyDecided):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, db.ErrMediaRequestNotFound):
		writeJSONError(w, http.StatusNotFound, "request not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, successStatus, req)
	}
}
