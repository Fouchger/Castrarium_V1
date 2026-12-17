package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGotifyAgent_Send(t *testing.T) {
	var gotToken string
	var gotBody gotifyPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/message" {
			t.Errorf("path = %q, want /message", r.URL.Path)
		}
		gotToken = r.URL.Query().Get("token")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewGotifyAgent(server.URL, "app-tok-123", 5)
	err := agent.Send(context.Background(), Notification{Event: EventIndexerHealthIssue, Subject: "Indexer Unhealthy", Message: "Indexer XYZ failed its health check"})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if gotToken != "app-tok-123" {
		t.Errorf("token query param = %q, want %q", gotToken, "app-tok-123")
	}
	if gotBody.Title != "Indexer Unhealthy" || gotBody.Message != "Indexer XYZ failed its health check" || gotBody.Priority != 5 {
		t.Errorf("payload = %+v, want title/message set and priority 5", gotBody)
	}
}

func TestGotifyAgent_Send_TrimsTrailingSlashAndEscapesToken(t *testing.T) {
	var gotPath, gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.URL.Query().Get("token")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewGotifyAgent(server.URL+"/", "tok with spaces", 0)
	if err := agent.Send(context.Background(), Notification{}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if gotPath != "/message" {
		t.Errorf("path = %q, want /message (no double slash from a trailing-slash base URL)", gotPath)
	}
	if gotToken != "tok with spaces" {
		t.Errorf("token query param = %q, want %q (decoded back from its escaped form)", gotToken, "tok with spaces")
	}
}
