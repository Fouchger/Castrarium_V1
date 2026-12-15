// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/notifications/agents/slack.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: a header block plus (optionally) a text section and a fields section --
// upstream's i18n-translated field labels/locale selection, poster-image accessory, and
// "open in Seerr" action button are all out of scope. The block-kit JSON shape itself is
// faithfully ported.
package notifications

import (
	"context"
	"net/http"
)

type slackTextItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type slackEmbedField struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type slackBlock struct {
	Type   string            `json:"type"`
	Text   *slackTextItem    `json:"text,omitempty"`
	Fields []slackEmbedField `json:"fields,omitempty"`
}

type slackPayload struct {
	Text   string       `json:"text"`
	Blocks []slackBlock `json:"blocks"`
}

// SlackAgent sends notifications to a Slack channel via an incoming webhook.
type SlackAgent struct {
	webhookURL string
	httpClient *http.Client
}

// NewSlackAgent builds a SlackAgent posting to webhookURL.
func NewSlackAgent(webhookURL string) *SlackAgent {
	return &SlackAgent{webhookURL: webhookURL, httpClient: http.DefaultClient}
}

// Send posts n to the configured Slack webhook. POST <webhookURL>.
func (a *SlackAgent) Send(ctx context.Context, n Notification) error {
	blocks := []slackBlock{{Type: "header", Text: &slackTextItem{Type: "plain_text", Text: n.Subject}}}
	if n.Message != "" {
		blocks = append(blocks, slackBlock{Type: "section", Text: &slackTextItem{Type: "mrkdwn", Text: n.Message}})
	}

	var fields []slackEmbedField
	for name, value := range n.Extra {
		fields = append(fields, slackEmbedField{Type: "mrkdwn", Text: "*" + name + "*\n" + value})
	}
	if len(fields) > 0 {
		blocks = append(blocks, slackBlock{Type: "section", Fields: fields})
	}

	payload := slackPayload{Text: string(n.Event) + ": " + n.Subject, Blocks: blocks}
	return postJSON(ctx, a.httpClient, a.webhookURL, payload, nil)
}
