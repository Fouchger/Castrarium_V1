// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file server/routes/
// user/index.ts's GET /:id/watch_data handler (read in full this session), commit
// 66153957142510de2e3a79012322ae67f95c824a. Originally licensed under MIT.
// Ported/modified on 2026-12-18. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream cross-references Tautulli's watch-history rating keys against its own
// Media.ratingKey/ratingKey4k columns, populated by its own persistent Plex library-scan
// subsystem (server/lib/scanners/plex) -- Castrarium has no such scanner (a real, disclosed gap;
// see migration 0004's own comment) and does not build one for this issue. Instead, each watch-
// history item's rating key is resolved on demand via internal/auth.PlexServerClient.
// GetMetadataByRatingKey, a live per-item Plex lookup -- the same "no persisted index" posture
// PlexServerClient.FindRatingKey's own doc comment already documents for #124. A requester with
// no Plex account, or an unconfigured Tautulli/Plex server, gets an empty result rather than an
// error, matching internal/watchlist.Service.GetWatchlist's own established precedent for "this
// feature plainly doesn't apply here" rather than upstream's own throw-on-missing-plexId
// behavior.
package watchhistory

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
	"github.com/Fouchger/Castrarium/internal/tautulli"
)

// Item is one watched title, with Castrarium's own Media status overlaid when a record exists --
// same shape/reasoning as internal/watchlist.Item.
type Item struct {
	TMDBID    int             `json:"tmdbId"`
	MediaType db.MediaType    `json:"mediaType"`
	Title     string          `json:"title"`
	Status    *db.MediaStatus `json:"status,omitempty"`
	Status4K  *db.MediaStatus `json:"status4k,omitempty"`
}

// Response is GET /user/{id}/watch-history's body.
type Response struct {
	PlayCount       int    `json:"playCount"`
	RecentlyWatched []Item `json:"recentlyWatched"`
	// TautulliExternalURL is the configured public-facing Tautulli address (#272), omitted when
	// unset -- lets the frontend render an "Open in Tautulli" link without every signed-in user
	// needing PermissionManageSettings to read the admin-only /settings/tautulli endpoint.
	TautulliExternalURL string `json:"tautulliExternalUrl,omitempty"`
}

// Service resolves a Plex-linked user's Tautulli watch history into Castrarium-renderable
// titles.
type Service struct {
	tautulliSettings *db.TautulliSettingsRepository
	plexServer       *auth.PlexServerClient // nil if CASTRARIUM_PLEX_SERVER_* isn't configured
	media            *db.MediaRepository
}

// NewService builds a Service. plexServer may be nil (no Plex server configured) -- every call
// then returns an empty Response, same as an unconfigured Tautulli.
func NewService(tautulliSettings *db.TautulliSettingsRepository, plexServer *auth.PlexServerClient, media *db.MediaRepository) *Service {
	return &Service{tautulliSettings: tautulliSettings, plexServer: plexServer, media: media}
}

// GetRecentlyWatched returns target's watch stats/history. Returns an empty Response (never an
// error) when the feature plainly doesn't apply: target has no linked Plex account, Tautulli
// isn't configured, or no Plex server is configured to resolve rating keys against.
func (s *Service) GetRecentlyWatched(ctx context.Context, target *db.User) (*Response, error) {
	if target.PlexID == nil || *target.PlexID == "" || s.plexServer == nil {
		return &Response{}, nil
	}

	settings, err := s.tautulliSettings.GetTautulliSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading tautulli settings: %w", err)
	}
	if !settings.Configured() {
		return &Response{}, nil
	}

	cfg := mediaservers.ServerConfig{Hostname: settings.Hostname, Port: settings.Port, UseSSL: settings.UseSSL, URLBase: settings.URLBase}
	client := tautulli.NewClient(cfg.BaseURL(), settings.APIKey)

	playCount, err := client.GetUserWatchStats(ctx, *target.PlexID)
	if err != nil {
		return nil, fmt.Errorf("fetching tautulli watch stats: %w", err)
	}

	history, err := client.GetUserWatchHistory(ctx, *target.PlexID)
	if err != nil {
		return nil, fmt.Errorf("fetching tautulli watch history: %w", err)
	}

	items := make([]Item, 0, len(history))
	for _, record := range history {
		var ratingKey int
		var mediaType db.MediaType
		switch record.MediaType {
		case "movie":
			ratingKey, mediaType = record.RatingKey, db.MediaTypeMovie
		case "episode":
			ratingKey, mediaType = record.GrandparentRatingKey, db.MediaTypeTV
		default:
			continue
		}
		if ratingKey == 0 {
			continue
		}

		tmdbID, _, found, err := s.plexServer.GetMetadataByRatingKey(ctx, strconv.Itoa(ratingKey))
		if err != nil || !found {
			// A single unresolvable title (removed from Plex, no TMDB guid, a transient Plex
			// server error) shouldn't fail the whole watch-history response -- just omit it.
			continue
		}

		item := Item{TMDBID: tmdbID, MediaType: mediaType, Title: record.Title}
		if m, err := s.media.GetMediaByTMDBID(ctx, int64(tmdbID), mediaType); err == nil {
			item.Status, item.Status4K = &m.Status, &m.Status4K
		}
		items = append(items, item)
	}

	return &Response{PlayCount: playCount, RecentlyWatched: items, TautulliExternalURL: settings.ExternalURL}, nil
}
