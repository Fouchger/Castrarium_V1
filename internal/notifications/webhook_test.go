package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebhookAgent_Send(t *testing.T) {
	var gotAuth string
	var gotBody webhookPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewWebhookAgent(server.URL, "Bearer secret-token")
	err := agent.Send(context.Background(), Notification{
		Event: EventIssueResolved, Subject: "Audio out of sync", Extra: map[string]string{"Resolved By": "admin"},
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if gotAuth != "Bearer secret-token" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "Bearer secret-token")
	}
	if gotBody.NotificationType != string(EventIssueResolved) {
		t.Errorf("NotificationType = %q, want %q", gotBody.NotificationType, EventIssueResolved)
	}
	if gotBody.Extra["Resolved By"] != "admin" {
		t.Errorf("Extra[Resolved By] = %q, want %q", gotBody.Extra["Resolved By"], "admin")
	}
}

func TestWebhookAgent_Send_NoAuthHeaderWhenNotConfigured(t *testing.T) {
	var gotAuth string
	var sawAuthHeader bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, sawAuthHeader = r.Header.Get("Authorization"), r.Header.Get("Authorization") != ""
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	agent := NewWebhookAgent(server.URL, "")
	if err := agent.Send(context.Background(), Notification{Subject: "X"}); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if sawAuthHeader {
		t.Errorf("Authorization header = %q, want none when authHeader isn't configured", gotAuth)
	}
}
