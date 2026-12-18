// Original Castrarium work -- not a port. Mirrors internal/api/notification.go's own
// Get/Update/Test shape (a single admin-editable config exposing its own secret field as-is in
// GET, the same trust boundary: every route here must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), never checked here).
package api

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
	"github.com/Fouchger/Castrarium/internal/tautulli"
)

// TautulliSettingsHandler exposes #170's Tautulli connection settings over HTTP.
type TautulliSettingsHandler struct {
	Settings *db.TautulliSettingsRepository
}

// Get handles GET /settings/tautulli.
func (h *TautulliSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Settings.GetTautulliSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

type updateTautulliSettingsRequest struct {
	Hostname    string `json:"hostname"`
	Port        int    `json:"port"`
	UseSSL      bool   `json:"useSsl"`
	URLBase     string `json:"urlBase"`
	APIKey      string `json:"apiKey"`
	ExternalURL string `json:"externalUrl"`
}

// Update handles PUT /settings/tautulli.
func (h *TautulliSettingsHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req updateTautulliSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updated, err := h.Settings.UpdateTautulliSettings(r.Context(), db.TautulliSettings{
		Hostname: req.Hostname, Port: req.Port, UseSSL: req.UseSSL, URLBase: req.URLBase, APIKey: req.APIKey,
		ExternalURL: req.ExternalURL,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// Test handles POST /settings/tautulli/test -- confirms the given (not-necessarily-saved)
// connection details actually reach a real Tautulli instance, the same test-before-save posture
// #43's Radarr/Sonarr test-connection endpoints already have.
func (h *TautulliSettingsHandler) Test(w http.ResponseWriter, r *http.Request) {
	var req updateTautulliSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	cfg := mediaservers.ServerConfig{Hostname: req.Hostname, Port: req.Port, UseSSL: req.UseSSL, URLBase: req.URLBase}
	client := tautulli.NewClient(cfg.BaseURL(), req.APIKey)
	if err := client.TestConnection(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
