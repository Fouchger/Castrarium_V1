package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
)

type resetPasswordRequest struct {
	Email string `json:"email"`
}

type completeResetPasswordRequest struct {
	Password string `json:"password"`
}

// RequestPasswordReset handles POST /auth/reset-password. Always responds 200 {"status":"ok"},
// whether or not the email matched an account -- never let this endpoint reveal that.
func (h *AuthHandler) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := h.Auth.RequestPasswordReset(r.Context(), req.Email); err != nil {
		// A genuine failure (e.g. the email provider errored) -- still not "no such email",
		// which stays indistinguishable from success at this layer.
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// CompletePasswordReset handles POST /auth/reset-password/{token}.
func (h *AuthHandler) CompletePasswordReset(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")

	var req completeResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.Auth.CompletePasswordReset(r.Context(), token, req.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidOrExpiredResetToken):
		writeJSONError(w, http.StatusBadRequest, "invalid or expired password reset link")
	case errors.Is(err, auth.ErrPasswordTooShort):
		writeJSONError(w, http.StatusBadRequest, "password must be at least 8 characters")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
