package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNtfyAgent_Send(t *testing.T) {
	var gotBody ntfyPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Errorf("path = %q, want / (publish-as-JSON posts to the server root, not /<topic>)", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewNtfyAgent(server.URL, "castrarium-alerts")
	err := agent.Send(context.Background(), Notification{Event: EventIndexerGrab, Subject: "Release Grabbed", Message: "Grabbed release from Indexer A"})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if gotBody.Topic != "castrarium-alerts" || gotBody.Title != "Release Grabbed" || gotBody.Message != "Grabbed release from Indexer A" {
		t.Errorf("payload = %+v, want topic/title/message all set", gotBody)
	}
}
