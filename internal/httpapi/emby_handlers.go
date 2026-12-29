package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/embyapi"
	"github.com/Fouchger/Castrarium/internal/embysync"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
)

type embyLoginBody struct {
	ServerURL string `json:"serverUrl"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Email     string `json:"email"`
}

// handleEmbyLogin implements POST /api/v1/auth/emby (#297), the Emby
// equivalent of handleJellyfinLogin (jellyfin_handlers.go). Emby's API is
// close enough to Jellyfin's (see internal/embyapi) that the same design
// applies unchanged: no central account directory, so a successful
// AuthenticateByName call both authenticates and proves the account exists
// on the configured server, and Emby accounts carry no email address, so the
// login form always submits one, kept in sync with the stored user record
// on every login.
func (s *Server) handleEmbyLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body embyLoginBody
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
		(!settings.MediaServerLogin || settings.MediaServerType != models.MediaServerTypeEmby) {
		writeError(w, http.StatusInternalServerError, "Emby login is disabled")
		return
	}

	serverURL := settings.Emby.URL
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

	client := embyapi.NewClient(serverURL)
	account, err := client.Authenticate(body.Username, body.Password)
	if err != nil {
		writeError(w, http.StatusForbidden, "Access denied.")
		return
	}
	s.limits.mediaServer.Refund(ip)

	email := strings.ToLower(body.Email)

	user, err := db.GetUserByEmbyID(ctx, s.DB, account.User.ID)
	if err != nil && !isNotFound(err) {
		writeError(w, http.StatusInternalServerError, "Unable to authenticate.")
		return
	}
	if user.ID == 0 && count == 0 {
		// First user ever: becomes the admin, Emby becomes the configured
		// media server, and the submitted server URL is saved — mirroring
		// handleJellyfinLogin's own bootstrap path.
		if !account.User.Policy.IsAdministrator {
			writeError(w, http.StatusForbidden, "Only an Emby administrator can set up Castrarium.")
			return
		}
		info, err := client.GetSystemInfo(account.AccessToken)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to reach that Emby server.")
			return
		}
		created, err := db.CreateOwner(ctx, s.DB, models.User{
			Email:        email,
			EmbyUsername: account.User.Name,
			EmbyID:       &account.User.ID,
			EmbyToken:    account.AccessToken,
			Permissions:  models.PermissionAdmin,
			UserType:     models.UserTypeEmby,
		})
		if err != nil {
			createOwnerError(w, err)
			return
		}
		if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
			m.MediaServerType = models.MediaServerTypeEmby
			m.Emby.URL = serverURL
			m.Emby.Name = info.ServerName
			m.Emby.ServerID = info.ID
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
		user.EmbyToken = account.AccessToken
		user.EmbyID = &account.User.ID
		user.EmbyUsername = account.User.Name
		user.UserType = models.UserTypeEmby
		updated, err := db.UpdateUserEmbyFields(ctx, s.DB, user)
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
			Email:        email,
			EmbyUsername: account.User.Name,
			EmbyID:       &account.User.ID,
			EmbyToken:    account.AccessToken,
			Permissions:  settings.DefaultPermissions,
			UserType:     models.UserTypeEmby,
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

type embySettingsResponse struct {
	Name      string                `json:"name"`
	URL       string                `json:"url"`
	Libraries []settingsapi.Library `json:"libraries"`
}

func embyResponse(settings settingsapi.Main) embySettingsResponse {
	libraries := settings.Emby.Libraries
	if libraries == nil {
		libraries = []settingsapi.Library{}
	}
	return embySettingsResponse{
		Name:      settings.Emby.Name,
		URL:       settings.Emby.URL,
		Libraries: libraries,
	}
}

// handleGetEmbySettings implements GET /api/v1/settings/emby: the currently
// saved Emby server connection and its library list.
func (s *Server) handleGetEmbySettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, embyResponse(settings))
}

type saveEmbySettingsBody struct {
	URL string `json:"url"`
}

// handleSaveEmbySettings implements POST /api/v1/settings/emby: saves the
// server URL, confirms it's reachable with the current user's Emby token,
// and switches the configured media server to Emby. Its library list is
// left untouched, synced separately via POST /emby/library/sync.
func (s *Server) handleSaveEmbySettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.EmbyToken == "" {
		writeError(w, http.StatusBadRequest, "No Emby account linked.")
		return
	}

	var body saveEmbySettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
		writeError(w, http.StatusBadRequest, "Server URL required.")
		return
	}

	info, err := embyapi.NewClient(body.URL).GetSystemInfo(user.EmbyToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Emby server.")
		return
	}

	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		m.MediaServerType = models.MediaServerTypeEmby
		m.Emby.Name = info.ServerName
		m.Emby.ServerID = info.ID
		m.Emby.URL = body.URL
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, embyResponse(settings))
}

// handleSyncEmbyLibraries implements POST /api/v1/settings/emby/library/sync:
// fetches the saved server's library folders and merges them into the saved
// list (preserving which ones are already enabled). Emby's CollectionType is
// normalized to the same "movie"/"show" convention Plex/Jellyfin libraries
// use, so RefreshPath and the manual scan can treat every server type the
// same way.
func (s *Server) handleSyncEmbyLibraries(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.EmbyToken == "" {
		writeError(w, http.StatusBadRequest, "No Emby account linked.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	if settings.Emby.URL == "" {
		writeError(w, http.StatusBadRequest, "No Emby server configured.")
		return
	}

	libraries, err := embyapi.NewClient(settings.Emby.URL).GetLibraries(user.EmbyToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Emby server.")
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
		for _, existing := range m.Emby.Libraries {
			enabled[existing.ID] = existing.Enabled
		}
		m.Emby.Libraries = make([]settingsapi.Library, 0, len(discovered))
		for _, l := range discovered {
			l.Enabled = enabled[l.ID]
			m.Emby.Libraries = append(m.Emby.Libraries, l)
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, embyResponse(settings))
}

type updateEmbyLibraryBody struct {
	Enabled bool `json:"enabled"`
}

// handleUpdateEmbyLibrary implements PUT /api/v1/settings/emby/library/{libraryId}:
// toggles a single already-discovered library's enabled state.
func (s *Server) handleUpdateEmbyLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	libraryID := chi.URLParam(r, "libraryId")

	var body updateEmbyLibraryBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		for i := range m.Emby.Libraries {
			if m.Emby.Libraries[i].ID == libraryID {
				m.Emby.Libraries[i].Enabled = body.Enabled
				break
			}
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, embyResponse(settings))
}

// handleGetEmbySyncStatus implements GET /api/v1/settings/emby/sync: the
// manual library scan's current progress, polled by the settings page.
func (s *Server) handleGetEmbySyncStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, embysync.Get())
}

type embySyncControlBody struct {
	Start  bool `json:"start"`
	Cancel bool `json:"cancel"`
}

// handleEmbySyncControl implements POST /api/v1/settings/emby/sync: starts
// or cancels a manual library scan.
func (s *Server) handleEmbySyncControl(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body embySyncControlBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	if body.Cancel {
		embysync.Cancel()
		writeJSON(w, http.StatusOK, embysync.Get())
		return
	}

	if body.Start {
		user, ok := auth.UserFromContext(ctx)
		if !ok || user.EmbyToken == "" {
			writeError(w, http.StatusBadRequest, "No Emby account linked.")
			return
		}
		settings, err := settingsapi.Get(ctx, s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to load settings.")
			return
		}
		if err := embysync.Start(s.DB, settings.Emby.URL, user.EmbyToken, settings.Emby); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, embysync.Get())
}
