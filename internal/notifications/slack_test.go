package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSlackAgent_Send(t *testing.T) {
	var got slackPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decoding webhook body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewSlackAgent(server.URL)
	err := agent.Send(context.Background(), Notification{
		Event: EventIssueCreated, Subject: "Audio out of sync", Message: "see timestamp 1:02:00",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if len(got.Blocks) < 2 {
		t.Fatalf("Blocks = %d, want at least 2 (header + section)", len(got.Blocks))
	}
	if got.Blocks[0].Type != "header" || got.Blocks[0].Text.Text != "Audio out of sync" {
		t.Errorf("Blocks[0] = %+v, want a header block with the subject", got.Blocks[0])
	}
}
