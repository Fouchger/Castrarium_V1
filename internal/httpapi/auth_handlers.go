package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// passwordResetTokenTTL is how long a /resetpassword/{guid} link stays valid.
const passwordResetTokenTTL = 1 * time.Hour

// passwordResetCooldown is the least time between two reset emails to one account.
const passwordResetCooldown = 5 * time.Minute

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeError redacts URLs because message is often an upstream error, whose
// text quotes the request URL and any key or token in it.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"status": status, "message": redact.String(message)})
}

// handleMe implements GET /api/v1/auth/me (requires a session), mirroring
// Seerr's authRoutes.get('/me', ...).
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "Please sign in.")
		return
	}
	writeJSON(w, http.StatusOK, user.Public())
}

type localLoginBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// handleLocalLogin implements POST /api/v1/auth/local, mirroring
// Seerr's authRoutes.post('/local', ...).
func (s *Server) handleLocalLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if !settings.LocalLogin {
		writeError(w, http.StatusInternalServerError, "Password sign-in is disabled.")
		return
	}

	var body localLoginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" || body.Password == "" {
		writeError(w, http.StatusInternalServerError, "You must provide both an email address and a password.")
		return
	}

	// No address is longer than this (RFC 5321), and it bounds what is kept.
	if len(body.Email) > 254 {
		writeError(w, http.StatusForbidden, "Access denied.")
		return
	}

	// Two limits: a looser one per address, checked first so that a refused
	// address cannot add account keys, and a tight one per account.
	ip := clientIP(r)
	if !s.limits.loginIP.Take(ip) {
		writeTooManyAttempts(w)
		return
	}
	account := accountKey(ip, body.Email)
	if !s.limits.login.Take(account) {
		writeTooManyAttempts(w)
		return
	}

	user, err := db.GetUserByEmail(ctx, s.DB, body.Email)
	if err != nil || user.Password == "" ||
		bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.Password)) != nil {
		writeError(w, http.StatusForbidden, "Access denied.")
		return
	}
	s.limits.login.Refund(account)
	s.limits.loginIP.Refund(ip)

	sessionID, expiresAt, err := db.CreateSession(ctx, s.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	auth.SetSessionCookie(w, r, sessionID, expiresAt)
	writeJSON(w, http.StatusOK, user.Public())
}

type plexLoginBody struct {
	AuthToken string `json:"authToken"`
}

// handlePlexLogin implements POST /api/v1/auth/plex, mirroring Seerr's
// authRoutes.post('/plex', ...): first-run creates the admin from the Plex
// account; afterwards, only accounts with access to the configured server
// may sign in (or be auto-imported, if newPlexLogin is enabled).
func (s *Server) handlePlexLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body plexLoginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AuthToken == "" {
		writeError(w, http.StatusInternalServerError, "Authentication token required.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if settings.MediaServerType != models.MediaServerTypeNotConfigured &&
		(!settings.MediaServerLogin || settings.MediaServerType != models.MediaServerTypePlex) {
		writeError(w, http.StatusInternalServerError, "Plex login is disabled")
		return
	}

	count, err := db.CountUsers(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if count == 0 && !setupAllowed(w, r) {
		return
	}

	ip := clientIP(r)
	if !s.limits.plex.Take(ip) {
		writeTooManyAttempts(w)
		return
	}

	plexClient := plexapi.NewClient(body.AuthToken)
	account, err := plexClient.GetUser()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}

	user, err := db.GetUserByPlexID(ctx, s.DB, account.ID)
	if err != nil && !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if isNotFound(err) {
		if byEmail, emailErr := db.GetUserByEmail(ctx, s.DB, account.Email); emailErr == nil && canLinkByEmail(byEmail) {
			user = byEmail
		}
	}

	if user.ID == 0 && count == 0 {
		// First user ever: becomes the admin, and Plex becomes the configured
		// media server, exactly like Seerr's bootstrap path.
		created, err := db.CreateOwner(ctx, s.DB, models.User{
			Email:        strings.ToLower(account.Email),
			PlexUsername: account.Username,
			PlexID:       &account.ID,
			PlexToken:    body.AuthToken,
			Permissions:  models.PermissionAdmin,
			Avatar:       account.Thumb,
			UserType:     models.UserTypePlex,
		})
		if err != nil {
			createOwnerError(w, err)
			return
		}
		if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
			m.MediaServerType = models.MediaServerTypePlex
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		user = created
	} else {
		mainUser, err := db.GetUserByID(ctx, s.DB, 1)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		mainPlexClient := plexapi.NewClient(mainUser.PlexToken)
		hasAccess := account.ID == derefInt(mainUser.PlexID) ||
			(account.Email == mainUser.Email && mainUser.PlexID == nil) ||
			mainPlexClient.CheckUserAccess(account.ID, settings.Plex.MachineID)

		if !hasAccess {
			writeError(w, http.StatusForbidden, "Access denied.")
			return
		}

		if user.ID != 0 {
			user.PlexToken = body.AuthToken
			user.PlexID = &account.ID
			user.Avatar = account.Thumb
			user.Email = account.Email
			user.PlexUsername = account.Username
			user.UserType = models.UserTypePlex
			updated, err := db.UpdateUserPlexFields(ctx, s.DB, user)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
				return
			}
			user = updated
		} else if !settings.NewPlexLogin {
			writeError(w, http.StatusForbidden, "Access denied.")
			return
		} else {
			if taken, err := s.emailInUse(ctx, account.Email); err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
				return
			} else if taken {
				writeError(w, http.StatusConflict, emailTakenMessage)
				return
			}
			created, err := db.CreateUser(ctx, s.DB, models.User{
				Email:        strings.ToLower(account.Email),
				PlexUsername: account.Username,
				PlexID:       &account.ID,
				PlexToken:    body.AuthToken,
				Permissions:  settings.DefaultPermissions,
				Avatar:       account.Thumb,
				UserType:     models.UserTypePlex,
			})
			if err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
				return
			}
			user = created
		}
	}
	s.limits.plex.Refund(ip)

	sessionID, expiresAt, err := db.CreateSession(ctx, s.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	auth.SetSessionCookie(w, r, sessionID, expiresAt)
	writeJSON(w, http.StatusOK, user.Public())
}

// handleLogout implements POST /api/v1/auth/logout.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sessionID := auth.SessionIDFromRequest(r)
	if sessionID != "" {
		_ = db.DeleteSession(r.Context(), s.DB, sessionID)
	}
	auth.ClearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleRequestPasswordReset implements POST /api/v1/auth/reset-password,
// mirroring Seerr's authRoutes.post('/reset-password', ...). The frontend's
// Login page already linked to /resetpassword when applicationUrl and
// emailEnabled are set; there was no backend support for it at all (#292).
// It always responds 204 regardless of whether the address matches an
// account, so the form can't be used to enumerate users.
func (s *Server) handleRequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" {
		writeError(w, http.StatusBadRequest, "You must provide an email address.")
		return
	}
	// Limited before the account lookup, so the answer reveals nothing about it.
	if !s.limits.resetRequest.Take(clientIP(r)) {
		writeTooManyAttempts(w)
		return
	}

	user, err := db.GetUserByEmail(r.Context(), s.DB, body.Email)
	if err != nil || user.UserType != models.UserTypeLocal {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil || settings.ApplicationURL == "" || !settings.Notifications.Email.Enabled {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	guid := uuid.NewString()
	issued, err := db.SetPasswordResetToken(r.Context(), s.DB, user.ID, guid, passwordResetTokenTTL, passwordResetCooldown)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to request a password reset.")
		return
	}
	if !issued {
		// A link was sent moments ago; it stays valid.
		w.WriteHeader(http.StatusNoContent)
		return
	}

	link := strings.TrimRight(settings.ApplicationURL, "/") + "/resetpassword/" + guid
	emailOpts, emailUser := settings.Notifications.Email, user
	go func() {
		_ = notifications.SendEmail(emailOpts, notifications.Payload{
			Subject: "Password Reset Request",
			Message: fmt.Sprintf(
				"A password reset was requested for your account. Use the link below to set a new password. This link expires in one hour.\n\n%s\n\nIf you did not request this, you can safely ignore this email.",
				link,
			),
			NotifyUser: &emailUser,
		})
	}()

	w.WriteHeader(http.StatusNoContent)
}

// handleConfirmPasswordReset implements POST
// /api/v1/auth/reset-password/{guid}, mirroring Seerr's
// authRoutes.post('/reset-password/:guid', ...): sets a new password for
// the account owning an unexpired reset token, then invalidates it.
func (s *Server) handleConfirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	guid := chi.URLParam(r, "guid")

	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, "You must provide a password of at least 8 characters.")
		return
	}

	ip := clientIP(r)
	if !s.limits.resetConfirm.Take(ip) {
		writeTooManyAttempts(w)
		return
	}

	user, err := db.GetUserByResetToken(r.Context(), s.DB, guid)
	if err != nil {
		writeError(w, http.StatusForbidden, "This password reset link is invalid or has expired.")
		return
	}
	s.limits.resetConfirm.Refund(ip)

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reset password.")
		return
	}
	// Ends every session and invalidates the token along with the change.
	if err := db.UpdateUserPassword(r.Context(), s.DB, user.ID, string(hash), ""); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reset password.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func isNotFound(err error) bool {
	return err == db.ErrNotFound
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
