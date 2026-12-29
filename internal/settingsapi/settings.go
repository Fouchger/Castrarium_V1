// Package settingsapi holds the application's single settings row: its
// shape mirrors Seerr's own settings.json (same field names), just
// persisted as one JSONB row in Postgres instead of a config file.
package settingsapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PlexSettings struct {
	Name      string    `json:"name"`
	MachineID string    `json:"machineId,omitempty"`
	IP        string    `json:"ip"`
	Port      int       `json:"port"`
	UseSSL    bool      `json:"useSsl"`
	WebAppURL string    `json:"webAppUrl,omitempty"`
	Libraries []Library `json:"libraries"`
}

// Library mirrors upstream's Library interface (server/lib/settings/index.ts).
type Library struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	Type     string `json:"type"`
	LastScan *int64 `json:"lastScan,omitempty"`
}

// JellyfinSettings holds the saved connection to a Jellyfin server (#296).
// Libraries reuses the same Library shape as Plex (Type normalized to
// "movie"/"show" on discovery, see handleSyncJellyfinLibraries) so downstream
// code that already branches on library Type doesn't need a second shape.
type JellyfinSettings struct {
	Name      string    `json:"name"`
	ServerID  string    `json:"serverId,omitempty"`
	URL       string    `json:"url"`
	Libraries []Library `json:"libraries"`
}

// EmbySettings mirrors JellyfinSettings for an Emby server (#297): Emby's
// own saved-connection shape is identical to Jellyfin's, since both servers
// expose the same System/Info and Library/VirtualFolders APIs.
type EmbySettings struct {
	Name      string    `json:"name"`
	ServerID  string    `json:"serverId,omitempty"`
	URL       string    `json:"url"`
	Libraries []Library `json:"libraries"`
}

// Main holds every setting, public and admin-only, in one struct — the
// public endpoint below picks the subset Seerr's PublicSettingsResponse
// exposes to unauthenticated clients.
type Main struct {
	Initialized            bool         `json:"initialized"`
	ApplicationTitle       string       `json:"applicationTitle"`
	ApplicationURL         string       `json:"applicationUrl"`
	TrustedNetworks        string       `json:"trustedNetworks"` // reverse proxies, see Settings > General
	HideAvailable          bool         `json:"hideAvailable"`
	HideBlocklisted        bool         `json:"hideBlocklisted"`
	HideRequested          bool         `json:"hideRequested"`
	LocalLogin             bool         `json:"localLogin"`
	MediaServerLogin       bool         `json:"mediaServerLogin"`
	NewPlexLogin           bool         `json:"newPlexLogin"`
	DiscoverRegion         string       `json:"discoverRegion"`
	StreamingRegion        string       `json:"streamingRegion"`
	OriginalLanguage       string       `json:"originalLanguage"`
	MediaServerType        int          `json:"mediaServerType"` // see models.MediaServerType* (PLEX=1, JELLYFIN=2, EMBY=3, NOT_CONFIGURED=4)
	PartialRequestsEnabled bool         `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool         `json:"enableSpecialEpisodes"`
	CacheImages            bool         `json:"cacheImages"`
	Locale                 string       `json:"locale"`
	YoutubeURL             string       `json:"youtubeUrl"`
	VersionCheck           bool         `json:"versionCheck"`
	DefaultPermissions     int          `json:"defaultPermissions"`
	PlexClientIdentifier   string       `json:"plexClientIdentifier"`
	ApiKey                 string       `json:"apiKey,omitempty"`
	BlocklistRegion        string       `json:"blocklistRegion"`
	BlocklistLanguage      string       `json:"blocklistLanguage"`
	BlocklistedTags        string       `json:"blocklistedTags"`
	BlocklistedTagsLimit   int          `json:"blocklistedTagsLimit"`
	// Theme and ColorImpairedMode have no Seerr/Jellyseerr upstream
	// equivalent — this is a local addition (ported from Prowlarr's own UI
	// settings, see issue #75), not part of the otherwise-exact settings.json
	// mirror described above.
	Theme                  string                 `json:"theme"`
	ColorImpairedMode      bool                   `json:"colorImpairedMode"`
	// UI mirrors Radarr's/Sonarr's own Settings > UI tab (Calendar/Movies/
	// Dates sections) — another local addition with no Seerr upstream
	// equivalent, same rationale as Theme/ColorImpairedMode above. Theme and
	// ColorImpairedMode stay top-level fields (not nested here) so existing
	// stored settings rows need no migration; the frontend's Settings > UI
	// page edits all three together even though they live in different Go
	// fields.
	UI                     UISettings             `json:"uiSettings"`
	Plex                   PlexSettings           `json:"plex"`
	Jellyfin               JellyfinSettings       `json:"jellyfin"`
	Emby                   EmbySettings           `json:"emby"`
	Tautulli               TautulliSettings       `json:"tautulli"`
	Notifications          NotificationsSettings  `json:"notifications"`
	MetadataSettings       MetadataSettings       `json:"metadataSettings"`
}

// UISettings mirrors Radarr's/Sonarr's own Settings > UI tab. Format fields
// hold a small named identifier (not a raw format token string) that the
// frontend's own formatting util switches on — the project has no
// date-formatting library dependency, so this avoids needing one just for a
// handful of fixed presets.
type UISettings struct {
	CalendarFirstDayOfWeek   string `json:"calendarFirstDayOfWeek"`   // "sunday" | "monday"
	CalendarWeekColumnHeader string `json:"calendarWeekColumnHeader"` // "dayDate" | "dayFullDate" | "shortDate" | "dayOnly"
	MovieRuntimeFormat       string `json:"movieRuntimeFormat"`       // "hoursMinutes" | "minutes"
	ShortDateFormat          string `json:"shortDateFormat"`          // "monthDayYear" | "slashUS" | "slashEU" | "iso"
	LongDateFormat           string `json:"longDateFormat"`           // "dayMonthYear" | "dayDateMonthYear"
	TimeFormat               string `json:"timeFormat"`               // "12h" | "24h"
	ShowRelativeDates        bool   `json:"showRelativeDates"`
}

// MetadataProviderTmdb and MetadataProviderTvdb mirror upstream's
// MetadataProviderType enum values ('tmdb'/'tvdb').
const (
	MetadataProviderTmdb = "tmdb"
	MetadataProviderTvdb = "tvdb"
)

// MetadataSettings mirrors upstream's MetadataSettings interface: which
// provider supplies series metadata for ordinary TV shows vs. anime.
type MetadataSettings struct {
	Tv    string `json:"tv"`
	Anime string `json:"anime"`
}

// TautulliSettings mirrors upstream's TautulliSettings interface.
type TautulliSettings struct {
	Hostname    string `json:"hostname,omitempty"`
	Port        int    `json:"port,omitempty"`
	UseSSL      bool   `json:"useSsl,omitempty"`
	URLBase     string `json:"urlBase,omitempty"`
	APIKey      string `json:"apiKey,omitempty"`
	ExternalURL string `json:"externalUrl,omitempty"`
}

// Public is the subset exposed at GET /api/v1/settings/public, matching
// Seerr's PublicSettingsResponse shape field-for-field. Fields for features
// not yet ported (movie4kEnabled, vapidPublic, emailEnabled, ...) are
// always their zero value until those features land.
type Public struct {
	Initialized            bool   `json:"initialized"`
	ApplicationTitle       string `json:"applicationTitle"`
	ApplicationURL         string `json:"applicationUrl"`
	HideAvailable          bool   `json:"hideAvailable"`
	HideBlocklisted        bool   `json:"hideBlocklisted"`
	HideRequested          bool   `json:"hideRequested"`
	LocalLogin             bool   `json:"localLogin"`
	MediaServerLogin       bool   `json:"mediaServerLogin"`
	Movie4kEnabled         bool   `json:"movie4kEnabled"`
	Series4kEnabled        bool   `json:"series4kEnabled"`
	DiscoverRegion         string `json:"discoverRegion"`
	StreamingRegion        string `json:"streamingRegion"`
	OriginalLanguage       string `json:"originalLanguage"`
	MediaServerType        int    `json:"mediaServerType"`
	PartialRequestsEnabled bool   `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool   `json:"enableSpecialEpisodes"`
	CacheImages            bool   `json:"cacheImages"`
	VapidPublic            string `json:"vapidPublic"`
	EnablePushRegistration bool   `json:"enablePushRegistration"`
	Locale                 string `json:"locale"`
	EmailEnabled           bool   `json:"emailEnabled"`
	NewPlexLogin           bool   `json:"newPlexLogin"`
	YoutubeURL             string `json:"youtubeUrl"`
	VersionCheck           bool   `json:"versionCheck"`
	PlexClientIdentifier   string `json:"plexClientIdentifier"`
	// See Main.Theme/ColorImpairedMode: a local addition, not upstream.
	Theme                  string     `json:"theme"`
	ColorImpairedMode      bool       `json:"colorImpairedMode"`
	UI                     UISettings `json:"uiSettings"`
}

func (m Main) Public() Public {
	return Public{
		Initialized:            m.Initialized,
		ApplicationTitle:       m.ApplicationTitle,
		ApplicationURL:         m.ApplicationURL,
		HideAvailable:          m.HideAvailable,
		HideBlocklisted:        m.HideBlocklisted,
		HideRequested:          m.HideRequested,
		LocalLogin:             m.LocalLogin,
		MediaServerLogin:       m.MediaServerLogin,
		DiscoverRegion:         m.DiscoverRegion,
		StreamingRegion:        m.StreamingRegion,
		OriginalLanguage:       m.OriginalLanguage,
		MediaServerType:        m.MediaServerType,
		PartialRequestsEnabled: m.PartialRequestsEnabled,
		EnableSpecialEpisodes:  m.EnableSpecialEpisodes,
		CacheImages:            m.CacheImages,
		Locale:                 m.Locale,
		NewPlexLogin:           m.NewPlexLogin,
		YoutubeURL:             m.YoutubeURL,
		VersionCheck:           m.VersionCheck,
		PlexClientIdentifier:   m.PlexClientIdentifier,
		EmailEnabled:           m.Notifications.Email.Enabled,
		Theme:                  m.Theme,
		ColorImpairedMode:      m.ColorImpairedMode,
		UI:                     m.UI,
	}
}

func Get(ctx context.Context, pool *pgxpool.Pool) (Main, error) {
	m, changed, err := load(ctx, pool, `SELECT data FROM settings WHERE id = 1`)
	if err != nil {
		return Main{}, err
	}
	if changed {
		// Persist the generated values under the row lock, so two first
		// requests cannot each save a different key.
		return Update(ctx, pool, func(*Main) {})
	}
	return m, nil
}

// Update applies change to the stored settings and saves them, holding the row
// lock throughout so concurrent saves of different sections are all kept. It
// returns the settings as saved.
func Update(ctx context.Context, pool *pgxpool.Pool, change func(*Main)) (Main, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Main{}, err
	}
	defer tx.Rollback(ctx)

	m, _, err := load(ctx, tx, `SELECT data FROM settings WHERE id = 1 FOR UPDATE`)
	if err != nil {
		return Main{}, err
	}
	change(&m)
	raw, err := json.Marshal(m)
	if err != nil {
		return Main{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE settings SET data = $1 WHERE id = 1`, raw); err != nil {
		return Main{}, err
	}
	return m, tx.Commit(ctx)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// load reads the settings row and fills in any unset value, reporting whether
// it had to.
func load(ctx context.Context, q querier, query string) (Main, bool, error) {
	var raw []byte
	if err := q.QueryRow(ctx, query).Scan(&raw); err != nil {
		return Main{}, false, err
	}
	var m Main
	if err := json.Unmarshal(raw, &m); err != nil {
		return Main{}, false, err
	}

	// Mirrors Seerr's own defensive check (server/lib/settings/index.ts):
	// the Plex OAuth flow needs a stable client identifier to tag PIN
	// requests with, generated lazily on first use if the seeded row has
	// none, since the migration's default settings.json leaves it blank.
	changed := false
	if m.PlexClientIdentifier == "" {
		id, err := randomUUID()
		if err != nil {
			return Main{}, false, err
		}
		m.PlexClientIdentifier = id
		changed = true
	}

	// Mirrors Seerr's generateApiKey(): an API_KEY env var always wins (for
	// a fixed key across restarts/instances); otherwise a key is generated
	// once and persisted, used to authenticate X-Api-Key requests (see
	// internal/auth.WithUser).
	if envKey := os.Getenv("API_KEY"); envKey != "" {
		if m.ApiKey != envKey {
			m.ApiKey = envKey
			changed = true
		}
	} else if m.ApiKey == "" {
		key, err := GenerateAPIKey()
		if err != nil {
			return Main{}, false, err
		}
		m.ApiKey = key
		changed = true
	}

	if m.BlocklistedTagsLimit == 0 {
		m.BlocklistedTagsLimit = 50
		changed = true
	}

	if m.MetadataSettings.Tv == "" {
		m.MetadataSettings.Tv = MetadataProviderTmdb
		changed = true
	}
	if m.MetadataSettings.Anime == "" {
		m.MetadataSettings.Anime = MetadataProviderTmdb
		changed = true
	}

	if m.Theme == "" {
		// Defaults to the app's existing look (every component is still
		// hardcoded dark; see issue tracking the per-component light pass).
		m.Theme = "dark"
		changed = true
	}

	// UI defaults match the app's existing, pre-this-feature behavior
	// (Sunday-start calendar grid, "{minutes} minutes" runtime, relative
	// dates shown on AirDateBadge as before) so turning this on changes
	// nothing until an admin opts out. CalendarFirstDayOfWeek is used as the
	// "is this block still unset" sentinel since ShowRelativeDates' own zero
	// value (false) can't be told apart from an admin explicitly unchecking
	// it.
	if m.UI.CalendarFirstDayOfWeek == "" {
		m.UI.CalendarFirstDayOfWeek = "sunday"
		m.UI.ShowRelativeDates = true
		changed = true
	}
	if m.UI.CalendarWeekColumnHeader == "" {
		m.UI.CalendarWeekColumnHeader = "dayDate"
		changed = true
	}
	if m.UI.MovieRuntimeFormat == "" {
		m.UI.MovieRuntimeFormat = "minutes"
		changed = true
	}
	if m.UI.ShortDateFormat == "" {
		m.UI.ShortDateFormat = "monthDayYear"
		changed = true
	}
	if m.UI.LongDateFormat == "" {
		m.UI.LongDateFormat = "dayMonthYear"
		changed = true
	}
	if m.UI.TimeFormat == "" {
		m.UI.TimeFormat = "12h"
		changed = true
	}

	return m, changed, nil
}

// GenerateAPIKey mirrors Seerr's generateApiKey(): a timestamp plus a random
// UUID, base64-encoded.
func GenerateAPIKey() (string, error) {
	id, err := randomUUID()
	if err != nil {
		return "", err
	}
	raw := fmt.Sprintf("%d%s", time.Now().UnixMilli(), id)
	return base64.StdEncoding.EncodeToString([]byte(raw)), nil
}

func randomUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}


