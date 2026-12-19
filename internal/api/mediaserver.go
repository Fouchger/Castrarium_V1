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
	// #267: both default false/nil on the Go zero value, matching Seerr's own
	// preventSearch-off/externalUrl-unset defaults when a request body omits them.
	PreventSearch bool    `json:"preventSearch"`
	ExternalURL   *string `json:"externalUrl"`
	TagRequests   bool    `json:"tagRequests"`
	// SyncEnabled (#299): gates internal/mediasync's radarr-scan job for this server.
	SyncEnabled bool `json:"syncEnabled"`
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
		PreventSearch: req.PreventSearch, ExternalURL: req.ExternalURL, TagRequests: req.TagRequests,
		SyncEnabled: req.SyncEnabled,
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

// radarrTestConnectionResult is what a successful TestRadarrConnection returns -- #266: the
// admin's Add/Edit Radarr form uses these to populate its Quality Profile/Root Folder/Tags
// dropdowns, matching Seerr's own RadarrTestResponse shape
// (src/components/Settings/SettingsServices, read this session).
type radarrTestConnectionResult struct {
	OK          bool                                `json:"ok"`
	Error       string                              `json:"error,omitempty"`
	Profiles    []mediaservers.RadarrQualityProfile `json:"profiles,omitempty"`
	RootFolders []mediaservers.RadarrRootFolder     `json:"rootFolders,omitempty"`
	Tags        []mediaservers.RadarrTag            `json:"tags,omitempty"`
}

// TestRadarrConnection handles POST /settings/radarr/test -- validates a server's
// reachability/API key before it's ever saved, and (#266) returns its live quality
// profiles/root folders/tags for the add-server form's dropdowns.
func (h *MediaServerHandler) TestRadarrConnection(w http.ResponseWriter, r *http.Request) {
	var req testConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	client := mediaservers.NewRadarrClient(req.serverConfig().BaseURL(), req.APIKey)
	if err := client.GetSystemStatus(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, radarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}

	profiles, err := client.GetQualityProfiles(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, radarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	folders, err := client.GetRootFolders(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, radarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	tags, err := client.GetTags(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, radarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, radarrTestConnectionResult{OK: true, Profiles: profiles, RootFolders: folders, Tags: tags})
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
	// See radarrServerRequest's own doc comment -- same fields.
	PreventSearch bool    `json:"preventSearch"`
	ExternalURL   *string `json:"externalUrl"`
	TagRequests   bool    `json:"tagRequests"`
	// See db.SonarrServer.ActiveAnimeProfileID/etc.'s own doc comment -- same fields (#298).
	ActiveAnimeProfileID         *int64  `json:"activeAnimeProfileId"`
	ActiveAnimeLanguageProfileID *int64  `json:"activeAnimeLanguageProfileId"`
	ActiveAnimeDirectory         *string `json:"activeAnimeDirectory"`
	AnimeSeriesType              string  `json:"animeSeriesType"`
	AnimeTags                    []int64 `json:"animeTags"`
	// SyncEnabled (#299): gates internal/mediasync's sonarr-scan job for this server.
	SyncEnabled bool `json:"syncEnabled"`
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
	animeSeriesType := req.AnimeSeriesType
	if animeSeriesType == "" {
		animeSeriesType = "anime"
	}

	server, err := h.Servers.CreateSonarrServer(r.Context(), db.SonarrServer{
		Name: req.Name, Hostname: req.Hostname, Port: req.Port, UseSSL: req.UseSSL,
		URLBase: req.URLBase, APIKey: req.APIKey, Is4K: req.Is4K, IsDefault: req.IsDefault,
		QualityProfileID: req.QualityProfileID, LanguageProfileID: req.LanguageProfileID,
		RootFolder: req.RootFolder, SeriesType: seriesType, SeasonFolder: req.SeasonFolder, Tags: req.Tags,
		PreventSearch: req.PreventSearch, ExternalURL: req.ExternalURL, TagRequests: req.TagRequests,
		ActiveAnimeProfileID: req.ActiveAnimeProfileID, ActiveAnimeLanguageProfileID: req.ActiveAnimeLanguageProfileID,
		ActiveAnimeDirectory: req.ActiveAnimeDirectory, AnimeSeriesType: animeSeriesType, AnimeTags: req.AnimeTags,
		SyncEnabled: req.SyncEnabled,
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
// sonarrTestConnectionResult is TestSonarrConnection's success shape -- see
// radarrTestConnectionResult's own doc comment (#266).
type sonarrTestConnectionResult struct {
	OK               bool                                 `json:"ok"`
	Error            string                               `json:"error,omitempty"`
	Profiles         []mediaservers.SonarrQualityProfile  `json:"profiles,omitempty"`
	LanguageProfiles []mediaservers.SonarrLanguageProfile `json:"languageProfiles,omitempty"`
	RootFolders      []mediaservers.SonarrRootFolder      `json:"rootFolders,omitempty"`
	Tags             []mediaservers.SonarrTag             `json:"tags,omitempty"`
}

func (h *MediaServerHandler) TestSonarrConnection(w http.ResponseWriter, r *http.Request) {
	var req testConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	client := mediaservers.NewSonarrClient(req.serverConfig().BaseURL(), req.APIKey)
	if err := client.GetSystemStatus(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, sonarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}

	profiles, err := client.GetQualityProfiles(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, sonarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	languageProfiles, err := client.GetLanguageProfiles(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, sonarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	folders, err := client.GetRootFolders(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, sonarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	tags, err := client.GetTags(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, sonarrTestConnectionResult{OK: false, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, sonarrTestConnectionResult{
		OK: true, Profiles: profiles, LanguageProfiles: languageProfiles, RootFolders: folders, Tags: tags,
	})
}
