// Original Castrarium work -- not a port. #125's Network settings tab.
//
// Deliberately read-only, unlike real Seerr's own Network tab (which lets an admin edit
// hostname/port/SSL/trust-proxy live): this process's HTTP listener is bound once at startup
// (internal/server, from CASTRARIUM_HTTP_ADDR) with no reload mechanism, so an editable "port"
// field here could never actually take effect without a restart, and a bad value typed into it
// could look like it saved while doing nothing -- worse than not offering it. There's also no
// trust-proxy/CORS config to expose yet (this app has none, unlike Seerr). So this tab, like
// Metadata Providers and Plex, reports the env-var-configured values rather than editing them.
package api

import "net/http"

// NetworkSettingsInfo is what GET /settings/network returns.
type NetworkSettingsInfo struct {
	// HTTPAddr is CASTRARIUM_HTTP_ADDR, e.g. ":6949" -- the listen address this process actually
	// bound at startup, not something this endpoint can change.
	HTTPAddr string `json:"httpAddr"`
	// AppURL is CASTRARIUM_APP_URL, used to build password-reset links (internal/auth). Empty
	// means unset.
	AppURL string `json:"appUrl"`
}

// NetworkSettingsHandler exposes #125's Network settings tab over HTTP. Must be registered
// wrapped in RequirePermission(..., auth.PermissionManageSettings), same as every other
// /settings/* route.
type NetworkSettingsHandler struct {
	HTTPAddr string
	AppURL   string
}

// Get handles GET /settings/network.
func (h *NetworkSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, NetworkSettingsInfo{HTTPAddr: h.HTTPAddr, AppURL: h.AppURL})
}
