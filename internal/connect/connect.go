// Package connect is Settings > Connect: any number of connections to other
// services, each with its own triggers, for movies, series or both.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Notifications, with Radarr's movie events from
// https://github.com/Radarr/Radarr. See THIRD_PARTY_LICENSES.
package connect

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Triggers, named as upstream names them.
const (
	OnGrab                      = "onGrab"
	OnDownload                  = "onDownload"
	OnUpgrade                   = "onUpgrade"
	OnImportComplete            = "onImportComplete"
	OnRename                    = "onRename"
	OnSeriesAdd                 = "onSeriesAdd"
	OnSeriesDelete              = "onSeriesDelete"
	OnEpisodeFileDelete         = "onEpisodeFileDelete"
	OnEpisodeFileDeleteUpgrade  = "onEpisodeFileDeleteForUpgrade"
	OnMovieAdded                = "onMovieAdded"
	OnMovieDelete               = "onMovieDelete"
	OnMovieFileDelete           = "onMovieFileDelete"
	OnMovieFileDeleteUpgrade    = "onMovieFileDeleteForUpgrade"
	OnHealthIssue               = "onHealthIssue"
	OnHealthRestored            = "onHealthRestored"
	OnApplicationUpdate         = "onApplicationUpdate"
	OnManualInteractionRequired = "onManualInteractionRequired"

	// Test is what the Test button sends.
	Test = "test"
)

// AllTriggers lists every trigger in the order the dialog shows them.
var AllTriggers = []string{
	OnGrab, OnDownload, OnUpgrade, OnImportComplete, OnRename,
	OnMovieAdded, OnMovieDelete, OnMovieFileDelete, OnMovieFileDeleteUpgrade,
	OnSeriesAdd, OnSeriesDelete, OnEpisodeFileDelete, OnEpisodeFileDeleteUpgrade,
	OnHealthIssue, OnHealthRestored, OnApplicationUpdate, OnManualInteractionRequired,
}

// The kinds of title an event is about; "" is about neither.
const (
	Movie  = "movie"
	Series = "series"
)

// Media is the movie or series of an event.
type Media struct {
	ID, Year, TmdbID    int
	Title, ImdbID, Path string
	Overview, PosterURL string
	FanartURL, Type     string
	Genres, TagLabels   []string
	Tags                []int
}

type Episode struct {
	ID      int    `json:"id"`
	Number  int    `json:"episodeNumber"`
	Season  int    `json:"seasonNumber"`
	Title   string `json:"title"`
	AirDate string `json:"airDate,omitempty"`
}

type File struct {
	ID           int    `json:"id,omitempty"`
	Path         string `json:"path"`
	RelativePath string `json:"relativePath,omitempty"`
	Quality      string `json:"quality,omitempty"`
	ReleaseGroup string `json:"releaseGroup,omitempty"`
	Size         int64  `json:"size,omitempty"`
	PreviousPath string `json:"previousPath,omitempty"`
}

type Release struct {
	Title        string `json:"releaseTitle"`
	Quality      string `json:"quality,omitempty"`
	Indexer      string `json:"indexer,omitempty"`
	ReleaseGroup string `json:"releaseGroup,omitempty"`
	Size         int64  `json:"size,omitempty"`
}

type Health struct {
	Source  string
	Message string
	// Warning is false for an error.
	Warning bool
}

// Event is one thing which happened.
type Event struct {
	Trigger string
	Kind    string
	// Title is what happened ("Episode Grabbed"), Message to what.
	Title, Message string
	Media          *Media
	Episodes       []Episode
	Files          []File
	DeletedFiles   []File
	Release        *Release
	DownloadClient string
	DownloadID     string
	SourcePath     string
	DestinationDir string
	DeleteReason   string
	// IsUpgrade marks an import which replaced a file, ForUpgrade the
	// deletion of the file it replaced.
	IsUpgrade, ForUpgrade bool
	// DeletedFromDisk marks a deleted title whose files went too.
	DeletedFromDisk          bool
	Health                   Health
	PreviousVersion, Version string
}

// BrandedTitle is the title of services which do not show who is speaking.
func (e Event) BrandedTitle() string { return "Castrarium - " + e.Title }

// Path is where the event's title is kept.
func (e Event) Path() string {
	if e.Media == nil {
		return ""
	}
	return e.Media.Path
}

// Connection is one saved connection.
type Connection struct {
	ID                    int      `json:"id"`
	Name                  string   `json:"name"`
	Implementation        string   `json:"implementation"`
	Movies                bool     `json:"movies"`
	Series                bool     `json:"series"`
	Triggers              []string `json:"triggers"`
	IncludeHealthWarnings bool     `json:"includeHealthWarnings"`
	Tags                  []int    `json:"tags"`
	Settings              Settings `json:"settings"`
}

// Wants reports whether an event is for this connection.
func (c Connection) Wants(e Event) bool {
	p, ok := Find(c.Implementation)
	if !ok {
		return false
	}
	has := func(t string) bool { return slices.Contains(c.Triggers, t) && p.Supports(t) }
	if e.Kind == Movie && !c.Movies || e.Kind == Series && !c.Series {
		return false
	}
	switch e.Trigger {
	case OnDownload:
		if !has(OnDownload) || e.IsUpgrade && !has(OnUpgrade) {
			return false
		}
	case OnEpisodeFileDelete:
		if !has(OnEpisodeFileDelete) || e.ForUpgrade && !has(OnEpisodeFileDeleteUpgrade) {
			return false
		}
	case OnMovieFileDelete:
		if !has(OnMovieFileDelete) || e.ForUpgrade && !has(OnMovieFileDeleteUpgrade) {
			return false
		}
	case OnHealthIssue, OnHealthRestored:
		if !has(e.Trigger) || e.Health.Warning && !c.IncludeHealthWarnings {
			return false
		}
	default:
		if !has(e.Trigger) {
			return false
		}
	}
	// A tagged connection is only for titles sharing a tag.
	if len(c.Tags) > 0 && e.Kind != "" {
		return e.Media != nil && slices.ContainsFunc(c.Tags, func(t int) bool { return slices.Contains(e.Media.Tags, t) })
	}
	return true
}

// Settings are a connection's field values, as JSON reads them.
type Settings map[string]any

func (s Settings) Str(name string) string {
	switch v := s[name].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	}
	return ""
}

func (s Settings) Int(name string) int {
	n, _ := strconv.Atoi(s.Str(name))
	return n
}

func (s Settings) Bool(name string) bool { v, _ := s[name].(bool); return v }

// List is a list of words or choices.
func (s Settings) List(name string) []string {
	var out []string
	switch v := s[name].(type) {
	case []string:
		return v
	case []any:
		for _, item := range v {
			if text := strings.TrimSpace(fmt.Sprint(item)); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}

// Pairs reads "key: value" lines, as headers are kept.
func (s Settings) Pairs(name string) map[string]string {
	out := map[string]string{}
	for _, line := range s.List(name) {
		if k, v, ok := strings.Cut(line, ":"); ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// Field is one setting of a provider, for the dialog to draw.
type Field struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Help        string   `json:"helpText,omitempty"`
	HelpLink    string   `json:"helpLink,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Advanced    bool     `json:"advanced,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Default     any      `json:"default,omitempty"`
}

type Option struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}

// Provider is a kind of service a connection can be made to.
type Provider struct {
	Implementation string  `json:"implementation"`
	Name           string  `json:"name"`
	Link           string  `json:"infoLink"`
	Fields         []Field `json:"fields"`
	// Triggers are those the provider supports.
	Triggers []string `json:"supports"`

	send func(ctx context.Context, s Settings, e Event) error
}

func (p Provider) Supports(trigger string) bool { return slices.Contains(p.Triggers, trigger) }

var providers []Provider

func register(p Provider) {
	if p.Triggers == nil {
		p.Triggers = AllTriggers
	}
	providers = append(providers, p)
}

// Providers lists every provider by name.
func Providers() []Provider {
	out := slices.Clone(providers)
	slices.SortFunc(out, func(a, b Provider) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func Find(implementation string) (Provider, bool) {
	i := slices.IndexFunc(providers, func(p Provider) bool { return p.Implementation == implementation })
	if i < 0 {
		return Provider{}, false
	}
	return providers[i], true
}

// Masked stands for a saved secret; sent back, it keeps the secret.
const Masked = "********"

// Redacted is the connection without its secrets, for the browser.
func (c Connection) Redacted() Connection {
	p, _ := Find(c.Implementation)
	out := Settings{}
	for k, v := range c.Settings {
		out[k] = v
	}
	for _, f := range p.Fields {
		if !f.Secret {
			continue
		}
		if len(c.Settings.List(f.Name)) > 0 {
			out[f.Name] = []string{Masked}
		} else if c.Settings.Str(f.Name) != "" {
			out[f.Name] = Masked
		}
	}
	c.Settings = out
	return c
}

// Unmask puts the saved secrets back where they were sent masked.
func (c *Connection) Unmask(saved Connection) {
	for k, v := range c.Settings {
		list := c.Settings.List(k)
		if v == Masked || len(list) == 1 && list[0] == Masked {
			if old, ok := saved.Settings[k]; ok && saved.Implementation == c.Implementation {
				c.Settings[k] = old
			} else {
				delete(c.Settings, k)
			}
		}
	}
}

// Validate is what is wrong with a connection, by field name.
func (c Connection) Validate() map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(c.Name) == "" {
		out["name"] = "Name is required"
	}
	p, ok := Find(c.Implementation)
	if !ok {
		out["implementation"] = "Unknown provider"
		return out
	}
	if !c.Movies && !c.Series {
		out["movies"] = "Choose movies, series or both"
	}
	for _, f := range p.Fields {
		if f.Required && c.Settings.Str(f.Name) == "" && len(c.Settings.List(f.Name)) == 0 {
			out[f.Name] = f.Label + " is required"
		}
	}
	return out
}

// scrub keeps a connection's secrets out of an error's text.
func (c Connection) scrub(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	p, _ := Find(c.Implementation)
	for _, f := range p.Fields {
		if !f.Secret {
			continue
		}
		for _, secret := range append(c.Settings.List(f.Name), c.Settings.Str(f.Name)) {
			// A header is "name: value"; its value is the secret.
			if _, value, ok := strings.Cut(secret, ": "); ok {
				secret = value
			}
			if len(secret) > 3 {
				text = strings.ReplaceAll(text, secret, Masked)
			}
		}
	}
	return errors.New(text)
}

// Send delivers an event to one connection. Settings a provider renews, such
// as a token, are changed in c.
func Send(ctx context.Context, c Connection, e Event) error {
	p, ok := Find(c.Implementation)
	if !ok {
		return fmt.Errorf("unknown provider %q", c.Implementation)
	}
	if c.Settings == nil {
		c.Settings = Settings{}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return c.scrub(p.send(ctx, c.Settings, e))
}

// TestEvent is what the Test button sends.
func TestEvent() Event {
	return Event{
		Trigger: Test,
		Title:   "Test Notification",
		Message: "This is a test message from Castrarium",
	}
}
