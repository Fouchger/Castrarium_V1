// The API of Settings > Connect (#542), Sonarr's /api/v3/notification.

package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/go-chi/chi/v5"
)

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	all, err := connect.List(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve connections.")
		return
	}
	for i := range all {
		all[i] = all[i].Redacted()
	}
	writeJSON(w, http.StatusOK, all)
}

func (s *Server) handleConnectionSchema(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, connect.Providers())
}

// connectionFromBody reads a connection, with the secrets the browser was
// never given put back.
func (s *Server) connectionFromBody(w http.ResponseWriter, r *http.Request, id int) (connect.Connection, bool) {
	var c connect.Connection
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return c, false
	}
	if id > 0 {
		c.ID = id
	}
	c.Name = strings.TrimSpace(c.Name)
	if c.Settings == nil {
		c.Settings = connect.Settings{}
	}
	var saved connect.Connection
	if c.ID > 0 {
		var err error
		if saved, err = connect.Get(r.Context(), s.DB, c.ID); err != nil {
			writeError(w, http.StatusNotFound, "Connection not found.")
			return c, false
		}
	}
	c.Unmask(saved)
	return c, true
}

func validConnection(w http.ResponseWriter, c connect.Connection) bool {
	problems := c.Validate()
	if len(problems) == 0 {
		return true
	}
	var messages []string
	for _, m := range problems {
		messages = append(messages, m)
	}
	slices.Sort(messages)
	writeError(w, http.StatusBadRequest, strings.Join(messages, ". ")+".")
	return false
}

func (s *Server) saveConnection(w http.ResponseWriter, r *http.Request, id, status int) {
	c, ok := s.connectionFromBody(w, r, id)
	if !ok {
		return
	}
	c.ID = id
	if !validConnection(w, c) {
		return
	}
	saved, err := connect.Save(r.Context(), s.DB, c)
	if err != nil {
		applog.Warnf("Connect", "saving %q: %v", c.Name, err)
		writeError(w, http.StatusInternalServerError, "Unable to save the connection.")
		return
	}
	writeJSON(w, status, saved.Redacted())
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	s.saveConnection(w, r, 0, http.StatusCreated)
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	s.saveConnection(w, r, id, http.StatusOK)
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if err := connect.Delete(r.Context(), s.DB, id); errors.Is(err, connect.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Connection not found.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to delete the connection.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request) {
	c, ok := s.connectionFromBody(w, r, 0)
	if !ok || !validConnection(w, c) {
		return
	}
	before := c.Settings.Str("accessToken")
	err := connect.Send(r.Context(), c, connect.TestEvent())
	if c.ID > 0 && c.Settings.Str("accessToken") != before {
		if saveErr := connect.SaveSettings(r.Context(), s.DB, c.ID, c.Settings); saveErr != nil {
			applog.Warnf("Connect", "%s: unable to keep the renewed token: %v", c.Name, saveErr)
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Unable to send test message: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleStartConnectionAuth begins a Trakt or Twitter sign-in.
func (s *Server) handleStartConnectionAuth(w http.ResponseWriter, r *http.Request) {
	c, ok := s.connectionFromBody(w, r, 0)
	if !ok {
		return
	}
	auth, err := connect.StartAuth(r.Context(), c)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Unable to start the sign-in: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, auth)
}

// handleFinishConnectionAuth returns the settings a finished sign-in gives.
func (s *Server) handleFinishConnectionAuth(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Connection connect.Connection `json:"connection"`
		State      string             `json:"state"`
		PIN        string             `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if body.Connection.ID > 0 {
		saved, err := connect.Get(r.Context(), s.DB, body.Connection.ID)
		if err != nil {
			writeError(w, http.StatusNotFound, "Connection not found.")
			return
		}
		body.Connection.Unmask(saved)
	}
	settings, err := connect.FinishAuth(r.Context(), body.Connection, body.State, body.PIN)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Unable to sign in: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleConnectionPlexServers lists the servers of the Plex account a token
// belongs to, for the Plex connection's Server list.
func (s *Server) handleConnectionPlexServers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID        int    `json:"id"`
		AuthToken string `json:"authToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if body.AuthToken == connect.Masked {
		saved, err := connect.Get(r.Context(), s.DB, body.ID)
		if err != nil || saved.Implementation != "PlexServer" {
			writeError(w, http.StatusNotFound, "Connection not found.")
			return
		}
		body.AuthToken = saved.Settings.Str("authToken")
	}
	if body.AuthToken == "" {
		writeError(w, http.StatusBadRequest, "Authenticate with Plex.tv first.")
		return
	}
	devices, err := plexapi.NewClient(body.AuthToken).GetDevices()
	if err != nil {
		writeError(w, http.StatusBadRequest, "Unable to list the servers of this Plex account.")
		return
	}
	type server struct {
		Name    string `json:"name"`
		Host    string `json:"host"`
		Port    int    `json:"port"`
		UseSSL  bool   `json:"useSsl"`
		IsLocal bool   `json:"local"`
	}
	out := []server{}
	for _, d := range devices {
		if !strings.Contains(d.Provides, "server") {
			continue
		}
		for _, c := range d.Connections {
			out = append(out, server{d.Name, c.Address, c.Port, c.Protocol == "https", c.Local == "1"})
		}
	}
	writeJSON(w, http.StatusOK, out)
}
