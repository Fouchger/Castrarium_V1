// Original Castrarium work, not a port -- Gotify's own `/message` push endpoint is a public,
// documented third-party API (https://gotify.net/api-docs), not part of any upstream project's
// own source. #197/#231.
package notifications

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

type gotifyPayload struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	Priority int    `json:"priority"`
}

// GotifyAgent sends notifications to a self-hosted Gotify server via its POST /message endpoint,
// authenticated by an application token in the query string (Gotify's own documented scheme --
// it has no header-based alternative).
type GotifyAgent struct {
	endpointURL string
	priority    int
	httpClient  *http.Client
}

// NewGotifyAgent builds a GotifyAgent targeting serverURL (e.g. "https://gotify.example.com")
// with appToken, sending every notification at priority (Gotify's own 0-10 scale; a client UI
// typically highlights 4+ as urgent).
func NewGotifyAgent(serverURL, appToken string, priority int) *GotifyAgent {
	endpoint := strings.TrimRight(serverURL, "/") + "/message?token=" + url.QueryEscape(appToken)
	return &GotifyAgent{endpointURL: endpoint, priority: priority, httpClient: http.DefaultClient}
}

// Send posts n to the configured Gotify server. POST <serverURL>/message?token=<appToken>.
func (a *GotifyAgent) Send(ctx context.Context, n Notification) error {
	payload := gotifyPayload{Title: n.Subject, Message: n.Message, Priority: a.priority}
	return postJSON(ctx, a.httpClient, a.endpointURL, payload, nil)
}
