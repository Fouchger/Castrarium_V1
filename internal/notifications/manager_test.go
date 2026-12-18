package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
)

func TestBuildAgent(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *db.NotificationAgentConfig
		wantNil bool
	}{
		{"discord with webhook url", &db.NotificationAgentConfig{Type: db.NotificationAgentDiscord, Options: map[string]string{"webhookUrl": "https://discord.example/hook"}}, false},
		{"discord without webhook url", &db.NotificationAgentConfig{Type: db.NotificationAgentDiscord, Options: map[string]string{}}, true},
		{"slack with webhook url", &db.NotificationAgentConfig{Type: db.NotificationAgentSlack, Options: map[string]string{"webhookUrl": "https://slack.example/hook"}}, false},
		{"slack without webhook url", &db.NotificationAgentConfig{Type: db.NotificationAgentSlack, Options: map[string]string{}}, true},
		{"telegram fully configured", &db.NotificationAgentConfig{Type: db.NotificationAgentTelegram, Options: map[string]string{"botToken": "t", "chatId": "c"}}, false},
		{"telegram missing chat id", &db.NotificationAgentConfig{Type: db.NotificationAgentTelegram, Options: map[string]string{"botToken": "t"}}, true},
		{"webhook with url", &db.NotificationAgentConfig{Type: db.NotificationAgentWebhook, Options: map[string]string{"url": "https://example.com/hook"}}, false},
		{"webhook without url", &db.NotificationAgentConfig{Type: db.NotificationAgentWebhook, Options: map[string]string{}}, true},
		{"gotify fully configured", &db.NotificationAgentConfig{Type: db.NotificationAgentGotify, Options: map[string]string{"serverUrl": "https://gotify.example", "appToken": "tok", "priority": "5"}}, false},
		{"gotify missing app token", &db.NotificationAgentConfig{Type: db.NotificationAgentGotify, Options: map[string]string{"serverUrl": "https://gotify.example"}}, true},
		{"ntfy fully configured", &db.NotificationAgentConfig{Type: db.NotificationAgentNtfy, Options: map[string]string{"serverUrl": "https://ntfy.sh", "topic": "castrarium"}}, false},
		{"ntfy missing topic", &db.NotificationAgentConfig{Type: db.NotificationAgentNtfy, Options: map[string]string{"serverUrl": "https://ntfy.sh"}}, true},
		{"unknown agent type", &db.NotificationAgentConfig{Type: "unknown-provider", Options: map[string]string{}}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent, ok := buildAgent(tt.cfg)
			if gotNil := !ok; gotNil != tt.wantNil {
				t.Errorf("buildAgent() ok = %v, want ok = %v", ok, !tt.wantNil)
			}
			if ok && agent == nil {
				t.Error("buildAgent() returned ok = true with a nil agent")
			}
		})
	}
}

func TestManager_SendTest(t *testing.T) {
	var gotBody webhookPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	m := NewManager(nil, nil)
	err := m.SendTest(context.Background(), db.NotificationAgentConfig{
		Type: db.NotificationAgentWebhook, Options: map[string]string{"url": server.URL},
	})
	if err != nil {
		t.Fatalf("SendTest() returned error: %v", err)
	}
	if gotBody.NotificationType != string(EventTest) {
		t.Errorf("NotificationType = %q, want %q", gotBody.NotificationType, EventTest)
	}
}

func TestManager_SendTest_NotConfigured(t *testing.T) {
	m := NewManager(nil, nil)
	err := m.SendTest(context.Background(), db.NotificationAgentConfig{Type: db.NotificationAgentDiscord, Options: map[string]string{}})
	if !errors.Is(err, ErrAgentNotConfigured) {
		t.Errorf("SendTest() with no webhook url = %v, want ErrAgentNotConfigured", err)
	}
}
