// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/discover.ts's GET /watchlist handler (directory listing + full file read this
// session), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream falls back to a locally-tracked Watchlist entity (added via its own
// POST/DELETE /watchlist endpoints) for a user with no Plex token, and only returns an empty
// result if that local table has nothing either. That local, Castrarium-independent watchlist
// feature (server/entity/Watchlist.ts, server/routes/watchlist.ts) is not ported here -- it's
// additional scope #48 didn't commit to; a Jellyfin/Emby/local account always gets an empty
// result in this version, a real tracked gap, not a silent drop.
package watchlist

import (
	"context"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

// Item is one watchlist entry, with Castrarium's own Media status overlaid when a record
// exists.
type Item struct {
	TMDBID    int             `json:"tmdbId"`
	TVDBID    int             `json:"tvdbId,omitempty"`
	MediaType db.MediaType    `json:"mediaType"`
	Title     string          `json:"title"`
	Status    *db.MediaStatus `json:"status,omitempty"`
	Status4K  *db.MediaStatus `json:"status4k,omitempty"`
}

// Page is one page of a user's watchlist.
type Page struct {
	Page         int    `json:"page"`
	TotalPages   int    `json:"totalPages"`
	TotalResults int    `json:"totalResults"`
	Results      []Item `json:"results"`
}

// Service lists a user's Plex watchlist, overlaid with Media status.
type Service struct {
	media *db.MediaRepository
	// plexBaseURL/plexDiscoverBaseURL override auth.DefaultPlexBaseURL/
	// DefaultPlexDiscoverBaseURL when set -- empty in production, set by WithPlexBaseURLs in
	// tests that fake Plex.tv with an httptest.Server.
	plexBaseURL, plexDiscoverBaseURL string
}

// Option configures a Service at construction. See WithPlexBaseURLs.
type Option func(*Service)

// WithPlexBaseURLs overrides the Plex.tv/discover hosts a Service's Plex client uses -- for
// tests only; production code should never call this.
func WithPlexBaseURLs(baseURL, discoverBaseURL string) Option {
	return func(s *Service) { s.plexBaseURL, s.plexDiscoverBaseURL = baseURL, discoverBaseURL }
}

// NewService builds a Service.
func NewService(media *db.MediaRepository, opts ...Option) *Service {
	s := &Service{media: media}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) newPlexClient(token string) *auth.PlexClient {
	if s.plexBaseURL != "" {
		return auth.NewPlexClientWithBaseURLs(s.plexBaseURL, s.plexDiscoverBaseURL, token)
	}
	return auth.NewPlexClient(token)
}

// GetWatchlist returns requester's own watchlist (page is 1-based). A requester with no Plex
// token gets an empty page -- see this file's doc comment for why, not an error.
func (s *Service) GetWatchlist(ctx context.Context, requester *db.User, page int) (*Page, error) {
	if requester.PlexToken == nil || *requester.PlexToken == "" {
		return &Page{Page: 1, TotalPages: 1, TotalResults: 0, Results: []Item{}}, nil
	}
	if page < 1 {
		page = 1
	}
	const pageSize = 20

	client := s.newPlexClient(*requester.PlexToken)
	plexPage, err := client.GetWatchlist(ctx, (page-1)*pageSize, pageSize)
	if err != nil {
		return nil, fmt.Errorf("fetching plex watchlist: %w", err)
	}

	results := make([]Item, 0, len(plexPage.Items))
	for _, pi := range plexPage.Items {
		mediaType := db.MediaTypeMovie
		if pi.Type == "show" {
			mediaType = db.MediaTypeTV
		}

		item := Item{TMDBID: pi.TMDBID, TVDBID: pi.TVDBID, MediaType: mediaType, Title: pi.Title}
		if m, err := s.media.GetMediaByTMDBID(ctx, int64(pi.TMDBID), mediaType); err == nil {
			item.Status, item.Status4K = &m.Status, &m.Status4K
		}
		results = append(results, item)
	}

	totalPages := 1
	if plexPage.TotalSize > 0 {
		totalPages = (plexPage.TotalSize + pageSize - 1) / pageSize
	}
	return &Page{Page: page, TotalPages: totalPages, TotalResults: plexPage.TotalSize, Results: results}, nil
}
