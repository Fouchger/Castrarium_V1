package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/jellyfinapi"
	"github.com/Fouchger/Castrarium/internal/jellyfinsync"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
)

type jellyfinLoginBody struct {
	ServerURL string `json:"serverUrl"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Email     string `json:"email"`
}

// handleJellyfinLogin implements POST /api/v1/auth/jellyfin (#296), the
// Jellyfin equivalent of handlePlexLogin (auth_handlers.go). Unlike Plex,
// Jellyfin has no central account directory: every login both authenticates
// directly against the configured (or, on first run, just-submitted) server
// and doubles as that account's access check, since a successful
// AuthenticateByName call already proves the account exists on that server
// — there is no Plex-style shared-user CheckUserAccess step to mirror.
// Jellyfin accounts also carry no email address, so the login form always
// submits one, kept in sync with the stored user record on every login.
func (s *Server) handleJellyfinLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body jellyfinLoginBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil ||
		body.Username == "" || body.Password == "" || body.Email == "" {
		writeError(w, http.StatusBadRequest, "Username, password and email are required.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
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

	// Before the first account exists, whichever server the setup wizard
	// signs in to becomes the configured one.
	if count > 0 && settings.MediaServerType != models.MediaServerTypeNotConfigured &&
		(!settings.MediaServerLogin || settings.MediaServerType != models.MediaServerTypeJellyfin) {
		writeError(w, http.StatusInternalServerError, "Jellyfin login is disabled")
		return
	}

	serverURL := settings.Jellyfin.URL
	if count == 0 && body.ServerURL != "" {
		serverURL = body.ServerURL
	}
	if serverURL == "" {
		// Once an account exists, only an admin chooses the server.
		if count > 0 {
			writeError(w, http.StatusForbidden, "Access denied.")
			return
		}
		writeError(w, http.StatusBadRequest, "Server URL required.")
		return
	}

	ip := clientIP(r)
	if !s.limits.mediaServer.Take(ip) {
		writeTooManyAttempts(w)
		return
	}

	client := jellyfinapi.NewClient(serverURL)
	account, err := client.Authenticate(body.Username, body.Password)
	if err != nil {
		writeError(w, http.StatusForbidden, "Access denied.")
		return
	}
	s.limits.mediaServer.Refund(ip)

	email := strings.ToLower(body.Email)

	user, err := db.GetUserByJellyfinID(ctx, s.DB, account.User.ID)
	if err != nil && !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if user.ID == 0 && count == 0 {
		// First user ever: becomes the admin, Jellyfin becomes the
		// configured media server, and the submitted server URL is saved —
		// mirroring handlePlexLogin's own bootstrap path.
		if !account.User.Policy.IsAdministrator {
			writeError(w, http.StatusForbidden, "Only a Jellyfin administrator can set up Castrarium.")
			return
		}
		info, err := client.GetSystemInfo(account.AccessToken)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to reach that Jellyfin server.")
			return
		}
		created, err := db.CreateOwner(ctx, s.DB, models.User{
			Email:            email,
			JellyfinUsername: account.User.Name,
			JellyfinID:       &account.User.ID,
			JellyfinToken:    account.AccessToken,
			Permissions:      models.PermissionAdmin,
			UserType:         models.UserTypeJellyfin,
		})
		if err != nil {
			createOwnerError(w, err)
			return
		}
		if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
			m.MediaServerType = models.MediaServerTypeJellyfin
			m.Jellyfin.URL = serverURL
			m.Jellyfin.Name = info.ServerName
			m.Jellyfin.ServerID = info.ID
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		user = created
	} else if user.ID != 0 {
		if user.Email, err = s.syncedEmail(ctx, user, email); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		user.JellyfinToken = account.AccessToken
		user.JellyfinID = &account.User.ID
		user.JellyfinUsername = account.User.Name
		user.UserType = models.UserTypeJellyfin
		updated, err := db.UpdateUserJellyfinFields(ctx, s.DB, user)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		user = updated
	} else {
		// Seerr imports an unknown account only when new sign-ins are on.
		if !settings.NewPlexLogin {
			writeError(w, http.StatusForbidden, "Access denied.")
			return
		}
		if taken, err := s.emailInUse(ctx, email); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		} else if taken {
			writeError(w, http.StatusConflict, emailTakenMessage)
			return
		}
		created, err := db.CreateUser(ctx, s.DB, models.User{
			Email:            email,
			JellyfinUsername: account.User.Name,
			JellyfinID:       &account.User.ID,
			JellyfinToken:    account.AccessToken,
			Permissions:      settings.DefaultPermissions,
			UserType:         models.UserTypeJellyfin,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
			return
		}
		user = created
	}

	sessionID, expiresAt, err := db.CreateSession(ctx, s.DB, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	auth.SetSessionCookie(w, r, sessionID, expiresAt)
	writeJSON(w, http.StatusOK, user.Public())
}

type jellyfinSettingsResponse struct {
	Name      string                `json:"name"`
	URL       string                `json:"url"`
	Libraries []settingsapi.Library `json:"libraries"`
}

func jellyfinResponse(settings settingsapi.Main) jellyfinSettingsResponse {
	libraries := settings.Jellyfin.Libraries
	if libraries == nil {
		libraries = []settingsapi.Library{}
	}
	return jellyfinSettingsResponse{
		Name:      settings.Jellyfin.Name,
		URL:       settings.Jellyfin.URL,
		Libraries: libraries,
	}
}

// handleGetJellyfinSettings implements GET /api/v1/settings/jellyfin: the
// currently saved Jellyfin server connection and its library list.
func (s *Server) handleGetJellyfinSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, jellyfinResponse(settings))
}

type saveJellyfinSettingsBody struct {
	URL string `json:"url"`
}

// handleSaveJellyfinSettings implements POST /api/v1/settings/jellyfin:
// saves the server URL, confirms it's reachable with the current user's
// Jellyfin token, and switches the configured media server to Jellyfin —
// the equivalent of handleSavePlexSettings. Its library list is left
// untouched, synced separately via POST /jellyfin/library/sync.
func (s *Server) handleSaveJellyfinSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.JellyfinToken == "" {
		writeError(w, http.StatusBadRequest, "No Jellyfin account linked.")
		return
	}

	var body saveJellyfinSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
		writeError(w, http.StatusBadRequest, "Server URL required.")
		return
	}

	info, err := jellyfinapi.NewClient(body.URL).GetSystemInfo(user.JellyfinToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Jellyfin server.")
		return
	}

	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		m.MediaServerType = models.MediaServerTypeJellyfin
		m.Jellyfin.Name = info.ServerName
		m.Jellyfin.ServerID = info.ID
		m.Jellyfin.URL = body.URL
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, jellyfinResponse(settings))
}

// handleSyncJellyfinLibraries implements POST /api/v1/settings/jellyfin/library/sync:
// fetches the saved server's library folders and merges them into the saved
// list (preserving which ones are already enabled), the equivalent of
// handleSyncPlexLibraries. Jellyfin's CollectionType is normalized to the
// same "movie"/"show" convention Plex libraries use, so RefreshPath and the
// manual scan can treat both server types the same way.
func (s *Server) handleSyncJellyfinLibraries(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.JellyfinToken == "" {
		writeError(w, http.StatusBadRequest, "No Jellyfin account linked.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	if settings.Jellyfin.URL == "" {
		writeError(w, http.StatusBadRequest, "No Jellyfin server configured.")
		return
	}

	libraries, err := jellyfinapi.NewClient(settings.Jellyfin.URL).GetLibraries(user.JellyfinToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Jellyfin server.")
		return
	}

	var discovered []settingsapi.Library
	for _, l := range libraries {
		var libType string
		switch l.CollectionType {
		case "movies":
			libType = "movie"
		case "tvshows":
			libType = "show"
		default:
			continue
		}
		discovered = append(discovered, settingsapi.Library{ID: l.ItemID, Name: l.Name, Type: libType})
	}
	settings, err = settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		enabled := map[string]bool{}
		for _, existing := range m.Jellyfin.Libraries {
			enabled[existing.ID] = existing.Enabled
		}
		m.Jellyfin.Libraries = make([]settingsapi.Library, 0, len(discovered))
		for _, l := range discovered {
			l.Enabled = enabled[l.ID]
			m.Jellyfin.Libraries = append(m.Jellyfin.Libraries, l)
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, jellyfinResponse(settings))
}

type updateJellyfinLibraryBody struct {
	Enabled bool `json:"enabled"`
}

// handleUpdateJellyfinLibrary implements PUT /api/v1/settings/jellyfin/library/{libraryId}:
// toggles a single already-discovered library's enabled state.
func (s *Server) handleUpdateJellyfinLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	libraryID := chi.URLParam(r, "libraryId")

	var body updateJellyfinLibraryBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		for i := range m.Jellyfin.Libraries {
			if m.Jellyfin.Libraries[i].ID == libraryID {
				m.Jellyfin.Libraries[i].Enabled = body.Enabled
				break
			}
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, jellyfinResponse(settings))
}

// handleGetJellyfinSyncStatus implements GET /api/v1/settings/jellyfin/sync:
// the manual library scan's current progress, polled by the settings page.
func (s *Server) handleGetJellyfinSyncStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, jellyfinsync.Get())
}

type jellyfinSyncControlBody struct {
	Start  bool `json:"start"`
	Cancel bool `json:"cancel"`
}

// handleJellyfinSyncControl implements POST /api/v1/settings/jellyfin/sync:
// starts or cancels a manual library scan.
func (s *Server) handleJellyfinSyncControl(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body jellyfinSyncControlBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	if body.Cancel {
		jellyfinsync.Cancel()
		writeJSON(w, http.StatusOK, jellyfinsync.Get())
		return
	}

	if body.Start {
		user, ok := auth.UserFromContext(ctx)
		if !ok || user.JellyfinToken == "" {
			writeError(w, http.StatusBadRequest, "No Jellyfin account linked.")
			return
		}
		settings, err := settingsapi.Get(ctx, s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to load settings.")
			return
		}
		if err := jellyfinsync.Start(s.DB, settings.Jellyfin.URL, user.JellyfinToken, settings.Jellyfin); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, jellyfinsync.Get())
}
