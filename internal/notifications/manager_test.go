package notifications

import (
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
		{"unknown agent type", &db.NotificationAgentConfig{Type: "gotify", Options: map[string]string{}}, true},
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
