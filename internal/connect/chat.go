package connect

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const logoURL = "https://raw.githubusercontent.com/Fouchger/Castrarium/main/web/public/android-chrome-192x192.png"

func options(labels ...string) []Option {
	out := make([]Option, len(labels))
	for i, l := range labels {
		out[i] = Option{strings.ToLower(l[:1]) + strings.ReplaceAll(l[1:], " ", ""), l}
	}
	return out
}

func discordColor(e Event) int {
	switch e.Trigger {
	case OnDownload, OnImportComplete:
		return 0x27c24c
	case OnGrab, OnUpgrade, OnRename, OnSeriesAdd, OnMovieAdded, Test:
		return 0x7932a8
	case OnHealthRestored:
		return 0x27c24c
	case OnHealthIssue:
		if e.Health.Warning {
			return 0xffa500
		}
		return 0xf05050
	case OnSeriesDelete, OnMovieDelete, OnEpisodeFileDelete, OnMovieFileDelete:
		return 0xf05050
	}
	return 0xffa500
}

func discordEmbed(s Settings, e Event) map[string]any {
	choice := "onGrabFields"
	switch e.Trigger {
	case OnDownload, OnImportComplete:
		choice = "onImportFields"
	case OnManualInteractionRequired:
		choice = "onManualInteractionFields"
	}
	chosen := s.List(choice)
	has := func(name string) bool { return slices.Contains(chosen, name) }
	embed := map[string]any{
		"title":       e.Message,
		"description": "",
		"color":       discordColor(e),
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
		"author":      map[string]any{"name": cmpOr(s.Str("author"), "Castrarium"), "icon_url": logoURL},
	}
	var fields []map[string]any
	add := func(name, value string) {
		if value != "" {
			fields = append(fields, map[string]any{"name": name, "value": value, "inline": true})
		}
	}
	if m := e.Media; m != nil {
		if has("overview") {
			embed["description"] = m.Overview
		}
		if has("genres") {
			add("Genres", strings.Join(m.Genres, ", "))
		}
		if has("links") {
			var parts []string
			for _, l := range links(e, []string{"tmdb", "imdb", "trakt"}) {
				parts = append(parts, fmt.Sprintf("[%s](%s)", l.Label, l.URL))
			}
			add("Links", strings.Join(parts, " / "))
		}
		if has("poster") && m.PosterURL != "" {
			embed["thumbnail"] = map[string]any{"url": m.PosterURL}
		}
		if has("fanart") && m.FanartURL != "" {
			embed["image"] = map[string]any{"url": m.FanartURL}
		}
	}
	if r := e.Release; r != nil {
		if has("quality") {
			add("Quality", r.Quality)
		}
		if has("group") {
			add("Group", r.ReleaseGroup)
		}
		if has("size") && r.Size > 0 {
			add("Size", fmt.Sprintf("%.1f GB", float64(r.Size)/(1<<30)))
		}
		if has("release") {
			add("Release", r.Title)
		}
		if has("indexer") {
			add("Indexer", r.Indexer)
		}
	}
	if len(e.Files) > 0 {
		f := e.Files[0]
		if has("quality") && e.Release == nil {
			add("Quality", f.Quality)
		}
		if has("releaseGroup") {
			add("Release Group", f.ReleaseGroup)
		}
	}
	if e.Trigger == OnRename {
		var lines []string
		for _, f := range e.Files {
			lines = append(lines, filepath.Base(f.PreviousPath)+" → "+filepath.Base(f.Path))
		}
		embed["description"] = strings.Join(lines, "\n")
	}
	if len(fields) > 0 {
		embed["fields"] = fields
	}
	return embed
}

func cmpOr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func sendDiscord(ctx context.Context, s Settings, e Event) error {
	payload := map[string]any{"content": e.Title}
	if e.Trigger == Test {
		payload["content"] = fmt.Sprintf("Test message from Castrarium posted at %s", time.Now().Format(time.DateTime))
	} else {
		payload["embeds"] = []any{discordEmbed(s, e)}
	}
	if v := s.Str("username"); v != "" {
		payload["username"] = v
	}
	if v := s.Str("avatar"); v != "" {
		payload["avatar_url"] = v
	}
	return send(ctx, request{url: s.Str("webHookUrl"), json: payload})
}

func sendSlack(ctx context.Context, s Settings, e Event) error {
	color := "good"
	switch discordColor(e) {
	case 0xf05050:
		color = "danger"
	case 0xffa500:
		color = "warning"
	}
	payload := map[string]any{
		"text":     e.Title + ": " + e.Message,
		"username": s.Str("username"),
		"attachments": []any{map[string]any{
			"fallback": e.Message, "title": e.Media.title(), "text": e.Message, "color": color,
		}},
	}
	if icon := s.Str("icon"); strings.HasPrefix(icon, ":") {
		payload["icon_emoji"] = icon
	} else if icon != "" {
		payload["icon_url"] = icon
	}
	if v := s.Str("channel"); v != "" {
		payload["channel"] = v
	}
	return send(ctx, request{url: s.Str("webHookUrl"), json: payload})
}

func (m *Media) title() string {
	if m == nil {
		return "Castrarium"
	}
	return m.Title
}

func sendTelegram(ctx context.Context, s Settings, e Event) error {
	title := e.Title
	if s.Bool("includeAppNameInTitle") {
		title = e.BrandedTitle()
	}
	if s.Bool("includeInstanceNameInTitle") {
		title += " - Castrarium"
	}
	chosen := links(e, s.List("metadataLinks"))
	if e.Trigger == Test {
		chosen = []link{{"Castrarium", "https://github.com/Fouchger/Castrarium"}}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "<b>%s</b>\n%s\n", html.EscapeString(title), html.EscapeString(e.Message))
	for _, l := range chosen {
		fmt.Fprintf(&text, "<a href=\"%s\">%s</a>\n", l.URL, html.EscapeString(l.Label))
	}
	payload := map[string]any{
		"chat_id":              s.Str("chatId"),
		"parse_mode":           "HTML",
		"text":                 text.String(),
		"disable_notification": s.Bool("sendSilently"),
	}
	if topic := s.Int("topicId"); topic > 0 {
		payload["message_thread_id"] = topic
	}
	preview := map[string]any{"is_disabled": true}
	if wanted := s.Str("linkPreview"); wanted != "" && wanted != "none" {
		if l := links(e, []string{wanted}); len(l) > 0 {
			preview = map[string]any{"is_disabled": false, "url": l[0].URL}
		}
	}
	payload["link_preview_options"] = preview
	return send(ctx, request{url: "https://api.telegram.org/bot" + url.PathEscape(s.Str("botToken")) + "/sendmessage", json: payload})
}

func sendSignal(ctx context.Context, s Settings, e Event) error {
	if s.Str("senderNumber") == "" || s.Str("receiverId") == "" {
		return errors.New("sender number and receiver are required")
	}
	return send(ctx, request{
		url:  baseURL(s) + "/v2/send",
		user: s.Str("authUsername"), pass: s.Str("authPassword"),
		json: map[string]any{
			"message":    e.Title + "\n" + e.Message + "\n",
			"number":     s.Str("senderNumber"),
			"recipients": []string{s.Str("receiverId")},
		},
	})
}

func init() {
	fieldChoices := options("Overview", "Genres", "Quality", "Group", "Size", "Links", "Release", "Indexer", "Release Group", "Poster", "Fanart")
	everyField := make([]string, len(fieldChoices))
	for i, o := range fieldChoices {
		everyField[i] = o.Value.(string)
	}
	discordFields := func(name, label, event string) Field {
		return Field{Name: name, Label: label, Type: "multiselect", Options: fieldChoices, Default: everyField, Advanced: true,
			Help: "Change the fields that are passed in for this 'on " + event + "' notification"}
	}
	register(Provider{Implementation: "Discord", Name: "Discord", Link: "https://support.discordapp.com/hc/en-us/articles/228383668-Intro-to-Webhooks", send: sendDiscord, Fields: []Field{
		{Name: "webHookUrl", Label: "Webhook URL", Type: "password", Secret: true, Required: true, Help: "Discord channel webhook url"},
		{Name: "username", Label: "Username", Type: "text", Help: "The username to post as, defaults to Discord webhook default"},
		{Name: "avatar", Label: "Avatar", Type: "text", Help: "Change the avatar that is used for messages from this integration"},
		{Name: "author", Label: "Author", Type: "text", Help: "Override the embed author that shows for this notification. Blank is instance name"},
		discordFields("onGrabFields", "On Grab Fields", "grab"),
		discordFields("onImportFields", "On Import Fields", "import"),
		discordFields("onManualInteractionFields", "On Manual Interaction Fields", "manual interaction"),
	}})
	register(Provider{Implementation: "Slack", Name: "Slack", Link: "https://my.slack.com/services/new/incoming-webhook/", send: sendSlack, Fields: []Field{
		{Name: "webHookUrl", Label: "Webhook URL", Type: "password", Secret: true, Required: true, Help: "Slack channel webhook url", HelpLink: "https://my.slack.com/services/new/incoming-webhook/"},
		{Name: "username", Label: "Username", Type: "text", Required: true, Help: "Choose the username that this integration will post as"},
		{Name: "icon", Label: "Icon", Type: "text", Help: "Change the icon that is used for messages from this integration (Emoji or URL)", HelpLink: "http://www.emoji-cheat-sheet.com/"},
		{Name: "channel", Label: "Channel", Type: "text", Help: "Overrides the default channel for the incoming webhook (#other-channel)"},
	}})
	register(Provider{Implementation: "Telegram", Name: "Telegram", Link: "https://telegram.org/", send: sendTelegram, Fields: []Field{
		{Name: "botToken", Label: "Bot Token", Type: "password", Secret: true, Required: true, HelpLink: "https://core.telegram.org/bots"},
		{Name: "chatId", Label: "Chat ID", Type: "text", Required: true, Help: "You must start a conversation with the bot or add it to your group to receive messages", HelpLink: "http://stackoverflow.com/a/37396871/882971"},
		{Name: "topicId", Label: "Topic ID", Type: "text", Help: "Specify a Topic ID to send notifications to that topic. Leave blank to use the general topic (Supergroups only)", HelpLink: "https://stackoverflow.com/a/75178418"},
		{Name: "sendSilently", Label: "Send Silently", Type: "checkbox", Help: "Sends the message silently. Users will receive a notification with no sound"},
		{Name: "includeAppNameInTitle", Label: "Include App Name in Title", Type: "checkbox", Help: "Optionally prefix message title with Castrarium to differentiate notifications from different applications"},
		{Name: "includeInstanceNameInTitle", Label: "Include Instance Name in Title", Type: "checkbox", Help: "Optionally include Instance name in notification"},
		{Name: "metadataLinks", Label: "Metadata Links", Type: "multiselect", Options: linkOptions, Help: "Add a link to metadata for series and movies when sending notifications"},
		{Name: "linkPreview", Label: "Link Preview", Type: "select", Options: append([]Option{{"none", "None"}}, linkOptions...), Default: "none", Help: "Determine which link will be previewed in the Telegram notification. Choose 'None' to disable"},
	}})
	register(Provider{Implementation: "Signal", Name: "Signal", Link: "https://signal.org/", send: sendSignal, Fields: []Field{
		{Name: "host", Label: "Host", Type: "text", Required: true, Placeholder: "localhost"},
		{Name: "port", Label: "Port", Type: "number", Required: true, Default: 8080},
		{Name: "useSsl", Label: "Use SSL", Type: "checkbox", Help: "Connect over HTTPS instead of HTTP"},
		{Name: "senderNumber", Label: "Sender Number", Type: "password", Secret: true, Required: true, Help: "Phone number of the sender registered to signal-api"},
		{Name: "receiverId", Label: "Group ID / Phone Number", Type: "text", Required: true, Help: "Group ID / Phone Number of the receiver"},
		{Name: "authUsername", Label: "Username", Type: "text", Help: "Username used to authenticate requests toward signal-api"},
		{Name: "authPassword", Label: "Password", Type: "password", Secret: true, Help: "Password used to authenticate requests toward signal-api"},
	}})
}
