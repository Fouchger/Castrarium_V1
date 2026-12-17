// Original Castrarium work -- not a port. #125's Metadata Providers settings tab: today this is
// just a TMDB configured-or-not status, since TMDB (internal/metadata) is the only metadata
// provider this app has at all -- this is the tab a second provider's own config would plug into
// later, not a placeholder for one that doesn't exist yet.
package api

import "net/http"

// MetadataProvidersInfo is what GET /settings/metadata-providers returns.
type MetadataProvidersInfo struct {
	// TMDBConfigured reports whether CASTRARIUM_TMDB_API_KEY is set -- never the key itself,
	// which stays env-var-only (migration 0007's own comment: secrets never live in a settings
	// table in plaintext, and the same posture applies here even though this isn't that table).
	TMDBConfigured bool `json:"tmdbConfigured"`
}

// MetadataProvidersHandler exposes #125's Metadata Providers settings tab over HTTP. Must be
// registered wrapped in RequirePermission(..., auth.PermissionManageSettings), same as every
// other /settings/* route -- it never checks that itself.
type MetadataProvidersHandler struct {
	// TMDBConfigured is computed once at startup from cfg.TMDBAPIKey != "" (internal/app) --
	// this handler never sees the key itself.
	TMDBConfigured bool
}

// Get handles GET /settings/metadata-providers.
func (h *MetadataProvidersHandler) Get(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, MetadataProvidersInfo{TMDBConfigured: h.TMDBConfigured})
}
