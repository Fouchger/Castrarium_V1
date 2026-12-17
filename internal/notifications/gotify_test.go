package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGotifyAgentSend(t *testing.T) {
	var got gotifyPayload
	var gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.URL.Query().Get("token")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewGotifyAgent(srv.URL, "app-tok-123", 5)
	err := agent.Send(context.Background(), Notification{
		Event:   EventIndexerHealthIssue,
		Subject: "Indexer Unhealthy",
		Message: "Indexer XYZ failed health check",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotToken != "app-tok-123" || got.Title != "Indexer Unhealthy" || got.Priority != 5 {
		t.Fatalf("unexpected payload/token: token=%q payload=%+v", gotToken, got)
	}
}
