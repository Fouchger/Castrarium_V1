package cfsolver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStartInteractiveReturnsSessionID(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /interactive/start", func(w http.ResponseWriter, r *http.Request) {
		var body interactiveStartRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
			t.Fatalf("expected a non-empty url in the request body")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(interactiveStartResponse{SessionID: "abc123"})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("CFSOLVER_URL", server.URL)

	sessionID, err := StartInteractive(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("StartInteractive: %v", err)
	}
	if sessionID != "abc123" {
		t.Fatalf("expected sessionID %q, got %q", "abc123", sessionID)
	}
}

func TestStartInteractiveErrorsOnNonOKStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	t.Setenv("CFSOLVER_URL", server.URL)

	if _, err := StartInteractive(context.Background(), "https://example.com"); err == nil {
		t.Fatal("expected an error from a 503 response")
	}
}

func TestFinishInteractiveReturnsCookieAndUserAgent(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /interactive/{id}/finish", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "abc123" {
			t.Fatalf("expected session id %q, got %q", "abc123", r.PathValue("id"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(interactiveFinishResponse{
			Cookie:    "session=xyz; cf_clearance=zzz",
			UserAgent: "TestBrowser/1.0",
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("CFSOLVER_URL", server.URL)

	cookie, userAgent, err := FinishInteractive(context.Background(), "abc123")
	if err != nil {
		t.Fatalf("FinishInteractive: %v", err)
	}
	if cookie != "session=xyz; cf_clearance=zzz" || userAgent != "TestBrowser/1.0" {
		t.Fatalf("unexpected cookie/userAgent: %q / %q", cookie, userAgent)
	}
}

func TestFinishInteractiveErrorsWhenSessionNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	t.Setenv("CFSOLVER_URL", server.URL)

	if _, _, err := FinishInteractive(context.Background(), "missing"); err == nil {
		t.Fatal("expected an error for an unknown session id")
	}
}

func TestCancelInteractiveCallsDeleteOnTheRightPath(t *testing.T) {
	var gotMethod, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("CFSOLVER_URL", server.URL)

	if err := CancelInteractive(context.Background(), "abc123"); err != nil {
		t.Fatalf("CancelInteractive: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/interactive/abc123" {
		t.Fatalf("expected DELETE /interactive/abc123, got %s %s", gotMethod, gotPath)
	}
}

func TestInteractiveWebSocketURLConvertsHTTPSchemeToWS(t *testing.T) {
	t.Setenv("CFSOLVER_URL", "http://cfsolver:8191")
	if got, want := InteractiveWebSocketURL("abc123"), "ws://cfsolver:8191/interactive/abc123/ws"; got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestInteractiveWebSocketURLConvertsHTTPSSchemeToWSS(t *testing.T) {
	t.Setenv("CFSOLVER_URL", "https://cfsolver.example.com")
	if got, want := InteractiveWebSocketURL("abc123"), "wss://cfsolver.example.com/interactive/abc123/ws"; got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
