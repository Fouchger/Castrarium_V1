// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/notifications/index.ts's NotificationManager (fan-out to every enabled agent;
// per-call try/catch-and-log, never letting one agent's failure affect another or bubble up to
// the caller), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: no per-event-type filtering (upstream's settings.types bitmask, letting an
// admin pick exactly which events each agent receives) and no per-user notification targeting
// (upstream's UserSettings-driven "also notify this specific admin/requester") -- every enabled
// agent receives every event sent through it. A real, tracked gap (the issue's own acceptance
// criteria calls out per-user targeting as upstream's UserSettings/UserPushSubscription-driven
// feature), not a silent drop; worth revisiting once there's a UI for an admin or user to pick
// their own preferences through.
package notifications

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
)

// ErrAgentNotConfigured is returned by SendTest when cfg's options don't have what that agent
// type needs (the same check buildAgent already makes before Send is ever attempted).
var ErrAgentNotConfigured = errors.New("this agent is missing required configuration")

// Manager fans a Notification out to every enabled, configured agent.
type Manager struct {
	agents *db.NotificationAgentRepository
	logger *slog.Logger
}

// NewManager builds a Manager. A nil logger defaults to slog.Default().
func NewManager(agents *db.NotificationAgentRepository, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{agents: agents, logger: logger}
}

// Send fans n out to every enabled agent. A single agent's failure is logged and does not
// affect the others, or the caller -- notification delivery must never block or fail the real
// operation (approving a request, reporting an issue) that triggered it.
func (m *Manager) Send(ctx context.Context, n Notification) {
	configs, err := m.agents.ListEnabled(ctx)
	if err != nil {
		m.logger.Error("listing enabled notification agents", "error", err)
		return
	}

	for _, cfg := range configs {
		agent, ok := buildAgent(cfg)
		if !ok {
			continue
		}
		if err := agent.Send(ctx, n); err != nil {
			m.logger.Error("sending notification", "agentType", cfg.Type, "event", n.Event, "error", err)
		}
	}
}

// SendTest builds an agent directly from cfg's options (without requiring it be saved or
// enabled first) and sends one test notification through it -- the admin settings UI's "send
// test notification" action (#95), using the EventTest event agent.go's own doc comment already
// reserved for this. Returns ErrAgentNotConfigured if cfg's options are incomplete for its type.
func (m *Manager) SendTest(ctx context.Context, cfg db.NotificationAgentConfig) error {
	agent, ok := buildAgent(&cfg)
	if !ok {
		return ErrAgentNotConfigured
	}
	return agent.Send(ctx, Notification{
		Event:   EventTest,
		Subject: "Test Notification",
		Message: "This is a test notification from Castrarium.",
	})
}

func buildAgent(cfg *db.NotificationAgentConfig) (Agent, bool) {
	switch cfg.Type {
	case db.NotificationAgentDiscord:
		if cfg.Options["webhookUrl"] == "" {
			return nil, false
		}
		return NewDiscordAgent(cfg.Options["webhookUrl"], cfg.Options["username"]), true
	case db.NotificationAgentSlack:
		if cfg.Options["webhookUrl"] == "" {
			return nil, false
		}
		return NewSlackAgent(cfg.Options["webhookUrl"]), true
	case db.NotificationAgentTelegram:
		if cfg.Options["botToken"] == "" || cfg.Options["chatId"] == "" {
			return nil, false
		}
		return NewTelegramAgent(cfg.Options["botToken"], cfg.Options["chatId"]), true
	case db.NotificationAgentWebhook:
		if cfg.Options["url"] == "" {
			return nil, false
		}
		return NewWebhookAgent(cfg.Options["url"], cfg.Options["authHeader"]), true
	case db.NotificationAgentGotify:
		if cfg.Options["serverUrl"] == "" || cfg.Options["appToken"] == "" {
			return nil, false
		}
		priority, _ := strconv.Atoi(cfg.Options["priority"]) // empty/invalid -> 0, Gotify's own default
		return NewGotifyAgent(cfg.Options["serverUrl"], cfg.Options["appToken"], priority), true
	case db.NotificationAgentNtfy:
		if cfg.Options["serverUrl"] == "" || cfg.Options["topic"] == "" {
			return nil, false
		}
		return NewNtfyAgent(cfg.Options["serverUrl"], cfg.Options["topic"]), true
	default:
		return nil, false
	}
}
