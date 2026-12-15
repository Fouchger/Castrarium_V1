package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
)

type jellyfinLoginRequest struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	Email         string `json:"email,omitempty"`
	LocalPassword string `json:"localPassword,omitempty"`
}

type quickConnectAuthenticateRequest struct {
	Secret        string `json:"secret"`
	Email         string `json:"email,omitempty"`
	LocalPassword string `json:"localPassword,omitempty"`
}

// LoginJellyfin handles POST /auth/jellyfin.
func (h *AuthHandler) LoginJellyfin(w http.ResponseWriter, r *http.Request) {
	var req jellyfinLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Username == "" || req.Password == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, sessionID, err := h.Auth.LoginWithJellyfin(
		r.Context(), req.Username, req.Password, req.Email, req.LocalPassword, clientIP(r),
		h.JellyfinServer, h.JellyfinLogin,
	)
	writeJellyfinLoginResult(w, r, user, sessionID, err)
}

// QuickConnectInitiate handles POST /auth/jellyfin/quickconnect/initiate.
func (h *AuthHandler) QuickConnectInitiate(w http.ResponseWriter, r *http.Request) {
	secret, code, err := h.Auth.InitiateJellyfinQuickConnect(r.Context(), h.JellyfinServer)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "code": code})
}

// QuickConnectCheck handles GET /auth/jellyfin/quickconnect/check.
func (h *AuthHandler) QuickConnectCheck(w http.ResponseWriter, r *http.Request) {
	secret := r.URL.Query().Get("secret")
	authenticated, err := h.Auth.CheckJellyfinQuickConnect(r.Context(), secret, h.JellyfinServer)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": authenticated})
}

// QuickConnectAuthenticate handles POST /auth/jellyfin/quickconnect/authenticate.
func (h *AuthHandler) QuickConnectAuthenticate(w http.ResponseWriter, r *http.Request) {
	var req quickConnectAuthenticateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Secret == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, sessionID, err := h.Auth.AuthenticateJellyfinQuickConnect(
		r.Context(), req.Secret, req.Email, req.LocalPassword, h.JellyfinServer, h.JellyfinLogin,
	)
	writeJellyfinLoginResult(w, r, user, sessionID, err)
}

func writeJellyfinLoginResult(w http.ResponseWriter, r *http.Request, user any, sessionID string, err error) {
	switch {
	case errors.Is(err, auth.ErrJellyfinNotAdmin):
		writeJSONError(w, http.StatusForbidden, "the first account must be a jellyfin administrator")
	case errors.Is(err, auth.ErrJellyfinAccessDenied):
		writeJSONError(w, http.StatusForbidden, "no castrarium account for this jellyfin user")
	case errors.Is(err, auth.ErrJellyfinEmailRequired):
		writeJSONError(w, http.StatusBadRequest, "an email address is required to create an account")
	case errors.Is(err, auth.ErrJellyfinInvalidCredentials):
		writeJSONError(w, http.StatusUnauthorized, "invalid jellyfin username or password")
	case errors.Is(err, auth.ErrQuickConnectDuringBootstrap), errors.Is(err, auth.ErrQuickConnectNotSupported):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		writeJSONError(w, http.StatusUnauthorized, "jellyfin login failed")
	default:
		setSessionCookie(w, r, sessionID)
		writeJSON(w, http.StatusOK, user)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
