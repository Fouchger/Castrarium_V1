package cfsolver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// interactiveStartRequest/interactiveStartResponse/interactiveFinishResponse
// mirror cfsolver-py's app/main.py Pydantic models for its own
// /interactive/... endpoints (#481/#439) -- a separate, stateful surface
// from the stateless /v1 FlareSolverr contract above, since a human-solved
// login needs a session that survives several calls.
type interactiveStartRequest struct {
	URL string `json:"url"`
}

type interactiveStartResponse struct {
	SessionID string `json:"sessionId"`
}

type interactiveFinishResponse struct {
	Cookie    string `json:"cookie"`
	UserAgent string `json:"userAgent"`
}

// StartInteractive asks the sidecar to open targetURL in a fresh headless
// Firefox session that stays alive until FinishInteractive or
// CancelInteractive is called, for a human to drive through the stream at
// InteractiveWebSocketURL -- solving a CAPTCHA-gated login by hand instead
// of pasting a cookie copied out of their own browser's DevTools.
func StartInteractive(ctx context.Context, targetURL string) (sessionID string, err error) {
	body, err := json.Marshal(interactiveStartRequest{URL: targetURL})
	if err != nil {
		return "", fmt.Errorf("cfsolver: marshal interactive start request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, solverURL()+"/interactive/start", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("cfsolver: build interactive start request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("cfsolver: calling sidecar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cfsolver: interactive start %s: sidecar returned %s", targetURL, resp.Status)
	}
	var out interactiveStartResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("cfsolver: decode interactive start response: %w", err)
	}
	return out.SessionID, nil
}

// FinishInteractive reads back the session's cookie jar, serialized as the
// same raw "name=value; name2=value2" string a human would paste from
// their own browser's DevTools -- so it drops straight into a cookie-login
// indexer's Config["cookie"] exactly as internal/cardigann/login.go's
// parseCookieHeader() already expects -- and tears the session down.
func FinishInteractive(ctx context.Context, sessionID string) (cookie, userAgent string, err error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, solverURL()+"/interactive/"+sessionID+"/finish", nil)
	if err != nil {
		return "", "", fmt.Errorf("cfsolver: build interactive finish request: %w", err)
	}
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", "", fmt.Errorf("cfsolver: calling sidecar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("cfsolver: interactive finish %s: sidecar returned %s", sessionID, resp.Status)
	}
	var out interactiveFinishResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", fmt.Errorf("cfsolver: decode interactive finish response: %w", err)
	}
	return out.Cookie, out.UserAgent, nil
}

// CancelInteractive abandons a session -- the user closed the dialog
// without finishing -- so the sidecar frees its Firefox process right
// away rather than waiting out its own idle timeout.
func CancelInteractive(ctx context.Context, sessionID string) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, solverURL()+"/interactive/"+sessionID, nil)
	if err != nil {
		return fmt.Errorf("cfsolver: build interactive cancel request: %w", err)
	}
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("cfsolver: calling sidecar: %w", err)
	}
	defer resp.Body.Close()
	return nil
}

// InteractiveWebSocketURL is the sidecar's own stream address for a
// session. A browser can't dial it directly -- cfsolver has no `ports:`
// mapping in docker-compose.yml, only reachable from other containers on
// the compose network -- so internal/httpapi's own WebSocket handler
// dials this and relays frames to/from the browser's connection to
// Castrarium's own server instead.
func InteractiveWebSocketURL(sessionID string) string {
	wsBase := strings.Replace(strings.Replace(solverURL(), "https://", "wss://", 1), "http://", "ws://", 1)
	return wsBase + "/interactive/" + sessionID + "/ws"
}
