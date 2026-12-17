// Original Castrarium work, not a port -- ntfy.sh's own "publish as JSON" mode
// (https://docs.ntfy.sh/publish/#publish-as-json) is a public, documented third-party API, not
// part of any upstream project's own source. #197/#231.
package notifications

import (
	"context"
	"net/http"
	"strings"
)

type ntfyPayload struct {
	Topic   string `json:"topic"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// NtfyAgent sends notifications to an ntfy.sh topic, either the public ntfy.sh server or a
// self-hosted one.
type NtfyAgent struct {
	serverURL  string
	topic      string
	httpClient *http.Client
}

// NewNtfyAgent builds an NtfyAgent publishing topic to serverURL (e.g. "https://ntfy.sh", or a
// self-hosted server's own base URL).
func NewNtfyAgent(serverURL, topic string) *NtfyAgent {
	return &NtfyAgent{serverURL: strings.TrimRight(serverURL, "/"), topic: topic, httpClient: http.DefaultClient}
}

// Send posts n to the configured ntfy topic, JSON-encoded to the server root (ntfy's "publish
// as JSON" mode) rather than plain text to <serverURL>/<topic>, so Title isn't silently dropped
// into the message body.
func (a *NtfyAgent) Send(ctx context.Context, n Notification) error {
	payload := ntfyPayload{Topic: a.topic, Title: n.Subject, Message: n.Message}
	return postJSON(ctx, a.httpClient, a.serverURL, payload, nil)
}
