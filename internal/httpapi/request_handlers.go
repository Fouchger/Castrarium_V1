package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/go-chi/chi/v5"
)

type createRequestBody struct {
	MediaType string `json:"mediaType"`
	MediaID   int    `json:"mediaId"` // tmdbId, mirroring Seerr's RequestBody
	Seasons   []int  `json:"seasons"`
}

// handleCreateRequest implements POST /api/v1/request, mirroring Seerr's
// requestRoutes.post('/', ...): any user with REQUEST (or the movie/tv
// specific variant) can file a request. A user with MANAGE_REQUESTS or the
// relevant AUTO_APPROVE permission has their own request approved
// immediately, matching MediaRequest's own "If the user is an admin or has
// the auto approve permission" rule.
func (s *Server) handleCreateRequest(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}

	var body createRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.MediaID == 0 ||
		(body.MediaType != "movie" && body.MediaType != "tv") {
		writeError(w, http.StatusBadRequest, "You must provide a valid media type and ID.")
		return
	}

	required := models.PermissionRequestMovie
	autoApproveMedia := models.PermissionAutoApproveMovie
	if body.MediaType == "tv" {
		required = models.PermissionRequestTv
		autoApproveMedia = models.PermissionAutoApproveTv
	}
	if !user.HasPermission(models.PermissionRequest) && !user.HasPermission(required) {
		writeError(w, http.StatusForbidden, "You do not have permission to make this request.")
		return
	}

	autoApprove := user.HasPermission(models.PermissionManageRequests) ||
		user.HasPermission(models.PermissionAutoApprove) ||
		user.HasPermission(autoApproveMedia)

	req, err := db.CreateRequest(r.Context(), s.DB, body.MediaType, body.MediaID, body.Seasons, user.ID, autoApprove)
	if err != nil {
		switch err {
		case db.ErrDuplicateRequest:
			writeError(w, http.StatusConflict, "Request for this media already exists.")
		case db.ErrMediaAvailable:
			writeError(w, http.StatusConflict, "This movie is already available.")
		case db.ErrBlocklistedMedia:
			writeError(w, http.StatusForbidden, "This media is blocklisted.")
		default:
			writeError(w, http.StatusInternalServerError, "Something went wrong while creating the request.")
		}
		return
	}

	if autoApprove {
		s.notifyMediaRequest(notifications.TypeMediaAutoApproved, req, "was automatically approved")
		s.addApprovedMovieToLibrary(req)
		s.addApprovedSeriesToLibrary(req)
	} else {
		s.notifyMediaRequest(notifications.TypeMediaPending, req, "requires approval")
	}

	writeJSON(w, http.StatusCreated, redactRequest(r.Context(), req))
}

// handleRequestCount implements GET /api/v1/request/count, used by the
// sidebar's pending-requests badge.
func (s *Server) handleRequestCount(w http.ResponseWriter, r *http.Request) {
	_, pending, err := db.ListRequests(r.Context(), s.DB, "pending", "all", "added", "desc", 0, 0, 1)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve request count.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"pending": pending})
}

type requestResultsResponse struct {
	PageInfo struct {
		Pages   int `json:"pages"`
		Page    int `json:"page"`
		Results int `json:"results"`
	} `json:"pageInfo"`
	Results       []models.MediaRequest `json:"results"`
	ServiceErrors any                   `json:"serviceErrors,omitempty"`
}

// handleListRequests implements GET /api/v1/request, mirroring Seerr's
// requestRoutes.get('/', ...). A user without MANAGE_REQUESTS/REQUEST_VIEW
// only ever sees their own requests, matching upstream's permission gate.
func (s *Server) handleListRequests(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}

	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 10
	}
	skip, _ := strconv.Atoi(q.Get("skip"))
	requestedBy, _ := strconv.Atoi(q.Get("requestedBy"))

	canViewAll := user.HasPermission(models.PermissionManageRequests) || user.HasPermission(models.PermissionRequestView)
	if !canViewAll {
		if requestedBy != 0 && requestedBy != user.ID {
			writeError(w, http.StatusForbidden, "You do not have permission to view this user's requests.")
			return
		}
		requestedBy = user.ID
	}

	requests, total, err := db.ListRequests(r.Context(), s.DB, q.Get("filter"), q.Get("mediaType"), q.Get("sort"), q.Get("sortDirection"), requestedBy, skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve requests.")
		return
	}
	if requests == nil {
		requests = []models.MediaRequest{}
	}

	var resp requestResultsResponse
	resp.Results = redactRequests(r.Context(), requests)
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	if take > 0 {
		resp.PageInfo.Pages = (total + take - 1) / take
	}
	writeJSON(w, http.StatusOK, resp)
}

type mediaResultsResponse struct {
	PageInfo struct {
		Pages   int `json:"pages"`
		Page    int `json:"page"`
		Results int `json:"results"`
	} `json:"pageInfo"`
	Results []models.Media `json:"results"`
}

// handleListMedia implements GET /api/v1/media, mirroring Seerr's
// mediaRoutes.get('/'), used by the Discover page's Recently Added slider.
func (s *Server) handleListMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 20
	}
	skip, _ := strconv.Atoi(q.Get("skip"))

	media, total, err := db.ListMedia(r.Context(), s.DB, q.Get("filter"), q.Get("sort"), skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve media.")
		return
	}
	if media == nil {
		media = []models.Media{}
	}

	var resp mediaResultsResponse
	resp.Results = media
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	if take > 0 {
		resp.PageInfo.Pages = (total + take - 1) / take
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleDeleteMedia implements DELETE /api/v1/media/{id}, mirroring Seerr's
// mediaRoutes.delete('/:id'). Before this handler existed the route didn't
// exist at all, so the frontend's ErrorCard "Clear Data" button silently
// no-op'd (#292).
func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid media ID.")
		return
	}

	if err := db.DeleteMedia(r.Context(), s.DB, id); err != nil {
		if err == db.ErrNotFound {
			writeError(w, http.StatusNotFound, "Media not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete media.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteRequest implements DELETE /api/v1/request/{id}, mirroring
// Seerr's requestRoutes.delete('/:requestId'): the requester can cancel
// their own pending request, and MANAGE_REQUESTS can delete any.
func (s *Server) handleDeleteRequest(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}

	id, err := strconv.Atoi(chi.URLParam(r, "requestId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request ID.")
		return
	}

	req, err := db.GetRequestByID(r.Context(), s.DB, id)
	if err != nil {
		if err == db.ErrNotFound {
			writeError(w, http.StatusNotFound, "Request not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete request.")
		return
	}
	if !user.HasPermission(models.PermissionManageRequests) &&
		(req.RequestedByID != user.ID || req.Status != models.RequestStatusPending) {
		writeError(w, http.StatusForbidden, "You do not have permission to delete this request.")
		return
	}

	if err := db.DeleteRequest(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to delete request.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUpdateRequestStatus implements POST /api/v1/request/{id}/{approve,decline},
// mirroring Seerr's requestRoutes.post('/:requestId/approve'|'/decline').
func (s *Server) handleUpdateRequestStatus(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "Please sign in.")
			return
		}
		if !user.HasPermission(models.PermissionManageRequests) {
			writeError(w, http.StatusForbidden, "You do not have permission to manage requests.")
			return
		}

		id, err := strconv.Atoi(chi.URLParam(r, "requestId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid request ID.")
			return
		}

		req, err := db.UpdateRequestStatus(r.Context(), s.DB, id, status, user.ID)
		if err != nil {
			if err == db.ErrNotFound {
				writeError(w, http.StatusNotFound, "Request not found.")
				return
			}
			writeError(w, http.StatusInternalServerError, "Unable to update request.")
			return
		}

		switch status {
		case models.RequestStatusApproved:
			s.notifyMediaRequest(notifications.TypeMediaApproved, req, "was approved")
			s.addApprovedMovieToLibrary(req)
			s.addApprovedSeriesToLibrary(req)
		case models.RequestStatusDeclined:
			s.notifyMediaRequest(notifications.TypeMediaDeclined, req, "was declined")
		}

		writeJSON(w, http.StatusOK, redactRequest(r.Context(), req))
	}
}
