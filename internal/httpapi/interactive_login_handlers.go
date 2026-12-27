package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/cfsolver"
)

// interactiveLoginUpgrader upgrades the browser's connection at
// GET /api/v1/indexer/interactive-login/{sessionId}/ws. CheckOrigin always
// allows: this route sits behind auth.RequirePermission(PermissionAdmin)
// in server.go, same as every other indexer-config endpoint, and the
// browser only ever dials it same-origin from Castrarium's own frontend.
var interactiveLoginUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type interactiveLoginStartRequest struct {
	CatalogID string `json:"catalogId"`
}

type interactiveLoginStartResponse struct {
	SessionID string `json:"sessionId"`
}

type interactiveLoginFinishResponse struct {
	Cookie    string `json:"cookie"`
	UserAgent string `json:"userAgent"`
}

// handleStartInteractiveLogin implements POST
// /api/v1/indexer/interactive-login/start: opens a human-driven browser
// session on the chosen definition's own site (#481/#439), for the Edit
// Indexer modal's "Solve login interactively" button.
func (s *Server) handleStartInteractiveLogin(w http.ResponseWriter, r *http.Request) {
	var body interactiveLoginStartRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	def, err := cardigann.LoadByID(body.CatalogID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Unknown catalog entry.")
		return
	}
	if !cardigann.SupportsInteractiveLogin(def) {
		writeError(w, http.StatusBadRequest, "This indexer's login doesn't support the interactive solve flow.")
		return
	}
	if len(def.Links) == 0 {
		writeError(w, http.StatusInternalServerError, "This indexer's definition has no site URL.")
		return
	}
	sessionID, err := cfsolver.StartInteractive(r.Context(), def.Links[0])
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to start an interactive session: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, interactiveLoginStartResponse{SessionID: sessionID})
}

// handleFinishInteractiveLogin implements POST
// /api/v1/indexer/interactive-login/{sessionId}/finish: reads back the
// session's cookie jar, serialized as the same raw "name=value; ..."
// string a human would otherwise paste out of their own browser's
// DevTools, and tears the session down.
func (s *Server) handleFinishInteractiveLogin(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	cookie, userAgent, err := cfsolver.FinishInteractive(r.Context(), sessionID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to finish the interactive session: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, interactiveLoginFinishResponse{Cookie: cookie, UserAgent: userAgent})
}

// handleCancelInteractiveLogin implements DELETE
// /api/v1/indexer/interactive-login/{sessionId}: the user closed the
// dialog without finishing, so free the sidecar's Firefox process now
// instead of waiting out its own idle timeout.
func (s *Server) handleCancelInteractiveLogin(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	_ = cfsolver.CancelInteractive(r.Context(), sessionID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleInteractiveLoginStream implements GET
// /api/v1/indexer/interactive-login/{sessionId}/ws: a bidirectional relay
// between the browser's WebSocket and the sidecar's own
// /interactive/{sessionId}/ws, which the browser can't dial directly --
// cfsolver has no `ports:` mapping in docker-compose.yml, only reachable
// from other containers on the compose network. Screenshot frames flow
// sidecar -> browser; mouse/keyboard events flow browser -> sidecar.
func (s *Server) handleInteractiveLoginStream(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")

	browserConn, err := interactiveLoginUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer browserConn.Close()

	sidecarConn, _, err := websocket.DefaultDialer.DialContext(r.Context(), cfsolver.InteractiveWebSocketURL(sessionID), nil)
	if err != nil {
		_ = browserConn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "sidecar unreachable"))
		return
	}
	defer sidecarConn.Close()

	// Either side's goroutine returning (its ReadMessage errored, usually
	// because the other end closed) is "the session is over": the deferred
	// Close() calls above then unblock whichever ReadMessage the other
	// goroutine is still waiting on.
	done := make(chan struct{}, 2)
	go func() { _ = copyWebSocketMessages(sidecarConn, browserConn); done <- struct{}{} }()
	go func() { _ = copyWebSocketMessages(browserConn, sidecarConn); done <- struct{}{} }()
	<-done
}

func copyWebSocketMessages(src, dst *websocket.Conn) error {
	for {
		messageType, data, err := src.ReadMessage()
		if err != nil {
			return err
		}
		if err := dst.WriteMessage(messageType, data); err != nil {
			return err
		}
	}
}
