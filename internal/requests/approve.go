package requests

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// ErrAlreadyDecided is returned by ApproveRequest/DeclineRequest for a request that's already
// been approved or declined -- the caller should treat this as "nothing to do," not retry.
var ErrAlreadyDecided = errors.New("this request has already been approved or declined")

// ApproveRequest sends requestID to the resolved Radarr/Sonarr server and, only once that
// succeeds, flips its status to Approved (modifiedByID recorded). Returns
// db.ErrMediaRequestNotFound if requestID doesn't exist, or ErrAlreadyDecided if it's already
// been approved or declined -- callers (HTTP layer) are responsible for checking the approver
// holds ManageRequests; this method doesn't re-check.
//
// The status update happens last, after the TMDB lookup and the Radarr/Sonarr send, rather than
// first: a request whose send fails (bad TMDB id, Radarr/Sonarr unreachable, etc.) is left exactly
// as it was -- still Pending -- so retrying Approve just works, instead of leaving it stuck in
// Approved with a 500 and no way back to Pending (#100).
func (s *Service) ApproveRequest(ctx context.Context, approverID, requestID int64) (*db.MediaRequest, error) {
	req, err := s.reqs.GetMediaRequestByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if req.Status != db.MediaRequestStatusPending {
		return nil, ErrAlreadyDecided
	}

	media, err := s.media.GetMediaByID(ctx, req.MediaID)
	if err != nil {
		return nil, fmt.Errorf("looking up media: %w", err)
	}

	var title string
	if req.MediaType == db.MediaTypeMovie {
		movie, err := s.tmdb.GetMovie(ctx, int(media.TMDBID), "")
		if err != nil {
			return nil, fmt.Errorf("looking up tmdb movie: %w", err)
		}
		if err := s.sendMovieToRadarr(ctx, media, req, movie.Title, movie.ReleaseDate); err != nil {
			return nil, err
		}
		title = movie.Title
	} else {
		seasonReqs, err := s.reqs.ListSeasonRequestsByRequestID(ctx, req.ID)
		if err != nil {
			return nil, fmt.Errorf("listing season requests: %w", err)
		}
		seasons := make([]int, len(seasonReqs))
		for i, sr := range seasonReqs {
			seasons[i] = sr.SeasonNumber
		}

		detail, err := s.tmdb.GetTVShowDetails(ctx, int(media.TMDBID), "", "")
		if err != nil {
			return nil, fmt.Errorf("looking up tmdb tv show: %w", err)
		}
		if err := s.sendSeriesToSonarr(ctx, media, req, seasons, detail.TVDBID); err != nil {
			return nil, err
		}
		title = detail.Name
	}

	updated, err := s.reqs.UpdateMediaRequestStatus(ctx, requestID, db.MediaRequestStatusApproved, &approverID)
	if err != nil {
		return nil, fmt.Errorf("approving request: %w", err)
	}
	s.notify(ctx, notifications.EventMediaApproved, title)
	return updated, nil
}

// DeclineRequest declines requestID (status -> Declined, modifiedByID recorded). Returns
// db.ErrMediaRequestNotFound if requestID doesn't exist, or ErrAlreadyDecided if it's already
// been approved or declined.
func (s *Service) DeclineRequest(ctx context.Context, approverID, requestID int64) (*db.MediaRequest, error) {
	req, err := s.reqs.GetMediaRequestByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if req.Status != db.MediaRequestStatusPending {
		return nil, ErrAlreadyDecided
	}

	updated, err := s.reqs.UpdateMediaRequestStatus(ctx, requestID, db.MediaRequestStatusDeclined, &approverID)
	if err != nil {
		return nil, fmt.Errorf("declining request: %w", err)
	}

	if subject, err := s.requestSubject(ctx, updated); err == nil {
		s.notify(ctx, notifications.EventMediaDeclined, subject)
	}
	return updated, nil
}

// requestSubject looks up the title (movie or TV show) a request is for, for use as a
// notification's subject line.
func (s *Service) requestSubject(ctx context.Context, req *db.MediaRequest) (string, error) {
	media, err := s.media.GetMediaByID(ctx, req.MediaID)
	if err != nil {
		return "", fmt.Errorf("looking up media: %w", err)
	}
	if req.MediaType == db.MediaTypeMovie {
		movie, err := s.tmdb.GetMovie(ctx, int(media.TMDBID), "")
		if err != nil {
			return "", fmt.Errorf("looking up tmdb movie: %w", err)
		}
		return movie.Title, nil
	}
	detail, err := s.tmdb.GetTVShowDetails(ctx, int(media.TMDBID), "", "")
	if err != nil {
		return "", fmt.Errorf("looking up tmdb tv show: %w", err)
	}
	return detail.Name, nil
}

// ListRequestsByUser lists userID's own requests, most recent first.
func (s *Service) ListRequestsByUser(ctx context.Context, userID int64) ([]*db.MediaRequest, error) {
	return s.reqs.ListMediaRequestsByUserID(ctx, userID)
}

// ListAllRequests lists every request in the system, most recent first -- the admin approve/
// decline queue (#91). The HTTP layer is responsible for checking the caller holds
// ManageRequests/RequestView before calling this; it isn't re-checked here.
func (s *Service) ListAllRequests(ctx context.Context) ([]*db.MediaRequest, error) {
	return s.reqs.ListAllMediaRequests(ctx)
}

// DeleteRequest removes requestID entirely. The HTTP layer is responsible for checking the
// caller holds ManageRequests before calling this; it isn't re-checked here. Returns
// db.ErrMediaRequestNotFound if requestID doesn't exist.
func (s *Service) DeleteRequest(ctx context.Context, requestID int64) error {
	return s.reqs.DeleteMediaRequest(ctx, requestID)
}
