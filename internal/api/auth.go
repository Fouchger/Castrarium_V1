package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

// sessionCookieName is the cookie carrying the session id. No other data is stored client-side.
const sessionCookieName = "castrarium_session"

// sessionCookieMaxAge matches cache.DefaultSessionTTL -- kept separate (not imported) so the two
// can diverge later (e.g. a shorter cookie lifetime than the server-side session TTL) without
// this package reaching into cache's constant.
const sessionCookieMaxAge = 7 * 24 * time.Hour

// AuthHandler exposes login/me/logout over HTTP, across every auth method (local, Plex, Jellyfin).
type AuthHandler struct {
	Auth           *auth.Service
	PlexLogin      auth.PlexLoginConfig
	JellyfinServer auth.JellyfinServerConfig
	JellyfinLogin  auth.JellyfinLoginConfig
	// Settings (#152) backs the LocalLogin/PlexLogin gates and the live NewSSOLogin override on
	// PlexLogin/JellyfinLogin.AutoCreateAccounts below -- read fresh on every call, not baked
	// into the PlexLogin/JellyfinLogin fields above at startup, so an admin's change here takes
	// effect without a restart.
	Settings *db.GeneralSettingsRepository
	// EmailConfigured (#307) backs SetupStatus's emailConfigured field -- the frontend hides the
	// login page's "Forgot password?" link when this is false, since the reset flow can't
	// actually deliver a token without SMTP configured. Set once at startup from
	// cfg.SMTPHost/cfg.AppURL (internal/app), matching Seerr's own
	// applicationUrl-&&-emailEnabled gate on the same link.
	EmailConfigured bool
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type plexLoginRequest struct {
	AuthToken string `json:"authToken"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// Login handles POST /auth/local.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// #152: gated here, not in auth.Service.Login, so the setting read stays an HTTP-layer
	// concern like every other GeneralSettings-driven check this package already does.
	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if !settings.LocalLogin {
		writeJSONError(w, http.StatusForbidden, "local sign-in is disabled")
		return
	}

	user, sessionID, err := h.Auth.Login(r.Context(), req.Email, req.Password, clientIP(r))
	if errors.Is(err, auth.ErrTooManyAttempts) {
		// Same generic message, same status, regardless of whether req.Email exists -- the
		// rate limiter itself never checks that, so there's nothing to leak here either.
		writeJSONError(w, http.StatusTooManyRequests, "too many login attempts, try again later")
		return
	}
	if errors.Is(err, auth.ErrInvalidCredentials) {
		writeJSONError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	setSessionCookie(w, r, sessionID)
	writeJSON(w, http.StatusOK, user)
}

// Register handles POST /auth/register -- creates Castrarium's very first (admin) account
// directly from an email/password. Only ever succeeds once: after that, every call returns 409,
// same as it would if a human reached this moment late. See auth.Service.RegisterFirstAdmin's own
// doc comment for why this exists and the tradeoff it accepts.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" || req.Password == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, sessionID, err := h.Auth.RegisterFirstAdmin(r.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, auth.ErrAdminAlreadyExists):
		writeJSONError(w, http.StatusConflict, "an admin account already exists")
		return
	case errors.Is(err, auth.ErrPasswordTooShort):
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, auth.ErrUserAlreadyExists):
		writeJSONError(w, http.StatusConflict, "a user already exists with that email")
		return
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	setSessionCookie(w, r, sessionID)
	writeJSON(w, http.StatusOK, user)
}

// SetupStatus handles GET /auth/setup-status -- public and unauthenticated (there is no session
// to check yet before the first account exists), so the frontend knows whether to show the
// first-run registration form instead of the normal login page.
func (h *AuthHandler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	needsSetup, err := h.Auth.NeedsSetup(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"needsSetup":      needsSetup,
		"emailConfigured": h.EmailConfigured,
	})
}

// LoginPlex handles POST /auth/plex.
func (h *AuthHandler) LoginPlex(w http.ResponseWriter, r *http.Request) {
	var req plexLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.AuthToken == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if !settings.PlexLogin {
		writeJSONError(w, http.StatusForbidden, "plex sign-in is disabled")
		return
	}
	plexLogin := h.PlexLogin
	plexLogin.AutoCreateAccounts = settings.NewSSOLogin

	user, sessionID, err := h.Auth.LoginWithPlex(r.Context(), req.AuthToken, plexLogin)
	if errors.Is(err, auth.ErrPlexAccessDenied) {
		writeJSONError(w, http.StatusForbidden, "plex account does not have access to this server")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "invalid plex token")
		return
	}

	setSessionCookie(w, r, sessionID)
	writeJSON(w, http.StatusOK, user)
}

// Me handles GET /auth/me. Register it wrapped in RequireAuth(authService, handler.Me) -- it
// reads the user RequireAuth already resolved rather than re-checking the session itself.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// Logout handles POST /auth/logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		_ = h.Auth.Logout(r.Context(), cookie.Value)
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, sessionID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionCookieMaxAge.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
