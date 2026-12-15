package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTelegramAgent_Send(t *testing.T) {
	var gotPath string
	var gotBody telegramMessagePayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewTelegramAgent("faketoken", "12345")
	agent.baseURL = server.URL + "/"

	err := agent.Send(context.Background(), Notification{Event: EventMediaAvailable, Subject: "New Movie", Message: "now available"})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if !strings.Contains(gotPath, "faketoken") || !strings.HasSuffix(gotPath, "/sendMessage") {
		t.Errorf("path = %q, want it to contain the bot token and end in /sendMessage", gotPath)
	}
	if gotBody.ChatID != "12345" {
		t.Errorf("ChatID = %q, want %q", gotBody.ChatID, "12345")
	}
	if !strings.Contains(gotBody.Text, "New Movie") || !strings.Contains(gotBody.Text, "now available") {
		t.Errorf("Text = %q, want it to contain the subject and message", gotBody.Text)
	}
}
