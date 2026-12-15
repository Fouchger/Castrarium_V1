// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/notifications/agents/discord.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: a single, simple embed (title/description/fields/timestamp) -- upstream's
// per-event embed color, i18n-translated field labels/locale selection, @mention building
// (per-user and per-role, validated against Discord's snowflake ID format), and webhook-thread
// targeting are all out of scope. The embed shape itself (the JSON fields TMDB/Discord expect)
// is faithfully ported; the content that fills it is Castrarium's own, simpler construction.
package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type discordEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type discordEmbed struct {
	Title       string              `json:"title,omitempty"`
	Description string              `json:"description,omitempty"`
	URL         string              `json:"url,omitempty"`
	Fields      []discordEmbedField `json:"fields,omitempty"`
	Thumbnail   *discordImage       `json:"thumbnail,omitempty"`
}

type discordImage struct {
	URL string `json:"url"`
}

type discordWebhookPayload struct {
	Username string         `json:"username,omitempty"`
	Embeds   []discordEmbed `json:"embeds"`
}

// DiscordAgent sends notifications to a Discord channel via an incoming webhook.
type DiscordAgent struct {
	webhookURL string
	username   string
	httpClient *http.Client
}

// NewDiscordAgent builds a DiscordAgent posting to webhookURL, identifying itself as username
// (Discord falls back to the webhook's own configured name if empty).
func NewDiscordAgent(webhookURL, username string) *DiscordAgent {
	return &DiscordAgent{webhookURL: webhookURL, username: username, httpClient: http.DefaultClient}
}

// Send posts n to the configured Discord webhook. POST <webhookURL>.
func (a *DiscordAgent) Send(ctx context.Context, n Notification) error {
	embed := discordEmbed{Title: string(n.Event) + ": " + n.Subject, Description: n.Message, URL: n.URL}
	for name, value := range n.Extra {
		embed.Fields = append(embed.Fields, discordEmbedField{Name: name, Value: value, Inline: true})
	}
	if n.Image != "" {
		embed.Thumbnail = &discordImage{URL: n.Image}
	}

	payload := discordWebhookPayload{Username: a.username, Embeds: []discordEmbed{embed}}
	return postJSON(ctx, a.httpClient, a.webhookURL, payload, nil)
}

func postJSON(ctx context.Context, client *http.Client, url string, payload any, headers map[string]string) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encoding notification payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("building notification request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sending notification: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("notification endpoint returned status %d", resp.StatusCode)
	}
	return nil
}
