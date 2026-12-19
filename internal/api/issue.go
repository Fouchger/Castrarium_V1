// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), files
// server/routes/issue.ts and issueComment.ts (HTTP surface shape adapted, not transliterated),
// commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/issues"
)

// IssueHandler exposes #47's issue-tracking workflow over HTTP.
type IssueHandler struct {
	Issues *issues.Service
}

type createIssueRequest struct {
	MediaID        int64        `json:"mediaId"`
	IssueType      db.IssueType `json:"issueType"`
	ProblemSeason  int          `json:"problemSeason,omitempty"`
	ProblemEpisode int          `json:"problemEpisode,omitempty"`
}

// Create handles POST /issue.
func (h *IssueHandler) Create(w http.ResponseWriter, r *http.Request) {
	reporter, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	var req createIssueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MediaID == 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	issue, err := h.Issues.ReportIssue(r.Context(), reporter, req.MediaID, req.IssueType, req.ProblemSeason, req.ProblemEpisode)
	writeIssueResult(w, http.StatusCreated, issue, err)
}

// List handles GET /issue.
func (h *IssueHandler) List(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	list, err := h.Issues.ListIssues(r.Context(), requester)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	views, err := h.Issues.ViewIssues(r.Context(), list)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, views)
}

// Get handles GET /issue/{id}.
func (h *IssueHandler) Get(w http.ResponseWriter, r *http.Request) {
	requester, issueID, ok := h.requesterAndIssueID(w, r)
	if !ok {
		return
	}
	issue, err := h.Issues.GetIssue(r.Context(), requester, issueID)
	if err != nil {
		writeIssueResult(w, http.StatusOK, issue, err)
		return
	}
	views, err := h.Issues.ViewIssues(r.Context(), []*db.Issue{issue})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, views[0])
}

// Resolve handles PUT /issue/{id}/resolve.
func (h *IssueHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	requester, issueID, ok := h.requesterAndIssueID(w, r)
	if !ok {
		return
	}
	issue, err := h.Issues.ResolveIssue(r.Context(), requester, issueID)
	writeIssueResult(w, http.StatusOK, issue, err)
}

// Reopen handles PUT /issue/{id}/reopen.
func (h *IssueHandler) Reopen(w http.ResponseWriter, r *http.Request) {
	requester, issueID, ok := h.requesterAndIssueID(w, r)
	if !ok {
		return
	}
	issue, err := h.Issues.ReopenIssue(r.Context(), requester, issueID)
	writeIssueResult(w, http.StatusOK, issue, err)
}

type createCommentRequest struct {
	Message string `json:"message"`
}

// AddComment handles POST /issue/{id}/comment.
func (h *IssueHandler) AddComment(w http.ResponseWriter, r *http.Request) {
	requester, issueID, ok := h.requesterAndIssueID(w, r)
	if !ok {
		return
	}
	var req createCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Message == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	comment, err := h.Issues.AddComment(r.Context(), requester, issueID, req.Message)
	switch {
	case errors.Is(err, issues.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, db.ErrIssueNotFound):
		writeJSONError(w, http.StatusNotFound, "issue not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		views, err := h.Issues.ViewComments(r.Context(), []*db.IssueComment{comment})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		writeJSON(w, http.StatusCreated, views[0])
	}
}

// ListComments handles GET /issue/{id}/comment.
func (h *IssueHandler) ListComments(w http.ResponseWriter, r *http.Request) {
	requester, issueID, ok := h.requesterAndIssueID(w, r)
	if !ok {
		return
	}
	comments, err := h.Issues.ListComments(r.Context(), requester, issueID)
	switch {
	case errors.Is(err, issues.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, db.ErrIssueNotFound):
		writeJSONError(w, http.StatusNotFound, "issue not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		views, err := h.Issues.ViewComments(r.Context(), comments)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		writeJSON(w, http.StatusOK, views)
	}
}

type editCommentRequest struct {
	Message string `json:"message"`
}

// EditComment handles PUT /issuecomment/{id} (#334).
func (h *IssueHandler) EditComment(w http.ResponseWriter, r *http.Request) {
	requester, commentID, ok := h.requesterAndCommentID(w, r)
	if !ok {
		return
	}
	var req editCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Message == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	comment, err := h.Issues.EditComment(r.Context(), requester, commentID, req.Message)
	switch {
	case errors.Is(err, issues.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, db.ErrCommentNotFound):
		writeJSONError(w, http.StatusNotFound, "comment not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		views, err := h.Issues.ViewComments(r.Context(), []*db.IssueComment{comment})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		writeJSON(w, http.StatusOK, views[0])
	}
}

// DeleteComment handles DELETE /issuecomment/{id} (#334).
func (h *IssueHandler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	requester, commentID, ok := h.requesterAndCommentID(w, r)
	if !ok {
		return
	}
	err := h.Issues.DeleteComment(r.Context(), requester, commentID)
	switch {
	case errors.Is(err, issues.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, db.ErrCommentNotFound):
		writeJSONError(w, http.StatusNotFound, "comment not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *IssueHandler) requesterAndCommentID(w http.ResponseWriter, r *http.Request) (*db.User, int64, bool) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return nil, 0, false
	}
	commentID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid comment id")
		return nil, 0, false
	}
	return requester, commentID, true
}

func (h *IssueHandler) requesterAndIssueID(w http.ResponseWriter, r *http.Request) (*db.User, int64, bool) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return nil, 0, false
	}
	issueID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid issue id")
		return nil, 0, false
	}
	return requester, issueID, true
}

func writeIssueResult(w http.ResponseWriter, successStatus int, issue *db.Issue, err error) {
	switch {
	case errors.Is(err, issues.ErrPermissionDenied):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, db.ErrIssueNotFound):
		writeJSONError(w, http.StatusNotFound, "issue not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, successStatus, issue)
	}
}
