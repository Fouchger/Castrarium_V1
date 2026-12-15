// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/notifications/agents/webhook.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: a fixed JSON schema, not upstream's admin-configurable, base64-encoded
// Handlebars-style template (with its own {{key}} substitution engine covering dozens of
// possible fields pulled from the User/Media/MediaRequest/Issue entities) -- there is no admin
// UI yet to build such a template through, and a fixed shape is a reasonable placeholder until
// one exists.
package notifications

import (
	"context"
	"net/http"
)

type webhookPayload struct {
	NotificationType string            `json:"notificationType"`
	Subject          string            `json:"subject"`
	Message          string            `json:"message,omitempty"`
	Image            string            `json:"image,omitempty"`
	URL              string            `json:"url,omitempty"`
	Extra            map[string]string `json:"extra,omitempty"`
}

// WebhookAgent posts a fixed-shape JSON payload to a generic webhook URL.
type WebhookAgent struct {
	url        string
	authHeader string
	httpClient *http.Client
}

// NewWebhookAgent builds a WebhookAgent posting to url, with an optional Authorization header
// value (empty means no Authorization header is sent).
func NewWebhookAgent(url, authHeader string) *WebhookAgent {
	return &WebhookAgent{url: url, authHeader: authHeader, httpClient: http.DefaultClient}
}

// Send posts n to the configured webhook URL. POST <url>.
func (a *WebhookAgent) Send(ctx context.Context, n Notification) error {
	payload := webhookPayload{NotificationType: string(n.Event), Subject: n.Subject, Message: n.Message, Image: n.Image, URL: n.URL, Extra: n.Extra}

	var headers map[string]string
	if a.authHeader != "" {
		headers = map[string]string{"Authorization": a.authHeader}
	}
	return postJSON(ctx, a.httpClient, a.url, payload, headers)
}
