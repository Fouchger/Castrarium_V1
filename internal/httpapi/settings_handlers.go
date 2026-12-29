package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"

	"github.com/Fouchger/Castrarium/internal/blocklist"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// handlePublicSettings implements GET /api/v1/settings/public, the
// unauthenticated subset of settings the frontend needs before login.
func (s *Server) handlePublicSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings.Public())
}

// handleGetMainSettings implements GET /api/v1/settings/main: the full
// settings row, admin-only, backing SettingsMain's General settings form.
func (s *Server) handleGetMainSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

type saveMainSettingsBody struct {
	ApplicationTitle       string `json:"applicationTitle"`
	ApplicationURL         string `json:"applicationUrl"`
	TrustedNetworks        string `json:"trustedNetworks"`
	HideAvailable          bool   `json:"hideAvailable"`
	HideBlocklisted        bool   `json:"hideBlocklisted"`
	HideRequested          bool   `json:"hideRequested"`
	Locale                 string `json:"locale"`
	DiscoverRegion         string `json:"discoverRegion"`
	StreamingRegion        string `json:"streamingRegion"`
	OriginalLanguage       string `json:"originalLanguage"`
	BlocklistRegion        string `json:"blocklistRegion"`
	BlocklistLanguage      string `json:"blocklistLanguage"`
	BlocklistedTags        string `json:"blocklistedTags"`
	BlocklistedTagsLimit   int    `json:"blocklistedTagsLimit"`
	PartialRequestsEnabled bool   `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool   `json:"enableSpecialEpisodes"`
	CacheImages            bool   `json:"cacheImages"`
	YoutubeURL             string `json:"youtubeUrl"`
	VersionCheck           bool   `json:"versionCheck"`
}

// handleSaveMainSettings implements POST /api/v1/settings/main: saves the
// General settings form fields (SettingsMain's "Save Changes" button). When
// the blocklisted tags configuration changes, it re-runs the Process
// Blocklisted Tags job in the background (see internal/blocklist), since
// this rewrite has no Jobs & Cache page yet to trigger it from.
func (s *Server) handleSaveMainSettings(w http.ResponseWriter, r *http.Request) {
	var body saveMainSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if body.ApplicationTitle == "" {
		writeError(w, http.StatusBadRequest, "An application title is required.")
		return
	}
	if _, err := parseNetworks(body.TrustedNetworks); err != nil {
		writeError(w, http.StatusBadRequest, "Trusted networks must be IP addresses or CIDR ranges.")
		return
	}

	ctx := r.Context()
	blocklistTagsChanged := false
	settings, err := settingsapi.Update(ctx, s.DB, func(settings *settingsapi.Main) {
		blocklistTagsChanged = settings.BlocklistedTags != body.BlocklistedTags

		settings.ApplicationTitle = body.ApplicationTitle
		settings.ApplicationURL = body.ApplicationURL
		settings.TrustedNetworks = body.TrustedNetworks
		settings.HideAvailable = body.HideAvailable
		settings.HideBlocklisted = body.HideBlocklisted
		settings.HideRequested = body.HideRequested
		settings.Locale = body.Locale
		settings.DiscoverRegion = body.DiscoverRegion
		settings.StreamingRegion = body.StreamingRegion
		settings.OriginalLanguage = body.OriginalLanguage
		settings.BlocklistRegion = body.BlocklistRegion
		settings.BlocklistLanguage = body.BlocklistLanguage
		settings.BlocklistedTags = body.BlocklistedTags
		settings.BlocklistedTagsLimit = body.BlocklistedTagsLimit
		settings.PartialRequestsEnabled = body.PartialRequestsEnabled
		settings.EnableSpecialEpisodes = body.EnableSpecialEpisodes
		settings.CacheImages = body.CacheImages
		settings.YoutubeURL = body.YoutubeURL
		settings.VersionCheck = body.VersionCheck
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}

	if blocklistTagsChanged {
		// Re-runs even when the new list is empty, so clearing every tag
		// still un-blocklists the titles a removed tag had added.
		go blocklist.ProcessBlocklistedTags(context.Background(), s.DB)
	}

	writeJSON(w, http.StatusOK, settings)
}

// handleRegenerateAPIKey implements POST /api/v1/settings/main/regenerate:
// generates a new API key and persists it, the Go equivalent of
// SettingsMain's "regenerate" button next to the API Key field.
func (s *Server) handleRegenerateAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// The environment variable overrides the stored key, so a new one would be
	// reverted and the old one would keep working.
	if os.Getenv("API_KEY") != "" {
		writeError(w, http.StatusConflict, "The API key is set by the API_KEY environment variable. Change it there and restart.")
		return
	}
	key, err := settingsapi.GenerateAPIKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to generate a new API key.")
		return
	}
	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) { m.ApiKey = key })
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

type saveTautulliSettingsBody struct {
	Hostname    string `json:"hostname"`
	Port        int    `json:"port"`
	UseSSL      bool   `json:"useSsl"`
	URLBase     string `json:"urlBase"`
	APIKey      string `json:"apiKey"`
	ExternalURL string `json:"externalUrl"`
}

// handleGetTautulliSettings implements GET /api/v1/settings/tautulli.
func (s *Server) handleGetTautulliSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings.Tautulli)
}

// handleSaveTautulliSettings implements POST /api/v1/settings/tautulli,
// SettingsPlex's Tautulli Settings form.
func (s *Server) handleSaveTautulliSettings(w http.ResponseWriter, r *http.Request) {
	var body saveTautulliSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}

	ctx := r.Context()
	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		m.Tautulli = settingsapi.TautulliSettings{
			Hostname:    body.Hostname,
			Port:        body.Port,
			UseSSL:      body.UseSSL,
			URLBase:     body.URLBase,
			APIKey:      body.APIKey,
			ExternalURL: body.ExternalURL,
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings.Tautulli)
}
