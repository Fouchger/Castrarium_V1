package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
)

// 13city.yml's login: method: cookie (#431) makes it a real
// SupportsInteractiveLogin candidate; btdirectory.yml has no login block
// at all (#437's infohash-to-magnet proof), so it's a real rejection case.
const (
	cookieLoginCatalogID = "13city"
	noLoginCatalogID     = "btdirectory"
)

func TestHandleStartInteractiveLoginRejectsUnknownCatalogID(t *testing.T) {
	s := &Server{}
	r := chi.NewRouter()
	r.Post("/interactive-login/start", s.handleStartInteractiveLogin)

	req := httptest.NewRequest(http.MethodPost, "/interactive-login/start", strings.NewReader(`{"catalogId":"does-not-exist"}`))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for an unknown catalog id, got %d", rr.Code)
	}
}

func TestHandleStartInteractiveLoginRejectsNonCookieLogin(t *testing.T) {
	s := &Server{}
	r := chi.NewRouter()
	r.Post("/interactive-login/start", s.handleStartInteractiveLogin)

	req := httptest.NewRequest(http.MethodPost, "/interactive-login/start", strings.NewReader(`{"catalogId":"`+noLoginCatalogID+`"}`))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a definition that doesn't use login:method:cookie, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleStartInteractiveLoginStartsASessionForACookieLoginDefinition(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			URL string `json:"url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.URL == "" {
			t.Fatalf("expected a non-empty url in the start request")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sessionId": "abc123"})
	}))
	defer sidecar.Close()
	t.Setenv("CFSOLVER_URL", sidecar.URL)

	s := &Server{}
	r := chi.NewRouter()
	r.Post("/interactive-login/start", s.handleStartInteractiveLogin)

	req := httptest.NewRequest(http.MethodPost, "/interactive-login/start", strings.NewReader(`{"catalogId":"`+cookieLoginCatalogID+`"}`))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var out interactiveLoginStartResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.SessionID != "abc123" {
		t.Fatalf("expected sessionId %q, got %q", "abc123", out.SessionID)
	}
}

func TestHandleFinishInteractiveLoginProxiesSidecarResponse(t *testing.T) {
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/finish") {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"cookie": "a=b", "userAgent": "UA/1"})
	}))
	defer sidecar.Close()
	t.Setenv("CFSOLVER_URL", sidecar.URL)

	s := &Server{}
	r := chi.NewRouter()
	r.Post("/interactive-login/{sessionId}/finish", s.handleFinishInteractiveLogin)

	req := httptest.NewRequest(http.MethodPost, "/interactive-login/abc123/finish", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var out interactiveLoginFinishResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.Cookie != "a=b" || out.UserAgent != "UA/1" {
		t.Fatalf("unexpected response: %+v", out)
	}
}

func TestHandleCancelInteractiveLoginAlwaysReturnsOK(t *testing.T) {
	// Best-effort: the user is closing the dialog, so an unreachable
	// sidecar shouldn't surface as an error in the UI.
	s := &Server{}
	r := chi.NewRouter()
	r.Delete("/interactive-login/{sessionId}", s.handleCancelInteractiveLogin)
	t.Setenv("CFSOLVER_URL", "http://127.0.0.1:1")

	req := httptest.NewRequest(http.MethodDelete, "/interactive-login/abc123", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 even when the sidecar is unreachable, got %d", rr.Code)
	}
}

// TestHandleInteractiveLoginStreamRelaysBothDirections exercises the
// actual bidirectional proxy: a fake sidecar sends one binary "frame", and
// the test (standing in for the browser) sends one JSON "input event"
// back -- both must cross through handleInteractiveLoginStream unchanged.
func TestHandleInteractiveLoginStreamRelaysBothDirections(t *testing.T) {
	received := make(chan []byte, 1)
	sidecarUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	sidecarMux := http.NewServeMux()
	sidecarMux.HandleFunc("/interactive/abc123/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := sidecarUpgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("sidecar upgrade: %v", err)
			return
		}
		defer conn.Close()
		if err := conn.WriteMessage(websocket.BinaryMessage, []byte("fake-jpeg-frame")); err != nil {
			t.Errorf("sidecar write: %v", err)
			return
		}
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		received <- data
	})
	sidecarServer := httptest.NewServer(sidecarMux)
	defer sidecarServer.Close()
	t.Setenv("CFSOLVER_URL", sidecarServer.URL)

	s := &Server{}
	r := chi.NewRouter()
	r.Get("/interactive-login/{sessionId}/ws", s.handleInteractiveLoginStream)
	appServer := httptest.NewServer(r)
	defer appServer.Close()

	wsURL := "ws" + strings.TrimPrefix(appServer.URL, "http") + "/interactive-login/abc123/ws"
	browserConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial app server: %v", err)
	}
	defer browserConn.Close()

	_, frame, err := browserConn.ReadMessage()
	if err != nil {
		t.Fatalf("read relayed frame: %v", err)
	}
	if string(frame) != "fake-jpeg-frame" {
		t.Fatalf("expected relayed frame %q, got %q", "fake-jpeg-frame", frame)
	}

	inputEvent := `{"type":"mouse_move","x":1,"y":2}`
	if err := browserConn.WriteMessage(websocket.TextMessage, []byte(inputEvent)); err != nil {
		t.Fatalf("write input event: %v", err)
	}

	select {
	case data := <-received:
		if string(data) != inputEvent {
			t.Fatalf("expected relayed input event %q, got %q", inputEvent, data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the sidecar to receive the relayed input event")
	}
}
