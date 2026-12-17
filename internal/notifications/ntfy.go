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

// NtfyAgent sends notifications to an ntfy.sh topic.
type NtfyAgent struct {
	serverURL  string
	topic      string
	httpClient *http.Client
}

// NewNtfyAgent builds an NtfyAgent targeting serverURL and topic.
func NewNtfyAgent(serverURL, topic string) *NtfyAgent {
	return &NtfyAgent{
		serverURL:  strings.TrimRight(serverURL, "/"),
		topic:      topic,
		httpClient: http.DefaultClient,
	}
}

// Send posts n to the configured ntfy server.
func (a *NtfyAgent) Send(ctx context.Context, n Notification) error {
	payload := ntfyPayload{
		Topic:   a.topic,
		Title:   n.Subject,
		Message: n.Message,
	}
	return postJSON(ctx, a.httpClient, a.serverURL, payload, nil)
}
