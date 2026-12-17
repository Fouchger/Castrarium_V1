// Original Castrarium work -- not a port. #125's About settings tab: the one tab of that issue
// with no upstream Seerr equivalent worth adapting (its About tab also surfaces update-check
// state Castrarium doesn't have, #44's own request-quota config, and other fields out of scope
// here) -- just enough for an admin to see what's actually running.
package api

import (
	"net/http"
	"runtime"
)

// AboutInfo is what GET /settings/about returns.
type AboutInfo struct {
	Version    string `json:"version"`
	GoVersion  string `json:"goVersion"`
	RepoURL    string `json:"repoUrl"`
	LicenseURL string `json:"licenseUrl"`
}

// AboutHandler exposes #125's About settings tab over HTTP. Must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), same as every other /settings/* route
// -- it never checks that itself.
type AboutHandler struct {
	// Version is the running build's version -- cmd/castrarium's own version var, itself set at
	// build time via -ldflags (see that file's doc comment), "dev" for a plain `go build`/`go run`.
	Version string
}

// Get handles GET /settings/about.
func (h *AboutHandler) Get(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, AboutInfo{
		Version:    h.Version,
		GoVersion:  runtime.Version(),
		RepoURL:    "https://github.com/Fouchger/Castrarium",
		LicenseURL: "https://github.com/Fouchger/Castrarium/blob/main/LICENSE",
	})
}
