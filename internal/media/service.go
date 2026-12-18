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
//
// plexURL (#124's "Play on Plex" deep link) separately ports one specific piece of
// server/entity/Media.ts's setPlexUrls -- the app.plex.tv desktop-client deep-link URL format
// itself (read in full this session at commit 18a90b4ed962cc56abc9087e305da5c18a3c7275, a newer
// commit than this file's own a60e1da above; that file has moved since) -- not the ratingKey
// persistence setPlexUrls assumes (see internal/auth/plex_server.go's FindRatingKey for the live
// lookup this uses instead). The iOSPlexUrl/tautulliUrl variants upstream also builds there are
// not ported -- out of scope for #124.
package media

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/metadata"
	"github.com/Fouchger/Castrarium/internal/ratings"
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
	// Ratings (#124) is nil when no ratings source is configured, or neither source has data for
	// this title -- see internal/ratings.Service's own doc comment.
	Ratings *ratings.Result `json:"ratings,omitempty"`
	// PlexURL (#124's "Play on Plex" deep link) is set only when a Plex server is configured
	// and this exact title is found in one of its libraries -- see
	// internal/auth.PlexServerClient.FindRatingKey's own doc comment.
	PlexURL string `json:"plexUrl,omitempty"`
}

// TVShowDetailResponse is a TV show detail page, same shape as MovieDetailResponse.
type TVShowDetailResponse struct {
	metadata.TVShowDetail
	MediaID  *int64          `json:"mediaId,omitempty"`
	Status   *db.MediaStatus `json:"status,omitempty"`
	Status4K *db.MediaStatus `json:"status4k,omitempty"`
	Ratings  *ratings.Result `json:"ratings,omitempty"`
	PlexURL  string          `json:"plexUrl,omitempty"`
	// SeasonStatuses (#143, matching Seerr's TvRequestModal per-season Status column) is the
	// non-4K-track status of each season Castrarium has one for -- a season's own tracked
	// availability (internal/db.Season, when set to anything but Unknown/Deleted) takes
	// precedence over an active (non-declined/non-completed) request's season rows, which are
	// surfaced as MediaStatusPending. A season absent from this map has neither -- "Not
	// Requested" in Seerr's own badge terms.
	SeasonStatuses map[int]db.MediaStatus `json:"seasonStatuses,omitempty"`
}

// MediaView is Castrarium's own view of a tracked title: the Media record plus its request
// history.
type MediaView struct {
	*db.Media
	Requests []*db.MediaRequest `json:"requests"`
}

// Service merges TMDB detail with Castrarium's own Media/request records for #46.
type Service struct {
	tmdb            *metadata.TMDBClient
	media           *db.MediaRepository
	reqs            *db.RequestRepository
	generalSettings *db.GeneralSettingsRepository
	ratings         *ratings.Service
	plexServer      *auth.PlexServerClient
	plexMachineID   string
}

// Option configures a Service at construction. See WithRatings, WithPlexDeepLink.
type Option func(*Service)

// WithRatings enables #124's rating badges -- nil (the default) means MovieDetailResponse/
// TVShowDetailResponse.Ratings is always nil, no ratings lookup attempted.
func WithRatings(r *ratings.Service) Option {
	return func(s *Service) { s.ratings = r }
}

// WithPlexDeepLink enables #124's "Play on Plex" button -- nil client (the default) means
// PlexURL is always empty, no lookup attempted. machineID is the configured Plex server's own
// identifier (CASTRARIUM_PLEX_MACHINE_ID), used to build the deep-link URL alongside the
// ratingKey FindRatingKey returns.
func WithPlexDeepLink(client *auth.PlexServerClient, machineID string) Option {
	return func(s *Service) { s.plexServer = client; s.plexMachineID = machineID }
}

// NewService builds a Service.
func NewService(tmdb *metadata.TMDBClient, media *db.MediaRepository, reqs *db.RequestRepository, generalSettings *db.GeneralSettingsRepository, opts ...Option) *Service {
	s := &Service{tmdb: tmdb, media: media, reqs: reqs, generalSettings: generalSettings}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// plexURL builds the "Play on Plex" deep link for tmdbID/mediaType ("movie" or "show"), or ""
// if no Plex server is configured or the title isn't found in one of its libraries. Errors are
// swallowed (best-effort, same posture as ratings) -- a Plex server hiccup shouldn't fail the
// whole detail page.
func (s *Service) plexURL(ctx context.Context, tmdbID int, mediaType string) string {
	if s.plexServer == nil {
		return ""
	}
	ratingKey, found, err := s.plexServer.FindRatingKey(ctx, tmdbID, mediaType)
	if err != nil || !found {
		return ""
	}
	return "https://app.plex.tv/desktop#!/server/" + s.plexMachineID + "/details?key=%2Flibrary%2Fmetadata%2F" + ratingKey
}

// releaseYear extracts the year from a TMDB date string ("2020-05-01"), or 0 if dateStr is empty
// or malformed -- the ratings fallback's year-matching score (internal/ratings) treats 0 as "no
// year given," not a penalty.
func releaseYear(dateStr string) int {
	if len(dateStr) < 4 {
		return 0
	}
	year, err := strconv.Atoi(dateStr[:4])
	if err != nil {
		return 0
	}
	return year
}

// defaultWatchProvidersRegion is used when GeneralSettings.DiscoverRegion is unset -- "US" is
// TMDB's own best-covered watch-providers region and the fallback Seerr itself uses.
const defaultWatchProvidersRegion = "US"

// region reads the admin-configured discover region live (so a General-tab change takes effect
// without a restart), falling back to defaultWatchProvidersRegion if unset or unreadable.
func (s *Service) region(ctx context.Context) string {
	settings, err := s.generalSettings.GetGeneralSettings(ctx)
	if err != nil || settings.DiscoverRegion == "" {
		return defaultWatchProvidersRegion
	}
	return settings.DiscoverRegion
}

// GetMovieDetail fetches a movie's full TMDB detail, overlaid with its Media status if tracked.
func (s *Service) GetMovieDetail(ctx context.Context, tmdbID int, language string) (*MovieDetailResponse, error) {
	detail, err := s.tmdb.GetMovieDetails(ctx, tmdbID, language, s.region(ctx))
	if err != nil {
		return nil, err
	}
	resp := &MovieDetailResponse{MovieDetail: *detail}
	resp.PlexURL = s.plexURL(ctx, tmdbID, "movie")
	if s.ratings != nil && detail.IMDBID != "" {
		resp.Ratings, _ = s.ratings.GetMovieRatings(ctx, detail.IMDBID, detail.Title, releaseYear(detail.ReleaseDate))
	}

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
	detail, err := s.tmdb.GetTVShowDetails(ctx, tmdbID, language, s.region(ctx))
	if err != nil {
		return nil, err
	}
	resp := &TVShowDetailResponse{TVShowDetail: *detail}
	resp.PlexURL = s.plexURL(ctx, tmdbID, "show")
	if s.ratings != nil && detail.IMDBID != "" {
		resp.Ratings, _ = s.ratings.GetTVRatings(ctx, detail.IMDBID, detail.Name, releaseYear(detail.FirstAirDate))
	}

	m, err := s.media.GetMediaByTMDBID(ctx, int64(tmdbID), db.MediaTypeTV)
	if errors.Is(err, db.ErrMediaNotFound) {
		return resp, nil
	}
	if err != nil {
		return nil, fmt.Errorf("looking up media status: %w", err)
	}
	resp.MediaID, resp.Status, resp.Status4K = &m.ID, &m.Status, &m.Status4K

	seasonStatuses, err := s.seasonStatuses(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	resp.SeasonStatuses = seasonStatuses
	return resp, nil
}

// seasonStatuses computes each season's non-4K-track status for mediaID -- see
// TVShowDetailResponse.SeasonStatuses' own doc comment for the precedence rule.
func (s *Service) seasonStatuses(ctx context.Context, mediaID int64) (map[int]db.MediaStatus, error) {
	statuses := make(map[int]db.MediaStatus)

	seasons, err := s.media.GetSeasonsByMediaID(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("listing seasons: %w", err)
	}
	for _, season := range seasons {
		if season.Status != db.MediaStatusUnknown && season.Status != db.MediaStatusDeleted {
			statuses[season.SeasonNumber] = season.Status
		}
	}

	mediaRequests, err := s.reqs.ListMediaRequestsByMediaID(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("listing media requests: %w", err)
	}
	for _, mr := range mediaRequests {
		if mr.Is4K || mr.Status == db.MediaRequestStatusDeclined || mr.Status == db.MediaRequestStatusCompleted {
			continue
		}
		seasonReqs, err := s.reqs.ListSeasonRequestsByRequestID(ctx, mr.ID)
		if err != nil {
			return nil, fmt.Errorf("listing season requests: %w", err)
		}
		for _, sr := range seasonReqs {
			if _, trackedByMedia := statuses[sr.SeasonNumber]; !trackedByMedia {
				statuses[sr.SeasonNumber] = db.MediaStatusPending
			}
		}
	}
	return statuses, nil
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
