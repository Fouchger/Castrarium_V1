package connect

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestProviders(t *testing.T) {
	want := []string{"Apprise", "CustomScript", "Discord", "Email", "Gotify", "Join", "Mailgun", "MediaBrowser",
		"Notifiarr", "Ntfy", "PlexServer", "Prowl", "PushBullet", "Pushcut", "Pushover", "Pushsafer", "SendGrid",
		"Signal", "Simplepush", "Slack", "SynologyIndexer", "Telegram", "Trakt", "Twitter", "Webhook", "Xbmc"}
	for _, name := range want {
		p, ok := Find(name)
		if !ok {
			t.Errorf("%s is missing", name)
			continue
		}
		if p.Link == "" || p.send == nil || len(p.Triggers) == 0 {
			t.Errorf("%s is incomplete", name)
		}
	}
	if len(Providers()) != len(want) {
		t.Errorf("got %d providers, want %d", len(Providers()), len(want))
	}
}

func TestWants(t *testing.T) {
	c := Connection{Implementation: "Webhook", Series: true, Triggers: []string{OnDownload, OnEpisodeFileDelete, OnHealthIssue}}
	series := &Media{Tags: []int{2}}
	for name, test := range map[string]struct {
		c    Connection
		e    Event
		want bool
	}{
		"a download":                     {c, Event{Trigger: OnDownload, Kind: Series, Media: series}, true},
		"a movie, for series only":       {c, Event{Trigger: OnDownload, Kind: Movie, Media: series}, false},
		"an upgrade without its trigger": {c, Event{Trigger: OnDownload, Kind: Series, Media: series, IsUpgrade: true}, false},
		"a deletion":                     {c, Event{Trigger: OnEpisodeFileDelete, Kind: Series, Media: series}, true},
		"an upgrade's deletion":          {c, Event{Trigger: OnEpisodeFileDelete, Kind: Series, Media: series, ForUpgrade: true}, false},
		"a warning, not asked for":       {c, Event{Trigger: OnHealthIssue, Health: Health{Warning: true}}, false},
		"an error":                       {c, Event{Trigger: OnHealthIssue}, true},
		"another trigger":                {c, Event{Trigger: OnGrab, Kind: Series, Media: series}, false},
		"a tag shared":                   {tagged(c, 2), Event{Trigger: OnDownload, Kind: Series, Media: series}, true},
		"a tag not shared":               {tagged(c, 3), Event{Trigger: OnDownload, Kind: Series, Media: series}, false},
		"tags do not hold back health":   {tagged(c, 3), Event{Trigger: OnHealthIssue}, true},
		"a trigger the provider has not": {Connection{Implementation: "PlexServer", Series: true, Triggers: []string{OnGrab}}, Event{Trigger: OnGrab, Kind: Series}, false},
	} {
		if got := test.c.Wants(test.e); got != test.want {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}

func tagged(c Connection, tags ...int) Connection { c.Tags = tags; return c }

func TestSecrets(t *testing.T) {
	saved := Connection{Implementation: "Webhook", Settings: Settings{
		"url": "https://example.test/hook/s3cret", "username": "me", "headers": []any{"X-Key: abcdef"},
	}}
	shown := saved.Redacted()
	if shown.Settings.Str("url") != Masked || shown.Settings.List("headers")[0] != Masked || shown.Settings.Str("username") != "me" {
		t.Fatalf("redacted: %v", shown.Settings)
	}
	shown.Unmask(saved)
	if shown.Settings.Str("url") != saved.Settings.Str("url") || shown.Settings.List("headers")[0] != "X-Key: abcdef" {
		t.Errorf("unmasked: %v", shown.Settings)
	}
	other := Connection{Implementation: "Ntfy", Settings: Settings{"password": Masked}}
	other.Unmask(saved)
	if _, ok := other.Settings["password"]; ok {
		t.Error("a secret was carried to another provider")
	}
	err := saved.scrub(errors.New("refused https://example.test/hook/s3cret with abcdef"))
	if strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "abcdef") {
		t.Errorf("not scrubbed: %v", err)
	}
}

func TestEpisodeMessage(t *testing.T) {
	episodes := []Episode{{Season: 1, Number: 2, Title: "Two"}, {Season: 1, Number: 3, Title: "Three"}}
	if got, want := EpisodeMessage(Media{Title: "Show"}, episodes, "WEBDL-1080p"), "Show - 1x02x03 - Two + Three [WEBDL-1080p]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// server answers as the services do, keeping what was asked of it.
func server(t *testing.T, answer string) (Settings, *[]string) {
	var asked []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		if strings.HasSuffix(r.URL.Path, "/sections") {
			w.Write([]byte(answer))
			return
		}
		w.Write([]byte("{}"))
	}))
	t.Cleanup(ts.Close)
	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())
	return Settings{"host": u.Hostname(), "port": port, "url": ts.URL, "authToken": "t", "updateLibrary": true}, &asked
}

func TestPlexRefreshesOnlyTheTitlesFolder(t *testing.T) {
	s, asked := server(t, `{"MediaContainer":{"Directory":[
		{"key":"1","type":"movie","Location":[{"path":"/films"}]},
		{"key":"2","type":"show","Location":[{"path":"/plex/anime"}]},
		{"key":"3","type":"show","Location":[{"path":"/plex/tv"}]}]}}`)
	s["mapFrom"], s["mapTo"] = "/data", "/plex"
	c := Connection{Implementation: "PlexServer", Settings: s}
	if err := Send(context.Background(), c, Event{Trigger: OnDownload, Kind: Series, Media: &Media{Path: "/data/tv/Show (2020)"}}); err != nil {
		t.Fatal(err)
	}
	want := "GET /library/sections/3/refresh?path=" + url.QueryEscape("/plex/tv/Show (2020)") + " "
	if len(*asked) != 2 || (*asked)[1] != want {
		t.Errorf("asked %q, want the second to be %q", *asked, want)
	}
	if err := Send(context.Background(), c, TestEvent()); err != nil {
		t.Errorf("test: %v", err)
	}
}

func TestWebhookPayload(t *testing.T) {
	s, asked := server(t, "")
	c := Connection{Implementation: "Webhook", Settings: s}
	err := Send(context.Background(), c, Event{Trigger: OnSeriesAdd, Kind: Series, Media: &Media{ID: 4, Title: "Show"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := (*asked)[0]; !strings.Contains(got, `"eventType":"SeriesAdd"`) || !strings.Contains(got, `"title":"Show"`) {
		t.Errorf("sent %s", got)
	}
}

func TestFailureSaysWhy(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer ts.Close()
	err := Send(context.Background(), Connection{Implementation: "Gotify", Settings: Settings{"server": ts.URL, "appToken": "secret-token"}}, TestEvent())
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("got %v", err)
	}
}
