package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/db"
)

// handleListIrcDefinitions implements GET
// /api/v1/settings/grabber/irc: every configured IRC tracker, for
// Settings > Grabber > IRC Trackers (#391).
func (s *Server) handleListIrcDefinitions(w http.ResponseWriter, r *http.Request) {
	defs, err := db.ListIrcDefinitions(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve IRC trackers.")
		return
	}
	if defs == nil {
		defs = []db.IrcDefinition{}
	}
	writeJSON(w, http.StatusOK, defs)
}

// handleCreateIrcDefinition implements POST /api/v1/settings/grabber/irc.
func (s *Server) handleCreateIrcDefinition(w http.ResponseWriter, r *http.Request) {
	var d db.IrcDefinition
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if d.Name == "" || d.Server == "" || d.Port == 0 || d.Channel == "" || d.Nick == "" || d.AnnouncePattern == "" {
		writeError(w, http.StatusBadRequest, "name, server, port, channel, nick and announcePattern are required.")
		return
	}
	d.Enabled = true
	id, err := db.CreateIrcDefinition(r.Context(), s.DB, d)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create the IRC tracker.")
		return
	}
	d.ID = id
	writeJSON(w, http.StatusCreated, d)
}

// handleDeleteIrcDefinition implements DELETE
// /api/v1/settings/grabber/irc/{id}.
func (s *Server) handleDeleteIrcDefinition(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if err := db.DeleteIrcDefinition(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove the IRC tracker.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleListIrcFilters implements GET
// /api/v1/settings/grabber/irc/{id}/filters.
func (s *Server) handleListIrcFilters(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	filters, err := db.ListIrcFilters(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve filters.")
		return
	}
	if filters == nil {
		filters = []db.IrcFilter{}
	}
	writeJSON(w, http.StatusOK, filters)
}

// handleCreateIrcFilter implements POST
// /api/v1/settings/grabber/irc/{id}/filters.
func (s *Server) handleCreateIrcFilter(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var f db.IrcFilter
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if f.Name == "" || f.Category == "" {
		writeError(w, http.StatusBadRequest, "name and category are required.")
		return
	}
	f.IrcDefinitionID = id
	f.Enabled = true
	filterID, err := db.CreateIrcFilter(r.Context(), s.DB, f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create the filter.")
		return
	}
	f.ID = filterID
	writeJSON(w, http.StatusCreated, f)
}

// handleDeleteIrcFilter implements DELETE
// /api/v1/settings/grabber/irc/{id}/filters/{filterId}.
func (s *Server) handleDeleteIrcFilter(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "filterId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if err := db.DeleteIrcFilter(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove the filter.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
