// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), files
// server/routes/movie.ts, tv.ts, media.ts (directory listing read this session; HTTP/merge
// surface adapted, not transliterated), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: media info (resolution/codec/audio from an available file, upstream's
// mediaInfo.ts) is not ported -- it needs a Radarr/Sonarr "get the file for this movie/episode"
// lookup #43's clients don't expose yet; a real, tracked gap, not a silent drop. Similar/
// recommended titles (upstream's own TMDB calls on the detail page) are also out of scope for
// this pass.
package media

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

// MovieDetailResponse is a movie detail page: full TMDB detail plus Castrarium's own Media
// id/status, nil when no Media record exists yet. MediaID is Castrarium's own internal id (not
// the TMDB id this page was fetched by) -- #93's "Report an issue" action needs it, since
// POST /issue takes a Media id, not a TMDB id.
type MovieDetailResponse struct {
	metadata.MovieDetail
	MediaID  *int64          `json:"mediaId,omitempty"`
	Status   *db.MediaStatus `json:"status,omitempty"`
	Status4K *db.MediaStatus `json:"status4k,omitempty"`
}

// TVShowDetailResponse is a TV show detail page, same shape as MovieDetailResponse.
type TVShowDetailResponse struct {
	metadata.TVShowDetail
	MediaID  *int64          `json:"mediaId,omitempty"`
	Status   *db.MediaStatus `json:"status,omitempty"`
	Status4K *db.MediaStatus `json:"status4k,omitempty"`
}

// MediaView is Castrarium's own view of a tracked title: the Media record plus its request
// history.
type MediaView struct {
	*db.Media
	Requests []*db.MediaRequest `json:"requests"`
}

// Service merges TMDB detail with Castrarium's own Media/request records for #46.
type Service struct {
	tmdb  *metadata.TMDBClient
	media *db.MediaRepository
	reqs  *db.RequestRepository
}

// NewService builds a Service.
func NewService(tmdb *metadata.TMDBClient, media *db.MediaRepository, reqs *db.RequestRepository) *Service {
	return &Service{tmdb: tmdb, media: media, reqs: reqs}
}

// GetMovieDetail fetches a movie's full TMDB detail, overlaid with its Media status if tracked.
func (s *Service) GetMovieDetail(ctx context.Context, tmdbID int, language string) (*MovieDetailResponse, error) {
	detail, err := s.tmdb.GetMovieDetails(ctx, tmdbID, language)
	if err != nil {
		return nil, err
	}
	resp := &MovieDetailResponse{MovieDetail: *detail}

	m, err := s.media.GetMediaByTMDBID(ctx, int64(tmdbID), db.MediaTypeMovie)
	if errors.Is(err, db.ErrMediaNotFound) {
		return resp, nil
	}
	if err != nil {
		return nil, fmt.Errorf("looking up media status: %w", err)
	}
	resp.MediaID, resp.Status, resp.Status4K = &m.ID, &m.Status, &m.Status4K
	return resp, nil
}

// GetTVShowDetail fetches a TV show's full TMDB detail, overlaid with its Media status if
// tracked.
func (s *Service) GetTVShowDetail(ctx context.Context, tmdbID int, language string) (*TVShowDetailResponse, error) {
	detail, err := s.tmdb.GetTVShowDetails(ctx, tmdbID, language)
	if err != nil {
		return nil, err
	}
	resp := &TVShowDetailResponse{TVShowDetail: *detail}

	m, err := s.media.GetMediaByTMDBID(ctx, int64(tmdbID), db.MediaTypeTV)
	if errors.Is(err, db.ErrMediaNotFound) {
		return resp, nil
	}
	if err != nil {
		return nil, fmt.Errorf("looking up media status: %w", err)
	}
	resp.MediaID, resp.Status, resp.Status4K = &m.ID, &m.Status, &m.Status4K
	return resp, nil
}

// MediaStatusBatchResponse is the bulk status lookup #89's discover/search/browse cards use to
// show an availability badge per poster without a request per card. An id Castrarium isn't
// tracking yet is simply absent from its map, not an error.
type MediaStatusBatchResponse struct {
	Movie map[int64]db.MediaStatus `json:"movie"`
	TV    map[int64]db.MediaStatus `json:"tv"`
}

// GetMediaStatusBatch looks up the tracked status of every id in movieIDs/tvIDs, in two queries
// total regardless of how many ids are requested.
func (s *Service) GetMediaStatusBatch(ctx context.Context, movieIDs, tvIDs []int64) (*MediaStatusBatchResponse, error) {
	movies, err := s.media.GetMediaStatusBatch(ctx, db.MediaTypeMovie, movieIDs)
	if err != nil {
		return nil, fmt.Errorf("looking up movie status batch: %w", err)
	}
	tv, err := s.media.GetMediaStatusBatch(ctx, db.MediaTypeTV, tvIDs)
	if err != nil {
		return nil, fmt.Errorf("looking up tv status batch: %w", err)
	}
	return &MediaStatusBatchResponse{Movie: movies, TV: tv}, nil
}

// GetMediaByID returns Castrarium's own view of mediaID: its Media record plus request
// history. Returns db.ErrMediaNotFound if mediaID doesn't exist.
func (s *Service) GetMediaByID(ctx context.Context, mediaID int64) (*MediaView, error) {
	m, err := s.media.GetMediaByID(ctx, mediaID)
	if err != nil {
		return nil, err
	}
	requests, err := s.reqs.ListMediaRequestsByMediaID(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("listing media requests: %w", err)
	}
	return &MediaView{Media: m, Requests: requests}, nil
}
