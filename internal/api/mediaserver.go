// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), files
// server/routes/settings/radarr.ts and sonarr.ts (directory listing read this session; the HTTP
// surface shape -- CRUD plus a test-before-save endpoint -- is adapted, not transliterated
// line-by-line), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under
// MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
)

// MediaServerHandler exposes CRUD + a connection test for configured external Radarr/Sonarr
// instances (#43). Every method here must be registered wrapped in RequirePermission(...,
// auth.PermissionManageSettings) -- it never checks that itself.
type MediaServerHandler struct {
	Servers *db.MediaServerRepository
}

type radarrServerRequest struct {
	Name                string  `json:"name"`
	Hostname            string  `json:"hostname"`
	Port                int     `json:"port"`
	UseSSL              bool    `json:"useSsl"`
	URLBase             *string `json:"urlBase"`
	APIKey              string  `json:"apiKey"`
	Is4K                bool    `json:"is4k"`
	IsDefault           bool    `json:"isDefault"`
	QualityProfileID    int64   `json:"qualityProfileId"`
	RootFolder          string  `json:"rootFolder"`
	MinimumAvailability string  `json:"minimumAvailability"`
	Tags                []int64 `json:"tags"`
}

// ListRadarrServers handles GET /settings/radarr.
func (h *MediaServerHandler) ListRadarrServers(w http.ResponseWriter, r *http.Request) {
	servers, err := h.Servers.ListRadarrServers(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, servers)
}

// CreateRadarrServer handles POST /settings/radarr.
func (h *MediaServerHandler) CreateRadarrServer(w http.ResponseWriter, r *http.Request) {
	var req radarrServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Hostname == "" || req.APIKey == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	minAvailability := req.MinimumAvailability
	if minAvailability == "" {
		minAvailability = "released"
	}

	server, err := h.Servers.CreateRadarrServer(r.Context(), db.RadarrServer{
		Name: req.Name, Hostname: req.Hostname, Port: req.Port, UseSSL: req.UseSSL,
		URLBase: req.URLBase, APIKey: req.APIKey, Is4K: req.Is4K, IsDefault: req.IsDefault,
		QualityProfileID: req.QualityProfileID, RootFolder: req.RootFolder,
		MinimumAvailability: minAvailability, Tags: req.Tags,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, server)
}

// DeleteRadarrServer handles DELETE /settings/radarr/{id}.
func (h *MediaServerHandler) DeleteRadarrServer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid server id")
		return
	}

	switch err := h.Servers.DeleteRadarrServer(r.Context(), id); {
	case errors.Is(err, db.ErrMediaServerNotFound):
		writeJSONError(w, http.StatusNotFound, "server not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type testConnectionRequest struct {
	Hostname string  `json:"hostname"`
	Port     int     `json:"port"`
	UseSSL   bool    `json:"useSsl"`
	URLBase  *string `json:"urlBase"`
	APIKey   string  `json:"apiKey"`
}

func (req testConnectionRequest) serverConfig() mediaservers.ServerConfig {
	urlBase := ""
	if req.URLBase != nil {
		urlBase = *req.URLBase
	}
	return mediaservers.ServerConfig{Hostname: req.Hostname, Port: req.Port, UseSSL: req.UseSSL, URLBase: urlBase, APIKey: req.APIKey}
}

// TestRadarrConnection handles POST /settings/radarr/test -- validates a server's
// reachability/API key before it's ever saved.
func (h *MediaServerHandler) TestRadarrConnection(w http.ResponseWriter, r *http.Request) {
	var req testConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	client := mediaservers.NewRadarrClient(req.serverConfig().BaseURL(), req.APIKey)
	if err := client.GetSystemStatus(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type sonarrServerRequest struct {
	Name              string  `json:"name"`
	Hostname          string  `json:"hostname"`
	Port              int     `json:"port"`
	UseSSL            bool    `json:"useSsl"`
	URLBase           *string `json:"urlBase"`
	APIKey            string  `json:"apiKey"`
	Is4K              bool    `json:"is4k"`
	IsDefault         bool    `json:"isDefault"`
	QualityProfileID  int64   `json:"qualityProfileId"`
	LanguageProfileID *int64  `json:"languageProfileId"`
	RootFolder        string  `json:"rootFolder"`
	SeriesType        string  `json:"seriesType"`
	SeasonFolder      bool    `json:"seasonFolder"`
	Tags              []int64 `json:"tags"`
}

// ListSonarrServers handles GET /settings/sonarr.
func (h *MediaServerHandler) ListSonarrServers(w http.ResponseWriter, r *http.Request) {
	servers, err := h.Servers.ListSonarrServers(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, servers)
}

// CreateSonarrServer handles POST /settings/sonarr.
func (h *MediaServerHandler) CreateSonarrServer(w http.ResponseWriter, r *http.Request) {
	var req sonarrServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Hostname == "" || req.APIKey == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	seriesType := req.SeriesType
	if seriesType == "" {
		seriesType = "standard"
	}

	server, err := h.Servers.CreateSonarrServer(r.Context(), db.SonarrServer{
		Name: req.Name, Hostname: req.Hostname, Port: req.Port, UseSSL: req.UseSSL,
		URLBase: req.URLBase, APIKey: req.APIKey, Is4K: req.Is4K, IsDefault: req.IsDefault,
		QualityProfileID: req.QualityProfileID, LanguageProfileID: req.LanguageProfileID,
		RootFolder: req.RootFolder, SeriesType: seriesType, SeasonFolder: req.SeasonFolder, Tags: req.Tags,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, server)
}

// DeleteSonarrServer handles DELETE /settings/sonarr/{id}.
func (h *MediaServerHandler) DeleteSonarrServer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid server id")
		return
	}

	switch err := h.Servers.DeleteSonarrServer(r.Context(), id); {
	case errors.Is(err, db.ErrMediaServerNotFound):
		writeJSONError(w, http.StatusNotFound, "server not found")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// TestSonarrConnection handles POST /settings/sonarr/test.
func (h *MediaServerHandler) TestSonarrConnection(w http.ResponseWriter, r *http.Request) {
	var req testConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	client := mediaservers.NewSonarrClient(req.serverConfig().BaseURL(), req.APIKey)
	if err := client.GetSystemStatus(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
