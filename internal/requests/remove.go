package requests

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
)

// ErrNoServiceRecord is returned by RemoveFromService when requestID's underlying title was
// never actually added to its configured Radarr/Sonarr server's own library (a Pending request
// that was never approved, or one whose send failed before the title was created there) --
// there is nothing to remove.
var ErrNoServiceRecord = errors.New("this title was never added to Radarr/Sonarr")

// RemoveFromService removes requestID's underlying title from its configured Radarr/Sonarr
// server's own library -- #164's "Remove from Radarr/Sonarr" action. This only removes the
// title from Radarr/Sonarr; it does not touch the request row itself (a caller that also wants
// the request gone should call DeleteRequest separately, same as real Seerr keeps these as two
// distinct actions). The caller (HTTP layer) is responsible for checking the caller holds
// ManageRequests; this method doesn't re-check.
func (s *Service) RemoveFromService(ctx context.Context, requestID int64, deleteFiles bool) error {
	req, err := s.reqs.GetMediaRequestByID(ctx, requestID)
	if err != nil {
		return err
	}
	media, err := s.media.GetMediaByID(ctx, req.MediaID)
	if err != nil {
		return fmt.Errorf("looking up media for request %d: %w", req.ID, err)
	}

	if req.MediaType == db.MediaTypeMovie {
		return s.removeMovieFromRadarr(ctx, req, media, deleteFiles)
	}
	return s.removeSeriesFromSonarr(ctx, req, media, deleteFiles)
}

func (s *Service) removeMovieFromRadarr(ctx context.Context, req *db.MediaRequest, media *db.Media, deleteFiles bool) error {
	server, err := s.radarrServerForRequest(ctx, req)
	if err != nil {
		return err
	}
	client := radarrClientFor(server)
	movie, err := client.GetMovieByTMDBID(ctx, media.TMDBID)
	if err != nil {
		return fmt.Errorf("looking up radarr movie: %w", err)
	}
	if movie.ID == 0 {
		return ErrNoServiceRecord
	}
	return client.DeleteMovie(ctx, movie.ID, deleteFiles)
}

func (s *Service) removeSeriesFromSonarr(ctx context.Context, req *db.MediaRequest, media *db.Media, deleteFiles bool) error {
	server, err := s.sonarrServerForRequest(ctx, req)
	if err != nil {
		return err
	}
	// tvdbId isn't guaranteed to be backfilled on the Media record -- same reasoning as
	// sendSeriesToSonarr's own tvdbID parameter (tv.go), re-fetched from TMDB rather than
	// trusted from storage.
	detail, err := s.tmdb.GetTVShowDetails(ctx, int(media.TMDBID), "", "")
	if err != nil {
		return fmt.Errorf("looking up tmdb tv show: %w", err)
	}
	client := sonarrClientFor(server)
	series, err := client.GetSeriesByTVDBID(ctx, detail.TVDBID)
	if err != nil {
		return fmt.Errorf("looking up sonarr series: %w", err)
	}
	if series.ID == 0 {
		return ErrNoServiceRecord
	}
	return client.DeleteSeries(ctx, series.ID, deleteFiles)
}
