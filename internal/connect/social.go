package connect

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	traktAPI   = "https://api.trakt.tv"
	twitterAPI = "https://api.twitter.com"
)

func traktRequest(s Settings, resource string, body any) request {
	headers := map[string]string{"trakt-api-version": "2", "trakt-api-key": s.Str("clientId")}
	if token := s.Str("accessToken"); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	return request{url: traktAPI + resource, headers: headers, json: body}
}

type traktToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

func (t traktToken) store(s Settings) {
	s["accessToken"], s["refreshToken"] = t.AccessToken, t.RefreshToken
	s["expires"] = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second).UTC().Format(time.RFC3339)
}

func sendTrakt(ctx context.Context, s Settings, e Event) error {
	if s.Str("accessToken") == "" {
		return errors.New("authenticate with Trakt first")
	}
	if expires, err := time.Parse(time.RFC3339, s.Str("expires")); err == nil && time.Until(expires) < 5*time.Minute {
		data, err := do(ctx, request{url: traktAPI + "/oauth/token", json: map[string]string{
			"refresh_token": s.Str("refreshToken"), "client_id": s.Str("clientId"), "client_secret": s.Str("clientSecret"),
			"redirect_uri": "urn:ietf:wg:oauth:2.0:oob", "grant_type": "refresh_token",
		}})
		if err != nil {
			return err
		}
		var token traktToken
		if err := json.Unmarshal(data, &token); err != nil || token.AccessToken == "" {
			return errors.New("Trakt did not renew the access token")
		}
		token.store(s)
	}
	if e.Trigger == Test {
		return send(ctx, traktRequest(s, "/users/settings", nil))
	}
	m := e.Media
	if m == nil {
		return nil
	}
	resource := "/sync/collection"
	switch e.Trigger {
	case OnEpisodeFileDelete, OnMovieFileDelete, OnSeriesDelete, OnMovieDelete:
		resource = "/sync/collection/remove"
	case OnDownload, OnImportComplete, OnSeriesAdd, OnMovieAdded:
	default:
		return nil
	}
	item := map[string]any{"title": m.Title, "year": m.Year, "ids": map[string]any{"tmdb": m.TmdbID, "imdb": m.ImdbID}}
	key := "movies"
	if e.Kind == Series {
		key = "shows"
		seasons := map[int][]map[string]any{}
		for _, ep := range e.Episodes {
			seasons[ep.Season] = append(seasons[ep.Season], map[string]any{"number": ep.Number})
		}
		var list []any
		for number, episodes := range seasons {
			list = append(list, map[string]any{"number": number, "episodes": episodes})
		}
		if len(list) > 0 {
			item["seasons"] = list
		}
	}
	return send(ctx, traktRequest(s, resource, map[string]any{key: []any{item}}))
}

// oauthEscape is the percent encoding OAuth 1.0a signs.
func oauthEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// oauth1 signs a request to Twitter with the OAuth 1.0a of its API.
func oauth1(method, target string, params url.Values, consumerKey, consumerSecret, token, tokenSecret string, extra map[string]string) string {
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	oauth := map[string]string{
		"oauth_consumer_key": consumerKey, "oauth_nonce": hex.EncodeToString(nonce),
		"oauth_signature_method": "HMAC-SHA1", "oauth_timestamp": strconv.FormatInt(time.Now().Unix(), 10),
		"oauth_version": "1.0",
	}
	if token != "" {
		oauth["oauth_token"] = token
	}
	for k, v := range extra {
		oauth[k] = v
	}
	var pairs []string
	for k, v := range oauth {
		pairs = append(pairs, oauthEscape(k)+"="+oauthEscape(v))
	}
	for k, values := range params {
		for _, v := range values {
			pairs = append(pairs, oauthEscape(k)+"="+oauthEscape(v))
		}
	}
	slices.Sort(pairs)
	mac := hmac.New(sha1.New, []byte(oauthEscape(consumerSecret)+"&"+oauthEscape(tokenSecret)))
	mac.Write([]byte(method + "&" + oauthEscape(target) + "&" + oauthEscape(strings.Join(pairs, "&"))))
	oauth["oauth_signature"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	var header []string
	for k, v := range oauth {
		header = append(header, k+`="`+oauthEscape(v)+`"`)
	}
	slices.Sort(header)
	return "OAuth " + strings.Join(header, ", ")
}

func twitterRequest(ctx context.Context, s Settings, path string, form url.Values, token, secret string, extra map[string]string) ([]byte, error) {
	target := twitterAPI + path
	auth := oauth1("POST", target, form, s.Str("consumerKey"), s.Str("consumerSecret"), token, secret, extra)
	if form == nil {
		form = url.Values{}
	}
	return do(ctx, request{url: target, form: form, headers: map[string]string{"Authorization": auth}})
}

func sendTwitter(ctx context.Context, s Settings, e Event) error {
	message := e.Title + ": " + e.Message
	if e.Trigger == Test {
		message = "Castrarium: Test Message @ " + time.Now().Format(time.DateTime)
	}
	mention := s.Str("mention")
	token, secret := s.Str("accessToken"), s.Str("accessTokenSecret")
	if s.Bool("directMessage") {
		if mention == "" {
			return errors.New("a mention is required for direct messages")
		}
		_, err := twitterRequest(ctx, s, "/1.1/direct_messages/new.json", url.Values{"text": {message}, "screen_name": {mention}}, token, secret, nil)
		return err
	}
	if mention != "" {
		message += " @" + mention
	}
	_, err := twitterRequest(ctx, s, "/1.1/statuses/update.json", url.Values{"status": {message}}, token, secret, nil)
	return err
}

// Authorisation is a sign-in the user finishes on the service's own site.
type Authorisation struct {
	URL string `json:"url"`
	// Code is what the user types at URL.
	Code string `json:"code,omitempty"`
	// PIN is true when the site gives the user a number to type back.
	PIN bool `json:"pin,omitempty"`
	// State holds what finishing needs; it is sent back unchanged.
	State string `json:"state"`
}

// StartAuth begins the sign-in of a Trakt or Twitter connection.
func StartAuth(ctx context.Context, c Connection) (Authorisation, error) {
	s := c.Settings
	var out Authorisation
	switch c.Implementation {
	case "Trakt":
		data, err := do(ctx, request{url: traktAPI + "/oauth/device/code", json: map[string]string{"client_id": s.Str("clientId")}})
		if err != nil {
			return out, c.scrub(err)
		}
		var code struct {
			DeviceCode      string `json:"device_code"`
			UserCode        string `json:"user_code"`
			VerificationURL string `json:"verification_url"`
		}
		if err := json.Unmarshal(data, &code); err != nil || code.DeviceCode == "" {
			return out, errors.New("Trakt did not give a code")
		}
		return Authorisation{URL: code.VerificationURL, Code: code.UserCode, State: code.DeviceCode}, nil
	case "Twitter":
		data, err := twitterRequest(ctx, s, "/oauth/request_token", nil, "", "", map[string]string{"oauth_callback": "oob"})
		if err != nil {
			return out, c.scrub(err)
		}
		values, err := url.ParseQuery(string(data))
		if err != nil || values.Get("oauth_token") == "" {
			return out, errors.New("Twitter did not give a request token")
		}
		return Authorisation{
			URL: twitterAPI + "/oauth/authorize?oauth_token=" + url.QueryEscape(values.Get("oauth_token")),
			PIN: true, State: values.Get("oauth_token") + " " + values.Get("oauth_token_secret"),
		}, nil
	}
	return out, errors.New("this connection has no sign-in")
}

// FinishAuth returns the settings a finished sign-in gives.
func FinishAuth(ctx context.Context, c Connection, state, pin string) (Settings, error) {
	s := c.Settings
	out := Settings{}
	switch c.Implementation {
	case "Trakt":
		data, err := do(ctx, request{url: traktAPI + "/oauth/device/token", json: map[string]string{
			"code": state, "client_id": s.Str("clientId"), "client_secret": s.Str("clientSecret"),
		}})
		var status statusError
		if errors.As(err, &status) && status.code == 400 {
			return nil, errors.New("approve the code at Trakt, then try again")
		}
		if err != nil {
			return nil, c.scrub(err)
		}
		var token traktToken
		if err := json.Unmarshal(data, &token); err != nil || token.AccessToken == "" {
			return nil, errors.New("Trakt did not give a token")
		}
		token.store(out)
		return out, nil
	case "Twitter":
		token, secret, _ := strings.Cut(state, " ")
		data, err := twitterRequest(ctx, s, "/oauth/access_token", nil, token, secret, map[string]string{"oauth_verifier": strings.TrimSpace(pin)})
		if err != nil {
			return nil, c.scrub(err)
		}
		values, err := url.ParseQuery(string(data))
		if err != nil || values.Get("oauth_token") == "" {
			return nil, errors.New("Twitter did not give an access token")
		}
		out["accessToken"], out["accessTokenSecret"] = values.Get("oauth_token"), values.Get("oauth_token_secret")
		return out, nil
	}
	return nil, errors.New("this connection has no sign-in")
}

func init() {
	register(Provider{Implementation: "Trakt", Name: "Trakt", Link: "https://trakt.tv/", send: sendTrakt, Triggers: []string{
		OnDownload, OnUpgrade, OnImportComplete, OnMovieAdded, OnMovieDelete, OnMovieFileDelete, OnMovieFileDeleteUpgrade,
		OnSeriesAdd, OnSeriesDelete, OnEpisodeFileDelete, OnEpisodeFileDeleteUpgrade,
	}, Fields: []Field{
		{Name: "clientId", Label: "Client ID", Type: "text", Required: true, Help: "Of your own API application at Trakt", HelpLink: "https://trakt.tv/oauth/applications"},
		{Name: "clientSecret", Label: "Client Secret", Type: "password", Secret: true, Required: true},
		{Name: "accessToken", Label: "Access Token", Type: "hidden", Secret: true},
		{Name: "refreshToken", Label: "Refresh Token", Type: "hidden", Secret: true},
		{Name: "expires", Label: "Expires", Type: "hidden"},
		{Name: "signIn", Label: "Authenticate with Trakt", Type: "auth"},
	}})
	register(Provider{Implementation: "Twitter", Name: "Twitter", Link: "https://twitter.com/", send: sendTwitter, Fields: []Field{
		{Name: "consumerKey", Label: "Consumer Key", Type: "password", Secret: true, Required: true, Help: "Consumer key from a Twitter application", HelpLink: "https://wiki.servarr.com/useful-tools#twitter-connect"},
		{Name: "consumerSecret", Label: "Consumer Secret", Type: "password", Secret: true, Required: true, Help: "Consumer secret from a Twitter application", HelpLink: "https://wiki.servarr.com/useful-tools#twitter-connect"},
		{Name: "accessToken", Label: "Access Token", Type: "password", Secret: true, Advanced: true},
		{Name: "accessTokenSecret", Label: "Access Token Secret", Type: "password", Secret: true, Advanced: true},
		{Name: "mention", Label: "Mention", Type: "text", Help: "Mention this user in sent tweets"},
		{Name: "directMessage", Label: "Direct Message", Type: "checkbox", Default: true, Help: "Send a direct message instead of a public message"},
		{Name: "signIn", Label: "Connect to Twitter", Type: "auth"},
	}})
}
