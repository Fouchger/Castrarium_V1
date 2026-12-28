package connect

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

func sendApprise(ctx context.Context, s Settings, e Event) error {
	payload := map[string]any{"title": e.BrandedTitle(), "body": e.Message, "type": cmpOr(s.Str("notificationType"), "info")}
	target := strings.TrimRight(s.Str("serverUrl"), "/ ") + "/notify"
	if key := s.Str("configurationKey"); key != "" {
		target += "/" + url.PathEscape(key)
	} else {
		payload["urls"] = strings.Join(s.List("statelessUrls"), ",")
	}
	if tags := s.List("tags"); len(tags) > 0 {
		payload["tag"] = strings.Join(tags, ",")
	}
	if s.Bool("includePoster") && e.Media != nil && e.Media.PosterURL != "" {
		payload["attachment"] = e.Media.PosterURL
	}
	return send(ctx, request{url: target, json: payload, user: s.Str("authUsername"), pass: s.Str("authPassword")})
}

func sendGotify(ctx context.Context, s Settings, e Event) error {
	message := e.Message
	extras := map[string]any{}
	if m := e.Media; m != nil && s.Bool("includePoster") && m.PosterURL != "" {
		message += "\r![](" + m.PosterURL + ")"
		extras["client::display"] = map[string]any{"contentType": "text/markdown"}
		extras["client::notification"] = map[string]any{"bigImageUrl": m.PosterURL}
	}
	if chosen := links(e, s.List("metadataLinks")); len(chosen) > 0 {
		for _, l := range chosen {
			message += "\n[" + l.Label + "](" + l.URL + ")"
		}
		extras["client::display"] = map[string]any{"contentType": "text/markdown"}
		if preferred := links(e, []string{s.Str("preferredMetadataLink")}); len(preferred) > 0 {
			extras["client::notification"] = map[string]any{"click": map[string]any{"url": preferred[0].URL}}
		}
	}
	return send(ctx, request{
		url:   strings.TrimRight(s.Str("server"), "/") + "/message",
		query: url.Values{"token": {s.Str("appToken")}},
		json:  map[string]any{"title": e.BrandedTitle(), "message": message, "priority": s.Int("priority"), "extras": extras},
	})
}

func sendJoin(ctx context.Context, s Settings, e Event) error {
	query := url.Values{
		"apikey": {s.Str("apiKey")}, "title": {e.BrandedTitle()}, "text": {e.Message},
		"icon": {logoURL}, "priority": {cmpOr(s.Str("priority"), "0")},
	}
	switch {
	case s.Str("deviceNames") != "":
		query.Set("deviceNames", s.Str("deviceNames"))
	case s.Str("deviceIds") != "":
		query.Set("deviceIds", s.Str("deviceIds"))
	default:
		query.Set("deviceId", "group.all")
	}
	body, err := do(ctx, request{url: "https://joinjoaomgcd.appspot.com/_ah/api/messaging/v1/sendPush", query: query})
	if err != nil {
		return err
	}
	var result struct {
		Success      bool   `json:"success"`
		ErrorMessage string `json:"errorMessage"`
	}
	if json.Unmarshal(body, &result) != nil || !result.Success {
		return errors.New(cmpOr(result.ErrorMessage, "Join did not accept the notification"))
	}
	return nil
}

func sendNtfy(ctx context.Context, s Settings, e Event) error {
	server := strings.TrimRight(cmpOr(s.Str("serverUrl"), "https://ntfy.sh"), "/")
	query := url.Values{"title": {e.BrandedTitle()}, "message": {e.Message}, "priority": {cmpOr(s.Str("priority"), "3")}, "icon": {logoURL}}
	if tags := s.List("tags"); len(tags) > 0 {
		query.Set("tags", strings.Join(tags, ","))
	}
	if click := s.Str("clickUrl"); click != "" {
		query.Set("click", click)
	}
	headers := s.Pairs("headers")
	if token := s.Str("accessToken"); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	var failed error
	for _, topic := range s.List("topics") {
		r := request{method: "POST", url: server + "/" + url.PathEscape(topic), query: query, headers: headers}
		if s.Str("accessToken") == "" {
			r.user, r.pass = s.Str("username"), s.Str("password")
		}
		failed = errors.Join(failed, send(ctx, r))
	}
	return failed
}

func sendProwl(ctx context.Context, s Settings, e Event) error {
	return send(ctx, request{url: "https://api.prowlapp.com/publicapi/add", form: url.Values{
		"apikey": {s.Str("apiKey")}, "application": {"Castrarium"}, "event": {e.Title},
		"description": {e.Message}, "priority": {cmpOr(s.Str("priority"), "0")},
	}})
}

func sendPushbullet(ctx context.Context, s Settings, e Event) error {
	push := func(key, value string) error {
		form := url.Values{"type": {"note"}, "title": {e.BrandedTitle()}, "body": {e.Message}}
		if key != "" {
			form.Set(key, value)
		}
		if sender := s.Str("senderId"); sender != "" {
			form.Set("source_device_iden", sender)
		}
		return send(ctx, request{url: "https://api.pushbullet.com/v2/pushes", form: form, user: s.Str("apiKey")})
	}
	channels, devices := s.List("channelTags"), s.List("deviceIds")
	var failed error
	for _, c := range channels {
		failed = errors.Join(failed, push("channel_tag", c))
	}
	for _, d := range devices {
		key := "device_iden"
		if strings.Trim(d, "0123456789") == "" {
			key = "device_id"
		}
		failed = errors.Join(failed, push(key, d))
	}
	if len(channels) == 0 && len(devices) == 0 {
		return push("", "")
	}
	return failed
}

func sendPushcut(ctx context.Context, s Settings, e Event) error {
	payload := map[string]any{"title": e.Title, "text": e.Message, "isTimeSensitive": s.Bool("timeSensitive")}
	if s.Bool("includePoster") && e.Media != nil && e.Media.PosterURL != "" {
		payload["image"] = e.Media.PosterURL
	}
	actions := []any{}
	for _, l := range links(e, s.List("metadataLinks")) {
		actions = append(actions, map[string]string{"name": l.Label, "url": l.URL})
	}
	payload["actions"] = actions
	return send(ctx, request{
		url:     "https://api.pushcut.io/v1/notifications/" + url.PathEscape(s.Str("notificationName")),
		headers: map[string]string{"API-Key": s.Str("apiKey")}, json: payload,
	})
}

// encryptPushover is Pushover's end-to-end encryption: the gzipped text in
// AES-256-CBC, the initialisation vector before it and an HMAC after.
func encryptPushover(text string, key []byte) (string, error) {
	var zipped bytes.Buffer
	z := gzip.NewWriter(&zipped)
	if _, err := z.Write([]byte(text)); err != nil {
		return "", err
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	data := zipped.Bytes()
	pad := aes.BlockSize - len(data)%aes.BlockSize
	data = append(data, bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, aes.BlockSize+len(data))
	if _, err := rand.Read(out[:aes.BlockSize]); err != nil {
		return "", err
	}
	cipher.NewCBCEncrypter(block, out[:aes.BlockSize]).CryptBlocks(out[aes.BlockSize:], data)
	mac := hmac.New(sha256.New, key)
	mac.Write(out)
	return base64.StdEncoding.EncodeToString(mac.Sum(out)), nil
}

func sendPushover(ctx context.Context, s Settings, e Event) error {
	title, message := e.Title, e.Message
	form := url.Values{"token": {s.Str("apiKey")}, "user": {s.Str("userKey")}, "device": {strings.Join(s.List("devices"), ",")}}
	if hexKey := s.Str("encryptionKey"); hexKey != "" {
		key, err := hex.DecodeString(hexKey)
		if err != nil || len(key) != 32 {
			return errors.New("the encryption key must be 64 hexadecimal characters")
		}
		if title, err = encryptPushover(title, key); err != nil {
			return err
		}
		if message, err = encryptPushover(message, key); err != nil {
			return err
		}
		form.Set("encrypted", "1")
	}
	form.Set("title", title)
	form.Set("message", message)
	priority := cmpOr(s.Str("priority"), "0")
	form.Set("priority", priority)
	if priority == "2" {
		form.Set("retry", s.Str("retry"))
		form.Set("expire", s.Str("expire"))
	}
	if s.Int("ttl") > 0 {
		form.Set("ttl", s.Str("ttl"))
	}
	if sound := s.Str("sound"); sound != "" {
		form.Set("sound", sound)
	}
	return send(ctx, request{url: "https://api.pushover.net/1/messages.json", form: form})
}

func sendPushsafer(ctx context.Context, s Settings, e Event) error {
	form := url.Values{
		"k": {s.Str("apiKey")}, "t": {e.BrandedTitle()}, "m": {e.Message},
		"d": {strings.Join(s.List("deviceIds"), "|")}, "pr": {cmpOr(s.Str("priority"), "0")},
	}
	if s.Str("priority") == "2" {
		form.Set("re", s.Str("retry"))
		form.Set("ex", s.Str("expire"))
	}
	for field, name := range map[string]string{"sound": "s", "vibration": "v", "icon": "i", "iconColor": "c"} {
		if v := s.Str(field); v != "" {
			form.Set(name, v)
		}
	}
	body, err := do(ctx, request{url: "https://www.pushsafer.com/api", form: form})
	if err != nil {
		return err
	}
	var result struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	if json.Unmarshal(body, &result) == nil && result.Status != 1 {
		return errors.New(cmpOr(result.Error, "Pushsafer did not accept the notification"))
	}
	return nil
}

func sendSimplepush(ctx context.Context, s Settings, e Event) error {
	return send(ctx, request{url: "https://api.simplepush.io/send", form: url.Values{
		"key": {s.Str("key")}, "event": {s.Str("event")}, "title": {e.BrandedTitle()}, "msg": {e.Message},
	}})
}

// Notifiarr reads the same payload as a webhook, at the endpoint of the app
// whose events these are.
func sendNotifiarr(ctx context.Context, s Settings, e Event) error {
	app := "sonarr"
	if e.Kind == Movie {
		app = "radarr"
	}
	return send(ctx, request{
		url:     "https://notifiarr.com/api/v1/notification/" + app,
		headers: map[string]string{"X-API-Key": s.Str("apiKey")}, json: webhookPayload(e),
	})
}

func priorities(values []int, labels ...string) []Option {
	out := make([]Option, len(values))
	for i, v := range values {
		out[i] = Option{v, labels[i]}
	}
	return out
}

func init() {
	apiKey := func(help, link string) Field {
		return Field{Name: "apiKey", Label: "API Key", Type: "password", Secret: true, Required: true, Help: help, HelpLink: link}
	}
	register(Provider{Implementation: "Apprise", Name: "Apprise", Link: "https://github.com/caronc/apprise", send: sendApprise, Fields: []Field{
		{Name: "serverUrl", Label: "Apprise Server URL", Type: "text", Required: true, Placeholder: "http://localhost:8000", Help: "Apprise server URL, including http(s):// and port if needed", HelpLink: "https://github.com/caronc/apprise-api"},
		{Name: "configurationKey", Label: "Apprise Configuration Key", Type: "password", Secret: true, Help: "Configuration Key for the Persistent Storage Solution. Leave empty if Stateless URLs is used.", HelpLink: "https://github.com/caronc/apprise-api#persistent-storage-solution"},
		{Name: "statelessUrls", Label: "Apprise Stateless URLs", Type: "tags", Secret: true, Help: "One or more URLs separated by commas identifying where the notification should be sent to. Leave empty if Persistent Storage is used.", HelpLink: "https://github.com/caronc/apprise#productivity-based-notifications"},
		{Name: "notificationType", Label: "Apprise Notification Type", Type: "select", Options: []Option{{"info", "Info"}, {"success", "Success"}, {"warning", "Warning"}, {"failure", "Failure"}}, Default: "info"},
		{Name: "tags", Label: "Apprise Tags", Type: "tags", Help: "Optionally notify only those tagged accordingly."},
		{Name: "includePoster", Label: "Include Poster", Type: "checkbox", Help: "Include poster in message"},
		{Name: "authUsername", Label: "Username", Type: "text", Help: "HTTP Basic Auth Username"},
		{Name: "authPassword", Label: "Password", Type: "password", Secret: true, Help: "HTTP Basic Auth Password"},
	}})
	register(Provider{Implementation: "Gotify", Name: "Gotify", Link: "https://gotify.net/", send: sendGotify, Fields: []Field{
		{Name: "server", Label: "Gotify Server", Type: "text", Required: true, Help: "Gotify server URL, including http(s):// and port if needed"},
		{Name: "appToken", Label: "App Token", Type: "password", Secret: true, Required: true, Help: "The Application Token generated by Gotify"},
		{Name: "priority", Label: "Priority", Type: "select", Options: priorities([]int{0, 2, 5, 8}, "Min", "Low", "Normal", "High"), Default: 5, Help: "Priority of the notification"},
		{Name: "includePoster", Label: "Include Poster", Type: "checkbox", Help: "Include poster in message"},
		{Name: "metadataLinks", Label: "Metadata Links", Type: "multiselect", Options: linkOptions, Help: "Add a link to metadata when sending notifications"},
		{Name: "preferredMetadataLink", Label: "Preferred Metadata Link", Type: "select", Options: linkOptions, Default: "tmdb", Help: "Metadata Link for clients that only support a single link"},
	}})
	register(Provider{Implementation: "Join", Name: "Join", Link: "https://joaoapps.com/join/", send: sendJoin, Fields: []Field{
		apiKey("The API Key from your Join account settings (click Join API button).", "https://joinjoaomgcd.appspot.com/"),
		{Name: "deviceNames", Label: "Device Names", Type: "text", Help: "Comma separated list of full or partial device names you'd like to send notifications to. If unset, all devices will receive notifications.", HelpLink: "https://joaoapps.com/join/api/"},
		{Name: "deviceIds", Label: "Device IDs", Type: "text", Advanced: true, Help: "Deprecated, use Device Names instead. Comma separated list of Device IDs you'd like to send notifications to."},
		{Name: "priority", Label: "Notification Priority", Type: "select", Options: priorities([]int{-2, -1, 0, 1, 2}, "Silent", "Quiet", "Normal", "High", "Emergency"), Default: 0},
	}})
	register(Provider{Implementation: "Notifiarr", Name: "Notifiarr", Link: "https://notifiarr.com", send: sendNotifiarr, Fields: []Field{
		apiKey("Your API key from your profile", "https://notifiarr.com"),
	}})
	register(Provider{Implementation: "Ntfy", Name: "ntfy.sh", Link: "https://ntfy.sh/", send: sendNtfy, Fields: []Field{
		{Name: "serverUrl", Label: "Server URL", Type: "text", Help: "Leave blank to use public server (https://ntfy.sh)", HelpLink: "https://ntfy.sh/docs/install/"},
		{Name: "accessToken", Label: "Access Token", Type: "password", Secret: true, Help: "Optional token-based authorization. Takes priority over username/password", HelpLink: "https://docs.ntfy.sh/config/#access-tokens"},
		{Name: "username", Label: "Username", Type: "text", Help: "Optional Username"},
		{Name: "password", Label: "Password", Type: "password", Secret: true, Help: "Optional Password"},
		{Name: "priority", Label: "Priority", Type: "select", Options: priorities([]int{1, 2, 3, 4, 5}, "Min", "Low", "Default", "High", "Max"), Default: 3},
		{Name: "topics", Label: "Topics", Type: "tags", Required: true, Help: "List of Topics to send notifications to"},
		{Name: "tags", Label: "ntfy Tags and Emojis", Type: "tags", Help: "Optional list of tags or emojis to use", HelpLink: "https://ntfy.sh/docs/emojis/"},
		{Name: "clickUrl", Label: "Click URL", Type: "text", Help: "Optional link when user clicks notification"},
		{Name: "headers", Label: "Headers", Type: "keyvalue", Secret: true, Advanced: true},
	}})
	register(Provider{Implementation: "Prowl", Name: "Prowl", Link: "https://www.prowlapp.com/", send: sendProwl, Fields: []Field{
		apiKey("", "https://www.prowlapp.com/api_settings.php"),
		{Name: "priority", Label: "Priority", Type: "select", Options: priorities([]int{-2, -1, 0, 1, 2}, "Very Low", "Low", "Normal", "High", "Emergency"), Default: 0},
	}})
	register(Provider{Implementation: "PushBullet", Name: "Pushbullet", Link: "https://www.pushbullet.com/", send: sendPushbullet, Fields: []Field{
		{Name: "apiKey", Label: "Access Token", Type: "password", Secret: true, Required: true, HelpLink: "https://www.pushbullet.com/#settings/account"},
		{Name: "deviceIds", Label: "Device IDs", Type: "tags", Help: "List of device IDs (leave blank to send to all devices)"},
		{Name: "channelTags", Label: "Channel Tags", Type: "tags", Help: "List of Channel Tags to send notifications to"},
		{Name: "senderId", Label: "Sender ID", Type: "text", Help: "The device ID to send notifications from, use device_iden in the device's URL on pushbullet.com (leave blank to send from yourself)"},
	}})
	register(Provider{Implementation: "Pushcut", Name: "Pushcut", Link: "https://www.pushcut.io", send: sendPushcut, Fields: []Field{
		{Name: "notificationName", Label: "Notification Name", Type: "text", Required: true, Help: "Notification name from Notifications tab of the Pushcut app."},
		apiKey("API Keys can be managed in the Account view of the Pushcut app.", ""),
		{Name: "timeSensitive", Label: "Time Sensitive", Type: "checkbox", Help: "Enable to mark the notification as \"Time Sensitive\""},
		{Name: "includePoster", Label: "Include Poster", Type: "checkbox", Help: "Include poster with notification"},
		{Name: "metadataLinks", Label: "Metadata Links", Type: "multiselect", Options: linkOptions, Help: "Add links to metadata when sending notifications"},
	}})
	register(Provider{Implementation: "Pushover", Name: "Pushover", Link: "https://pushover.net/", send: sendPushover, Fields: []Field{
		apiKey("", "https://pushover.net/apps/build"),
		{Name: "userKey", Label: "User Key", Type: "password", Secret: true, Required: true, HelpLink: "https://pushover.net/"},
		{Name: "devices", Label: "Devices", Type: "tags", Help: "List of device names (leave blank to send to all devices)"},
		{Name: "priority", Label: "Priority", Type: "select", Options: priorities([]int{-2, -1, 0, 1, 2}, "Silent", "Quiet", "Normal", "High", "Emergency"), Default: 0},
		{Name: "retry", Label: "Retry", Type: "number", Help: "Interval to retry Emergency alerts, minimum 30 seconds"},
		{Name: "expire", Label: "Expire", Type: "number", Help: "Maximum time to retry Emergency alerts, maximum 86400 seconds"},
		{Name: "ttl", Label: "TTL", Type: "number", Help: "The time-to-live in seconds, ignored for Emergency priority"},
		{Name: "sound", Label: "Sound", Type: "text", Help: "Notification sound, leave blank to use the default", HelpLink: "https://pushover.net/api#sounds"},
		{Name: "encryptionKey", Label: "Encryption Key", Type: "password", Secret: true, Help: "Encrypts the title and message (64 hex characters)", HelpLink: "https://pushover.net/api#e2ee"},
	}})
	register(Provider{Implementation: "Pushsafer", Name: "Pushsafer", Link: "https://pushsafer.com/", send: sendPushsafer, Fields: []Field{
		apiKey("Your private key from Pushsafer", "https://pushsafer.com/"),
		{Name: "deviceIds", Label: "Devices", Type: "tags", Help: "Device Group ID or Device ID (leave blank to send to all devices)"},
		{Name: "priority", Label: "Priority", Type: "select", Options: priorities([]int{-2, -1, 0, 1, 2}, "Silent", "Quiet", "Normal", "High", "Emergency"), Default: 0},
		{Name: "retry", Label: "Retry", Type: "number", Help: "Interval to retry Emergency alerts, minimum 60 seconds"},
		{Name: "expire", Label: "Expire", Type: "number", Help: "Maximum time to retry Emergency alerts, maximum 10800 seconds"},
		{Name: "sound", Label: "Sound", Type: "text", Help: "Notification sound 0-62 (leave blank to use the default)"},
		{Name: "vibration", Label: "Vibration", Type: "text", Help: "Vibration pattern 1-3 (leave blank to use the device default)"},
		{Name: "icon", Label: "Icon", Type: "text", Help: "Icon number 1-181 (leave blank to use the default Pushsafer icon)"},
		{Name: "iconColor", Label: "Icon Color", Type: "text", Help: "Color in hex format (leave blank to use the default color)"},
	}})
	register(Provider{Implementation: "Simplepush", Name: "Simplepush", Link: "https://simplepush.io/", send: sendSimplepush, Fields: []Field{
		{Name: "key", Label: "Key", Type: "password", Secret: true, Required: true, HelpLink: "https://simplepush.io/features"},
		{Name: "event", Label: "Event", Type: "text", Help: "Customize the behavior of push notifications", HelpLink: "https://simplepush.io/features"},
	}})
}
