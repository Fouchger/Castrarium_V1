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
}

// NewService builds a Service.
func NewService(tmdb *metadata.TMDBClient, media *db.MediaRepository) *Service {
	return &Service{tmdb: tmdb, media: media}
}

func (s *Service) overlay(ctx context.Context, resp *metadata.SearchResponse) (*Response, error) {
	out := &Response{Page: resp.Page, TotalPages: resp.TotalPages, TotalResults: resp.TotalResults, Results: make([]Result, len(resp.Results))}
	for i, r := range resp.Results {
		result := Result{SearchResult: r}

		var mediaType db.MediaType
		switch r.MediaType {
		case metadata.MediaTypeMovie:
			mediaType = db.MediaTypeMovie
		case metadata.MediaTypeTV:
			mediaType = db.MediaTypeTV
		default:
			out.Results[i] = result
			continue
		}

		m, err := s.media.GetMediaByTMDBID(ctx, int64(r.ID), mediaType)
		if errors.Is(err, db.ErrMediaNotFound) {
			out.Results[i] = result
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("looking up media status for overlay: %w", err)
		}
		status, status4k := m.Status, m.Status4K
		result.Status, result.Status4K = &status, &status4k
		out.Results[i] = result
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

// MovieGenres lists TMDB movie genres (no overlay -- genres aren't Media records).
func (s *Service) MovieGenres(ctx context.Context, language string) ([]metadata.Genre, error) {
	return s.tmdb.GetMovieGenres(ctx, language)
}

// TVGenres lists TMDB TV genres.
func (s *Service) TVGenres(ctx context.Context, language string) ([]metadata.Genre, error) {
	return s.tmdb.GetTVGenres(ctx, language)
}
