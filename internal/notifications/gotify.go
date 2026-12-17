package notifications

import (
	"context"
	"net/http"
	"strings"
)

type gotifyPayload struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	Priority int    `json:"priority"`
}

// GotifyAgent sends notifications to a Gotify server via its /message endpoint.
type GotifyAgent struct {
	endpointURL string
	priority    int
	httpClient  *http.Client
}

// NewGotifyAgent builds a GotifyAgent targeting baseURL with appToken.
func NewGotifyAgent(baseURL, appToken string, priority int) *GotifyAgent {
	trimmed := strings.TrimRight(baseURL, "/")
	return &GotifyAgent{
		endpointURL: trimmed + "/message?token=" + appToken,
		priority:    priority,
		httpClient:  http.DefaultClient,
	}
}

// Send posts n to the configured Gotify server.
func (a *GotifyAgent) Send(ctx context.Context, n Notification) error {
	payload := gotifyPayload{
		Title:    n.Subject,
		Message:  n.Message,
		Priority: a.priority,
	}
	return postJSON(ctx, a.httpClient, a.endpointURL, payload, nil)
}
