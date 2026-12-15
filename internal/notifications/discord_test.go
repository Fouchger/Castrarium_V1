package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscordAgent_Send(t *testing.T) {
	var got discordWebhookPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decoding webhook body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	agent := NewDiscordAgent(server.URL, "Castrarium")
	err := agent.Send(context.Background(), Notification{
		Event: EventMediaPending, Subject: "Example Movie", Message: "requested by alice",
		Extra: map[string]string{"Requested By": "alice"},
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if got.Username != "Castrarium" {
		t.Errorf("Username = %q, want %q", got.Username, "Castrarium")
	}
	if len(got.Embeds) != 1 {
		t.Fatalf("Embeds = %d, want 1", len(got.Embeds))
	}
	if got.Embeds[0].Description != "requested by alice" {
		t.Errorf("Embeds[0].Description = %q, want %q", got.Embeds[0].Description, "requested by alice")
	}
}

func TestDiscordAgent_Send_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	agent := NewDiscordAgent(server.URL, "")
	if err := agent.Send(context.Background(), Notification{Subject: "X"}); err == nil {
		t.Fatal("Send() error = nil, want non-nil for a 500 response")
	}
}
