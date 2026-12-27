package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
)

// grabberTorznabPort is the grabber service's published Torznab port (see
// docker-compose.yml's grabber.ports) — fixed, like qbittorrent's WebUI
// port default, so the frontend can build a ready-to-copy URL without a
// second settings round-trip.
const grabberTorznabPort = 7070

// handleGetGrabberTorznabSettings implements GET
// /api/v1/settings/grabber/torznab: the API key Settings > Grabber >
// Torznab shows, generating one on first call (see
// grabber.EnsureTorznabAPIKey) rather than requiring a separate setup
// step — this is what makes "configure an indexer once, everything else
// just works" true for the Torznab-server endpoint (#388).
func (s *Server) handleGetGrabberTorznabSettings(w http.ResponseWriter, r *http.Request) {
	key, err := db.EnsureGrabberTorznabAPIKey(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the Torznab API key.")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		APIKey string `json:"apiKey"`
		Port   int    `json:"port"`
	}{APIKey: key, Port: grabberTorznabPort})
}

// handleListCrossSeedMatches implements GET
// /api/v1/settings/grabber/crossseed: the cross-seed engine's (#389) match
// history for Settings > Grabber > Cross-seed.
func (s *Server) handleListCrossSeedMatches(w http.ResponseWriter, r *http.Request) {
	matches, err := db.ListCrossSeedMatches(r.Context(), s.DB, 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve cross-seed history.")
		return
	}
	if matches == nil {
		matches = []db.CrossSeedMatch{}
	}
	writeJSON(w, http.StatusOK, matches)
}
