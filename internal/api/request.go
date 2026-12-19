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
	// Auth resolves the target user for Quota; nil is fine if that route is never registered.
	Auth *auth.Service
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

// RequestsResult is GET /request's response shape -- mirrors internal/api/logs_settings.go's
// LogsResult/LogsPageInfo pagination shape (#163) for consistency across the app's paginated
// list endpoints.
type RequestsResult struct {
	PageInfo RequestsPageInfo        `json:"pageInfo"`
	Results  []*requests.RequestView `json:"results"`
}

// RequestsPageInfo mirrors LogsPageInfo.
type RequestsPageInfo struct {
	Pages    int `json:"pages"`
	PageSize int `json:"pageSize"`
	Results  int `json:"results"`
	Page     int `json:"page"`
}

// List handles GET /request?mediaType=&status=&sortBy=&sortDirection=&take=&skip=. A requester
// with ManageRequests or RequestView sees every request; everyone else sees only their own.
// Every result is enriched (#91) with its underlying title/poster and the requester/approver's
// display name, so a list UI can render directly without its own fan-out of per-row calls.
func (h *RequestHandler) List(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	q := r.URL.Query()
	opts := requests.ListRequestsOptions{
		SortBy:     q.Get("sortBy"),
		Descending: q.Get("sortDirection") != "asc",
		Take:       queryInt(r, "take", 0),
		Skip:       queryInt(r, "skip", 0),
	}
	if !auth.HasAny(requester.Permissions, auth.PermissionManageRequests, auth.PermissionRequestView) {
		opts.RequestedByID = &requester.ID
	}
	if mt := q.Get("mediaType"); mt == "movie" || mt == "tv" {
		v := db.MediaType(mt)
		opts.MediaType = &v
	}
	if s := q.Get("status"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			v := db.MediaRequestStatus(n)
			opts.Status = &v
		}
	}

	page, err := h.Requests.ListRequests(r.Context(), opts)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	pageSize := opts.Take
	pages, pageNum := 0, 0
	if pageSize > 0 {
		pages = (page.Total + pageSize - 1) / pageSize
		pageNum = opts.Skip/pageSize + 1
	}
	writeJSON(w, http.StatusOK, RequestsResult{
		PageInfo: RequestsPageInfo{Pages: pages, PageSize: pageSize, Results: page.Total, Page: pageNum},
		Results:  page.Results,
	})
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

// Delete handles DELETE /request/{id}. Route-level gated to authentication only (see app.go);
// the permission check itself happens here, since it isn't the usual single-permission gate --
// a caller holding ManageRequests may delete any request at any status, and the request's own
// author may additionally cancel it themselves while it's still Pending (CanCancelOwnRequest,
// #361, matching Seerr's own self-service "Cancel Request").
func (h *RequestHandler) Delete(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	requestID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request id")
		return
	}
	req, err := h.Requests.GetRequest(r.Context(), requestID)
	if errors.Is(err, db.ErrMediaRequestNotFound) {
		writeJSONError(w, http.StatusNotFound, "request not found")
		return
	} else if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if !auth.HasAny(requester.Permissions, auth.PermissionManageRequests) && !requests.CanCancelOwnRequest(req, requester) {
		writeJSONError(w, http.StatusForbidden, "you do not have permission to delete this request")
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

// RemoveFromService handles DELETE /request/{id}/service?deleteFiles=. Removes the request's
// underlying title from its configured Radarr/Sonarr server's own library (#164) -- the request
// row itself is untouched; callers that also want it gone call DELETE /request/{id} separately.
// Route-level gated to ManageRequests (see app.go), not re-checked here.
func (h *RequestHandler) RemoveFromService(w http.ResponseWriter, r *http.Request) {
	requestID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request id")
		return
	}
	deleteFiles := r.URL.Query().Get("deleteFiles") == "true"
	switch err := h.Requests.RemoveFromService(r.Context(), requestID, deleteFiles); {
	case errors.Is(err, db.ErrMediaRequestNotFound):
		writeJSONError(w, http.StatusNotFound, "request not found")
	case errors.Is(err, requests.ErrNoServiceRecord):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, requests.ErrNoServerConfigured):
		writeJSONError(w, http.StatusConflict, err.Error())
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

// Quota handles GET /user/{id}/quota -- #169, verified against seerr-team/seerr's own
// GET /:id/quota handler (server/routes/user/index.ts): self always allowed, otherwise the
// caller needs *both* ManageUsers and ManageRequests (an "and", not the usual "or" most other
// /user/{id}/... routes use) -- that combination can't be expressed by the route-level
// RequirePermission wrapper every other handler here uses, so it's checked directly.
func (h *RequestHandler) Quota(w http.ResponseWriter, r *http.Request) {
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
	if requester.ID != id && !auth.HasAll(requester.Permissions, auth.PermissionManageUsers, auth.PermissionManageRequests) {
		writeJSONError(w, http.StatusForbidden, "you do not have permission to view this user's request limits")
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

	quota, err := h.Requests.GetUserQuota(r.Context(), target)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, quota)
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
