package requests

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// CreateMovieRequestInput configures Service.CreateMovieRequest.
type CreateMovieRequestInput struct {
	TMDBID int64
	Is4K   bool
	// ServerID/ProfileID/RootFolder override the default server/profile/root folder -- honored
	// only if the requester holds RequestAdvanced; otherwise silently ignored, matching
	// upstream's own "advanced users pick these in the modal" gate.
	ServerID   *int64
	ProfileID  *int64
	RootFolder *string
	// IsAutoRequest marks the request as placed by the watchlist-sync job (#154) rather than a
	// direct user action. Stored on the request so a later sync pass can recognize and skip a
	// title it already auto-requested -- see the duplicate check below.
	IsAutoRequest bool
}

// CreateMovieRequest creates a request for a movie, auto-approving (and immediately sending it
// to Radarr) if the requester holds the relevant auto-approve permission.
func (s *Service) CreateMovieRequest(ctx context.Context, requester *db.User, in CreateMovieRequestInput) (*db.MediaRequest, error) {
	if !canRequestMovie(requester.Permissions, in.Is4K) {
		return nil, ErrPermissionDenied
	}
	if err := s.checkQuota(ctx, requester.ID, requester.Permissions, db.MediaTypeMovie); err != nil {
		return nil, err
	}

	movie, err := s.tmdb.GetMovie(ctx, int(in.TMDBID), "")
	if err != nil {
		return nil, fmt.Errorf("looking up tmdb movie: %w", err)
	}

	media, err := s.findOrCreateMedia(ctx, db.MediaTypeMovie, in.TMDBID, nil, in.Is4K)
	if err != nil {
		return nil, err
	}
	if mediaStatusTrack(media, in.Is4K) == db.MediaStatusBlocklisted {
		return nil, ErrMediaBlocklisted
	}

	existing, err := s.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
	if err != nil {
		return nil, fmt.Errorf("checking for an existing request: %w", err)
	}
	for _, r := range existing {
		if r.Is4K == in.Is4K && r.Status != db.MediaRequestStatusDeclined {
			return nil, ErrDuplicateRequest
		}
		// If this user already has an auto-request for this title (whatever its status), don't
		// let the watchlist-sync job re-request it every cycle -- e.g. a declined auto-request
		// would otherwise look re-requestable above but get recreated on every sync pass.
		if in.IsAutoRequest && r.IsAutoRequest && r.Is4K == in.Is4K && r.RequestedByID == requester.ID {
			return nil, ErrDuplicateRequest
		}
	}

	serverID, profileID, rootFolder, err := s.resolveMovieTarget(ctx, requester, in)
	if err != nil {
		return nil, err
	}

	status := db.MediaRequestStatusPending
	var modifiedBy *int64
	if canAutoApproveMovie(requester.Permissions, in.Is4K) {
		status = db.MediaRequestStatusApproved
		modifiedBy = &requester.ID
	}

	req, err := s.reqs.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: media.ID, RequestedByID: requester.ID, ModifiedByID: modifiedBy,
		MediaType: db.MediaTypeMovie, Status: status, Is4K: in.Is4K,
		ServerID: serverID, ProfileID: profileID, RootFolder: rootFolder,
		IsAutoRequest: in.IsAutoRequest,
	})
	if err != nil {
		return nil, fmt.Errorf("creating movie request: %w", err)
	}

	if status == db.MediaRequestStatusApproved {
		if err := s.sendMovieToRadarr(ctx, media, req, movie.Title, movie.ReleaseDate); err != nil {
			return nil, err
		}
		s.notify(ctx, notifications.EventMediaAutoApproved, movie.Title)
	} else {
		s.notify(ctx, notifications.EventMediaPending, movie.Title)
	}

	return req, nil
}

// notify fans event out to every configured notification agent, if any (s.notifications may be
// nil -- most tests don't configure one). Failures are logged by the Manager itself and never
// bubble up here -- notification delivery must never fail the request/approval it's reporting.
func (s *Service) notify(ctx context.Context, event notifications.Event, subject string) {
	if s.notifications == nil {
		return
	}
	s.notifications.Send(ctx, notifications.Notification{Event: event, Subject: subject})
}

// resolveMovieTarget picks the server/profile/root folder a movie request targets: the
// requester's own override if they hold RequestAdvanced and supplied one, otherwise the
// configured default server for is4k.
func (s *Service) resolveMovieTarget(ctx context.Context, requester *db.User, in CreateMovieRequestInput) (serverID, profileID *int64, rootFolder *string, err error) {
	canOverride := auth.HasAny(requester.Permissions, auth.PermissionRequestAdvanced, auth.PermissionManageRequests)
	if canOverride && in.ServerID != nil {
		server, err := s.servers.GetRadarrServerByID(ctx, *in.ServerID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("looking up requested radarr server: %w", err)
		}
		profile := server.QualityProfileID
		if in.ProfileID != nil {
			profile = *in.ProfileID
		}
		folder := server.RootFolder
		if in.RootFolder != nil {
			folder = *in.RootFolder
		}
		return &server.ID, &profile, &folder, nil
	}

	server, err := s.servers.GetDefaultRadarrServer(ctx, in.Is4K)
	if errors.Is(err, db.ErrMediaServerNotFound) {
		return nil, nil, nil, ErrNoServerConfigured
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("looking up default radarr server: %w", err)
	}
	return &server.ID, &server.QualityProfileID, &server.RootFolder, nil
}

// sendMovieToRadarr adds the movie to its resolved Radarr server and records the resulting
// external-service link + Processing status on the Media record.
func (s *Service) sendMovieToRadarr(ctx context.Context, media *db.Media, req *db.MediaRequest, title, releaseDate string) error {
	server, err := s.radarrServerForRequest(ctx, req)
	if err != nil {
		return err
	}

	year := 0
	if len(releaseDate) >= 4 {
		year, _ = strconv.Atoi(releaseDate[:4])
	}
	profileID := server.QualityProfileID
	if req.ProfileID != nil {
		profileID = *req.ProfileID
	}
	rootFolder := server.RootFolder
	if req.RootFolder != nil {
		rootFolder = *req.RootFolder
	}

	client := radarrClientFor(server)
	tags := s.withRequesterTag(ctx, server.TagRequests, req.RequestedByID, req.ID, req.Tags,
		func(ctx context.Context, userID int64, displayName string) (int64, error) {
			return resolveOrCreateRadarrTag(ctx, client, userID, displayName)
		})

	added, err := client.AddMovie(ctx, mediaservers.AddMovieOptions{
		Title: title, TMDBID: media.TMDBID, Year: year, QualityProfileID: profileID,
		RootFolderPath: rootFolder, MinimumAvailability: server.MinimumAvailability,
		Tags: tags, Monitored: true, SearchNow: !server.PreventSearch,
	})
	if err != nil {
		return fmt.Errorf("adding movie to radarr: %w", err)
	}

	if _, err := s.media.UpdateMediaServiceLink(ctx, media.ID, req.Is4K, &server.ID, &added.ID, &added.TitleSlug); err != nil {
		return fmt.Errorf("recording radarr service link: %w", err)
	}
	if _, err := s.media.UpdateMediaStatusTrack(ctx, media.ID, req.Is4K, db.MediaStatusProcessing); err != nil {
		return fmt.Errorf("updating media status: %w", err)
	}
	return nil
}

func (s *Service) radarrServerForRequest(ctx context.Context, req *db.MediaRequest) (*db.RadarrServer, error) {
	if req.ServerID != nil {
		return s.servers.GetRadarrServerByID(ctx, *req.ServerID)
	}
	return s.servers.GetDefaultRadarrServer(ctx, req.Is4K)
}
