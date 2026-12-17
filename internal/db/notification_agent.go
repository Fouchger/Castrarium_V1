// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/settings/index.ts's NotificationAgentConfig shape (enabled + options), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NotificationAgentType identifies a configured outbound notification provider.
type NotificationAgentType string

const (
	NotificationAgentDiscord  NotificationAgentType = "discord"
	NotificationAgentSlack    NotificationAgentType = "slack"
	NotificationAgentTelegram NotificationAgentType = "telegram"
	NotificationAgentWebhook  NotificationAgentType = "webhook"
	// Gotify/Ntfy (#197/#231) need no migration -- agent_type is a plain string column keyed by
	// its own unique constraint, not a Postgres enum, so a new type's row is simply created on
	// its first Upsert.
	NotificationAgentGotify NotificationAgentType = "gotify"
	NotificationAgentNtfy   NotificationAgentType = "ntfy"
)

// NotificationAgentConfig is one agent's admin-configured settings. Options holds whatever
// fields that agent type needs (e.g. "webhookUrl", "botToken", "chatId") -- deliberately a loose
// map rather than a type per agent, since this is a settings-storage concern, not a typed
// domain model.
type NotificationAgentConfig struct {
	Type      NotificationAgentType `json:"type"`
	Enabled   bool                  `json:"enabled"`
	Options   map[string]string     `json:"options"`
	UpdatedAt time.Time             `json:"updatedAt"`
}

// ErrNotificationAgentNotFound is returned by NotificationAgentRepository's lookups when no row
// matches.
var ErrNotificationAgentNotFound = errors.New("notification agent not found")

// NotificationAgentRepository is Castrarium's only access path to the notification_agents
// table.
type NotificationAgentRepository struct {
	pool *pgxpool.Pool
}

// NewNotificationAgentRepository builds a NotificationAgentRepository backed by pool.
func NewNotificationAgentRepository(pool *pgxpool.Pool) *NotificationAgentRepository {
	return &NotificationAgentRepository{pool: pool}
}

// GetByType looks up agentType's configuration. Returns ErrNotificationAgentNotFound if it's
// never been configured (never saved via Upsert).
func (r *NotificationAgentRepository) GetByType(ctx context.Context, agentType NotificationAgentType) (*NotificationAgentConfig, error) {
	row := r.pool.QueryRow(ctx, `SELECT agent_type, enabled, options, updated_at FROM notification_agents WHERE agent_type = $1`, agentType)
	return scanNotificationAgent(row)
}

// ListEnabled lists every agent configuration with enabled = true.
func (r *NotificationAgentRepository) ListEnabled(ctx context.Context) ([]*NotificationAgentConfig, error) {
	rows, err := r.pool.Query(ctx, `SELECT agent_type, enabled, options, updated_at FROM notification_agents WHERE enabled = true`)
	if err != nil {
		return nil, fmt.Errorf("querying enabled notification agents: %w", err)
	}
	defer rows.Close()

	var agents []*NotificationAgentConfig
	for rows.Next() {
		a, err := scanNotificationAgent(rows)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading enabled notification agents: %w", err)
	}
	return agents, nil
}

// Upsert creates or replaces agentType's configuration.
func (r *NotificationAgentRepository) Upsert(ctx context.Context, cfg NotificationAgentConfig) (*NotificationAgentConfig, error) {
	options, err := json.Marshal(cfg.Options)
	if err != nil {
		return nil, fmt.Errorf("encoding notification agent options: %w", err)
	}

	const stmt = `
		INSERT INTO notification_agents (agent_type, enabled, options, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (agent_type) DO UPDATE SET enabled = $2, options = $3, updated_at = now()
		RETURNING agent_type, enabled, options, updated_at`

	row := r.pool.QueryRow(ctx, stmt, cfg.Type, cfg.Enabled, options)
	return scanNotificationAgent(row)
}

func scanNotificationAgent(row pgx.Row) (*NotificationAgentConfig, error) {
	var a NotificationAgentConfig
	var options []byte
	err := row.Scan(&a.Type, &a.Enabled, &options, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotificationAgentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning notification agent row: %w", err)
	}
	if err := json.Unmarshal(options, &a.Options); err != nil {
		return nil, fmt.Errorf("decoding notification agent options: %w", err)
	}
	return &a, nil
}
