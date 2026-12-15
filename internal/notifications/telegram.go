// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/notifications/agents/telegram.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: plain text, not upstream's MarkdownV2 (with its mandatory character-escaping
// for every special character Telegram's MarkdownV2 parser reserves) -- escaping wrong is worse
// than not formatting at all (a malformed escape makes the whole message fail to send), and
// nothing here needs bold/italic badly enough to justify the complexity. Per-user/per-admin
// targeting (upstream notifies the requester's and every admin's own linked Telegram chat, not
// just one configured instance-wide chat) is out of scope -- this sends to one configured chat
// id only, matching the instance-wide "system" notification upstream also sends.
package notifications

import (
	"context"
	"net/http"
)

type telegramMessagePayload struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

const defaultTelegramBaseURL = "https://api.telegram.org/"

// TelegramAgent sends notifications to one Telegram chat via a bot.
type TelegramAgent struct {
	botToken   string
	chatID     string
	baseURL    string
	httpClient *http.Client
}

// NewTelegramAgent builds a TelegramAgent sending via botToken to chatID.
func NewTelegramAgent(botToken, chatID string) *TelegramAgent {
	return &TelegramAgent{botToken: botToken, chatID: chatID, baseURL: defaultTelegramBaseURL, httpClient: http.DefaultClient}
}

// Send posts n to the configured Telegram chat.
// POST <baseURL>bot<token>/sendMessage.
func (a *TelegramAgent) Send(ctx context.Context, n Notification) error {
	text := string(n.Event) + ": " + n.Subject
	if n.Message != "" {
		text += "\n" + n.Message
	}
	for name, value := range n.Extra {
		text += "\n" + name + ": " + value
	}
	if n.URL != "" {
		text += "\n" + n.URL
	}

	url := a.baseURL + "bot" + a.botToken + "/sendMessage"
	return postJSON(ctx, a.httpClient, url, telegramMessagePayload{ChatID: a.chatID, Text: text}, nil)
}
