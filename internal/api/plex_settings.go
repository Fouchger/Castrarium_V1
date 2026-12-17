// Original Castrarium work -- not a port. #125's Plex settings tab: a read-only status view over
// the Plex *server* connection (CASTRARIUM_PLEX_SERVER_HOSTNAME/PORT/USE_SSL/TOKEN), which
// internal/auth.PlexServerClient (#123) already talks to for the Discover "Recently Added" row.
// This is a status check, not a config editor -- the connection settings themselves stay
// env-var-only, same secrets posture as MetadataProvidersHandler.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
)

// PlexLibraryStatus is one library as reported by GET /settings/plex.
type PlexLibraryStatus struct {
	Title string `json:"title"`
	Type  string `json:"type"`
}

// PlexSettingsInfo is what GET /settings/plex returns.
type PlexSettingsInfo struct {
	// Configured reports whether CASTRARIUM_PLEX_SERVER_HOSTNAME and _TOKEN are both set.
	Configured bool `json:"configured"`
	// Reachable is only meaningful when Configured -- whether the configured server actually
	// answered. Zero-value (false) when !Configured.
	Reachable bool `json:"reachable"`
	// Error is the reachability failure, if any (never the token).
	Error     string              `json:"error,omitempty"`
	Libraries []PlexLibraryStatus `json:"libraries,omitempty"`
}

// PlexSettingsHandler exposes #125's Plex settings tab over HTTP. Must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), same as every other /settings/* route.
type PlexSettingsHandler struct {
	// Client is nil when no Plex server is configured.
	Client *auth.PlexServerClient
}

// Get handles GET /settings/plex: live-checks the configured server every call (same
// live-on-every-load posture as #123's Recently Added, not a persisted/cached status), since this
// is an admin-only, low-traffic settings read, not a hot path.
func (h *PlexSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h.Client == nil {
		writeJSON(w, http.StatusOK, PlexSettingsInfo{Configured: false})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	libraries, err := h.Client.GetLibraries(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, PlexSettingsInfo{Configured: true, Reachable: false, Error: err.Error()})
		return
	}

	statuses := make([]PlexLibraryStatus, 0, len(libraries))
	for _, lib := range libraries {
		statuses = append(statuses, PlexLibraryStatus{Title: lib.Title, Type: lib.Type})
	}
	writeJSON(w, http.StatusOK, PlexSettingsInfo{Configured: true, Reachable: true, Libraries: statuses})
}
