package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNtfyAgentSend(t *testing.T) {
	var got ntfyPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewNtfyAgent(srv.URL, "castrarium-alerts")
	err := agent.Send(context.Background(), Notification{
		Event:   EventIndexerGrab,
		Subject: "Release Grabbed",
		Message: "Grabbed release from Indexer A",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Topic != "castrarium-alerts" || got.Title != "Release Grabbed" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}
