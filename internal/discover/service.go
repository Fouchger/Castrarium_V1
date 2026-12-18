// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/discover.ts (the Media.getRelatedMedia status-overlay step every handler in
// that file applies; directory listing + full file read this session), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: see internal/metadata/discover.go's doc comment for what's out of scope on the
// TMDB-filter side. This package only adds the Media-status overlay on top of whatever
// internal/metadata already returns -- it doesn't duplicate TMDB-calling logic itself.
package discover

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

// Result is one discover/trending item, with Castrarium's own Media status overlaid when a
// record exists for it (nil Status/Status4K means Castrarium has no record -- never requested,
// never tracked).
type Result struct {
	metadata.SearchResult
	Status   *db.MediaStatus `json:"status,omitempty"`
	Status4K *db.MediaStatus `json:"status4k,omitempty"`
}

// Response is a Result page, mirroring metadata.SearchResponse's envelope.
type Response struct {
	Page         int      `json:"page"`
	TotalPages   int      `json:"totalPages"`
	TotalResults int      `json:"totalResults"`
	Results      []Result `json:"results"`
}

// Service wraps internal/metadata's TMDB client with the Media-status overlay (#45).
type Service struct {
	tmdb  *metadata.TMDBClient
	media *db.MediaRepository
	// plexServer is nil when no Plex server is configured (#123) -- RecentlyAdded returns an
	// empty, non-error result in that case, the same posture watchlist.Service has for a user
	// with no Plex token.
	plexServer *auth.PlexServerClient
	// settings, if set, backs HideAvailable/HideRequested/HideBlocklisted (#143) -- nil (the
	// zero value, every test that doesn't care about filtering) disables all three exactly like
	// before those settings were wired in.
	settings *db.GeneralSettingsRepository
}

// Option configures a Service at construction. See WithPlexServerClient, WithGeneralSettings.
type Option func(*Service)

// WithPlexServerClient wires a configured Plex server into RecentlyAdded (#123). Omit it (or
// pass nil) when no Plex server is configured.
func WithPlexServerClient(client *auth.PlexServerClient) Option {
	return func(s *Service) { s.plexServer = client }
}

// WithGeneralSettings wires HideAvailable/HideRequested/HideBlocklisted (#143) into overlay.
// Deliberately NOT applied to search results -- only this package's own discover/trending/
// upcoming/recently-added methods call overlay; search uses a separate code path.
func WithGeneralSettings(settings *db.GeneralSettingsRepository) Option {
	return func(s *Service) { s.settings = settings }
}

// NewService builds a Service.
func NewService(tmdb *metadata.TMDBClient, media *db.MediaRepository, opts ...Option) *Service {
	s := &Service{tmdb: tmdb, media: media}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) overlay(ctx context.Context, resp *metadata.SearchResponse) (*Response, error) {
	var hideAvailable, hideRequested, hideBlocklisted bool
	if s.settings != nil {
		settings, err := s.settings.GetGeneralSettings(ctx)
		if err != nil {
			return nil, fmt.Errorf("reading general settings for discover filtering: %w", err)
		}
		hideAvailable, hideRequested, hideBlocklisted = settings.HideAvailable, settings.HideRequested, settings.HideBlocklisted
	}

	out := &Response{Page: resp.Page, TotalPages: resp.TotalPages, TotalResults: resp.TotalResults, Results: make([]Result, 0, len(resp.Results))}
	for _, r := range resp.Results {
		result := Result{SearchResult: r}

		var mediaType db.MediaType
		switch r.MediaType {
		case metadata.MediaTypeMovie:
			mediaType = db.MediaTypeMovie
		case metadata.MediaTypeTV:
			mediaType = db.MediaTypeTV
		default:
			out.Results = append(out.Results, result)
			continue
		}

		m, err := s.media.GetMediaByTMDBID(ctx, int64(r.ID), mediaType)
		if errors.Is(err, db.ErrMediaNotFound) {
			out.Results = append(out.Results, result)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("looking up media status for overlay: %w", err)
		}
		status, status4k := m.Status, m.Status4K
		result.Status, result.Status4K = &status, &status4k

		// #143: only ever hides, never adds -- a result Castrarium has no Media record for
		// (handled above, before this point) is never filtered, matching Seerr's own behavior
		// of only acting on titles it actually tracks a status for.
		if hideBlocklisted && status == db.MediaStatusBlocklisted {
			continue
		}
		if hideAvailable && status == db.MediaStatusAvailable {
			continue
		}
		if hideRequested && (status == db.MediaStatusPending || status == db.MediaStatusProcessing) {
			continue
		}

		out.Results = append(out.Results, result)
	}
	return out, nil
}

// DiscoverMovies lists movies, overlaid with Media status.
func (s *Service) DiscoverMovies(ctx context.Context, opts metadata.DiscoverMoviesOptions) (*Response, error) {
	resp, err := s.tmdb.GetDiscoverMovies(ctx, opts)
	if err != nil {
		return nil, err
	}
	return s.overlay(ctx, resp)
}

// DiscoverTV lists TV shows, overlaid with Media status.
func (s *Service) DiscoverTV(ctx context.Context, opts metadata.DiscoverTVOptions) (*Response, error) {
	resp, err := s.tmdb.GetDiscoverTV(ctx, opts)
	if err != nil {
		return nil, err
	}
	return s.overlay(ctx, resp)
}

// Trending lists trending items, overlaid with Media status.
func (s *Service) Trending(ctx context.Context, mediaType, timeWindow string, page int, language string) (*Response, error) {
	resp, err := s.tmdb.GetTrending(ctx, mediaType, timeWindow, page, language)
	if err != nil {
		return nil, err
	}
	return s.overlay(ctx, resp)
}

// UpcomingMovies lists upcoming movies, overlaid with Media status.
func (s *Service) UpcomingMovies(ctx context.Context, page int, language, today string) (*Response, error) {
	resp, err := s.tmdb.GetUpcomingMovies(ctx, page, language, today)
	if err != nil {
		return nil, err
	}
	return s.overlay(ctx, resp)
}

// UpcomingTV lists upcoming TV shows, overlaid with Media status.
func (s *Service) UpcomingTV(ctx context.Context, page int, language, today string) (*Response, error) {
	resp, err := s.tmdb.GetUpcomingTV(ctx, page, language, today)
	if err != nil {
		return nil, err
	}
	return s.overlay(ctx, resp)
}

// RecentlyAdded lists items added to the configured Plex server's libraries within lookback,
// newest first, overlaid with Media status (#123) -- a live call each time, not Seerr's own
// scan-and-persist-to-a-local-database approach (see internal/auth/plex_server.go's doc comment
// for why). Movie and show libraries only, skipping any with no metadata agent (personal video
// libraries, matching upstream). Returns an empty, non-error Response if no Plex server is
// configured.
func (s *Service) RecentlyAdded(ctx context.Context, lookback time.Duration) (*Response, error) {
	if s.plexServer == nil {
		return &Response{Page: 1, TotalPages: 1, TotalResults: 0, Results: []Result{}}, nil
	}

	libraries, err := s.plexServer.GetLibraries(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing plex libraries: %w", err)
	}

	addedAfter := time.Now().Add(-lookback)
	var items []auth.PlexServerItem
	for _, lib := range libraries {
		if lib.Agent == "com.plexapp.agents.none" || (lib.Type != "movie" && lib.Type != "show") {
			continue
		}
		libItems, err := s.plexServer.GetRecentlyAdded(ctx, lib.Key, lib.Type, addedAfter)
		if err != nil {
			return nil, fmt.Errorf("listing recently added for library %q: %w", lib.Title, err)
		}
		items = append(items, libItems...)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].AddedAt.After(items[j].AddedAt) })
	const limit = 20
	if len(items) > limit {
		items = items[:limit]
	}

	results := make([]metadata.SearchResult, len(items))
	for i, item := range items {
		result := metadata.SearchResult{ID: item.TMDBID, MediaType: metadata.MediaTypeMovie}
		if item.Type == "show" {
			result.MediaType = metadata.MediaTypeTV
			result.Name = item.Title
		} else {
			result.Title = item.Title
		}
		results[i] = result
	}

	resp := &metadata.SearchResponse{Page: 1, TotalPages: 1, TotalResults: len(results), Results: results}
	return s.overlay(ctx, resp)
}

// MovieGenres lists TMDB movie genres (no overlay -- genres aren't Media records).
func (s *Service) MovieGenres(ctx context.Context, language string) ([]metadata.Genre, error) {
	return s.tmdb.GetMovieGenres(ctx, language)
}

// TVGenres lists TMDB TV genres.
func (s *Service) TVGenres(ctx context.Context, language string) ([]metadata.Genre, error) {
	return s.tmdb.GetTVGenres(ctx, language)
}
