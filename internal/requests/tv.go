package requests

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
	"github.com/Fouchger/Castrarium/internal/metadata"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// CreateTVRequestInput configures Service.CreateTVRequest. Exactly one of Seasons or AllSeasons
// should be meaningful: if AllSeasons is true, Seasons is ignored and every season with at
// least one aired episode (season 0 -- specials -- excluded, matching upstream's default) is
// requested.
type CreateTVRequestInput struct {
	TMDBID     int64
	Is4K       bool
	Seasons    []int
	AllSeasons bool
	ServerID   *int64
	ProfileID  *int64
	RootFolder *string
	// IsAutoRequest marks the request as placed by the watchlist-sync job (#154) rather than a
	// direct user action. See CreateMovieRequestInput.IsAutoRequest's own doc comment.
	IsAutoRequest bool
}

// CreateTVRequest creates a request for one or more seasons of a TV show, auto-approving (and
// immediately sending it to Sonarr) if the requester holds the relevant auto-approve
// permission. Seasons already requested (non-declined/non-completed) or already available are
// silently dropped from the request, matching upstream -- not an error unless that leaves
// nothing to request at all (ErrNoSeasonsAvailable).
func (s *Service) CreateTVRequest(ctx context.Context, requester *db.User, in CreateTVRequestInput) (*db.MediaRequest, error) {
	if !canRequestTV(requester.Permissions, in.Is4K) {
		return nil, ErrPermissionDenied
	}

	detail, err := s.tmdb.GetTVShowDetails(ctx, int(in.TMDBID), "", "")
	if err != nil {
		return nil, fmt.Errorf("looking up tmdb tv show: %w", err)
	}

	wantSeasons := in.Seasons
	if in.AllSeasons {
		wantSeasons = nil
		for _, season := range detail.Seasons {
			if season.EpisodeCount > 0 {
				wantSeasons = append(wantSeasons, season.SeasonNumber)
			}
		}

		// #49: EnableSpecialEpisodes (default false, matching upstream) excludes season 0
		// ("Specials") from "all seasons" unless explicitly turned on.
		generalSettings, err := s.settings.GetGeneralSettings(ctx)
		if err != nil {
			return nil, fmt.Errorf("reading general settings: %w", err)
		}
		if !generalSettings.EnableSpecialEpisodes {
			filtered := wantSeasons[:0]
			for _, sn := range wantSeasons {
				if sn != 0 {
					filtered = append(filtered, sn)
				}
			}
			wantSeasons = filtered
		}
	}

	tvdbID := detail.TVDBID
	media, err := s.findOrCreateMedia(ctx, db.MediaTypeTV, in.TMDBID, &tvdbID, in.Is4K)
	if err != nil {
		return nil, err
	}
	if mediaStatusTrack(media, in.Is4K) == db.MediaStatusBlocklisted {
		return nil, ErrMediaBlocklisted
	}

	if in.IsAutoRequest {
		alreadyAutoRequested, err := s.hasExistingAutoRequest(ctx, media.ID, in.Is4K, requester.ID)
		if err != nil {
			return nil, err
		}
		if alreadyAutoRequested {
			// Don't let the watchlist-sync job re-request this title every cycle -- e.g. a
			// declined auto-request's seasons aren't excluded by the filter below, so without
			// this check a new auto-request would be recreated on every sync pass.
			return nil, ErrDuplicateRequest
		}
	}

	finalSeasons, err := s.filterAlreadyRequestedOrAvailableSeasons(ctx, media, in.Is4K, wantSeasons)
	if err != nil {
		return nil, err
	}
	if len(finalSeasons) == 0 {
		return nil, ErrNoSeasonsAvailable
	}

	if err := s.checkQuota(ctx, requester.ID, requester.Permissions, db.MediaTypeTV); err != nil {
		return nil, err
	}

	serverID, profileID, rootFolder, err := s.resolveTVTarget(ctx, requester, in)
	if err != nil {
		return nil, err
	}

	status := db.MediaRequestStatusPending
	var modifiedBy *int64
	if canAutoApproveTV(requester.Permissions, in.Is4K) {
		status = db.MediaRequestStatusApproved
		modifiedBy = &requester.ID
	}

	req, err := s.reqs.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: media.ID, RequestedByID: requester.ID, ModifiedByID: modifiedBy,
		MediaType: db.MediaTypeTV, Status: status, Is4K: in.Is4K,
		ServerID: serverID, ProfileID: profileID, RootFolder: rootFolder,
		IsAutoRequest: in.IsAutoRequest,
	})
	if err != nil {
		return nil, fmt.Errorf("creating tv request: %w", err)
	}

	for _, sn := range finalSeasons {
		if _, err := s.reqs.CreateSeasonRequest(ctx, req.ID, sn, status); err != nil {
			return nil, fmt.Errorf("creating season request for season %d: %w", sn, err)
		}
	}

	if status == db.MediaRequestStatusApproved {
		// #298: route anime (by TMDB keyword, see internal/metadata.IsAnime) through Sonarr's
		// anime-specific profile/root-folder/language-profile/tags/series-type overrides.
		isAnime := metadata.IsAnime(detail.Keywords)
		if err := s.sendSeriesToSonarr(ctx, media, req, finalSeasons, detail.TVDBID, isAnime); err != nil {
			return nil, err
		}
		s.notify(ctx, notifications.EventMediaAutoApproved, detail.Name)
	} else {
		s.notify(ctx, notifications.EventMediaPending, detail.Name)
	}

	return req, nil
}

// filterAlreadyRequestedOrAvailableSeasons drops any season from wantSeasons that already has a
// non-declined/non-completed request, or is already available/processing -- matching upstream's
// existingSeasons computation.
func (s *Service) filterAlreadyRequestedOrAvailableSeasons(ctx context.Context, media *db.Media, is4k bool, wantSeasons []int) ([]int, error) {
	existing := make(map[int]bool)

	requests, err := s.reqs.ListMediaRequestsByMediaID(ctx, media.ID)
	if err != nil {
		return nil, fmt.Errorf("listing existing requests: %w", err)
	}
	for _, r := range requests {
		if r.Is4K != is4k || r.Status == db.MediaRequestStatusDeclined {
			continue
		}
		seasonReqs, err := s.reqs.ListSeasonRequestsByRequestID(ctx, r.ID)
		if err != nil {
			return nil, fmt.Errorf("listing season requests: %w", err)
		}
		for _, sr := range seasonReqs {
			existing[sr.SeasonNumber] = true
		}
	}

	seasons, err := s.media.GetSeasonsByMediaID(ctx, media.ID)
	if err != nil {
		return nil, fmt.Errorf("listing seasons: %w", err)
	}
	for _, season := range seasons {
		track := season.Status
		if is4k {
			track = season.Status4K
		}
		if track != db.MediaStatusUnknown && track != db.MediaStatusDeleted {
			existing[season.SeasonNumber] = true
		}
	}

	var final []int
	for _, sn := range wantSeasons {
		if !existing[sn] {
			final = append(final, sn)
		}
	}
	return final, nil
}

// hasExistingAutoRequest reports whether requesterID already has an auto-request (any status)
// for media at is4k -- see CreateTVRequest's own call site.
func (s *Service) hasExistingAutoRequest(ctx context.Context, mediaID int64, is4k bool, requesterID int64) (bool, error) {
	existing, err := s.reqs.ListMediaRequestsByMediaID(ctx, mediaID)
	if err != nil {
		return false, fmt.Errorf("checking for an existing auto-request: %w", err)
	}
	for _, r := range existing {
		if r.IsAutoRequest && r.Is4K == is4k && r.RequestedByID == requesterID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) resolveTVTarget(ctx context.Context, requester *db.User, in CreateTVRequestInput) (serverID, profileID *int64, rootFolder *string, err error) {
	canOverride := auth.HasAny(requester.Permissions, auth.PermissionRequestAdvanced, auth.PermissionManageRequests)
	if canOverride && in.ServerID != nil {
		server, err := s.servers.GetSonarrServerByID(ctx, *in.ServerID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("looking up requested sonarr server: %w", err)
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

	server, err := s.servers.GetDefaultSonarrServer(ctx, in.Is4K)
	if errors.Is(err, db.ErrMediaServerNotFound) {
		return nil, nil, nil, ErrNoServerConfigured
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("looking up default sonarr server: %w", err)
	}
	return &server.ID, &server.QualityProfileID, &server.RootFolder, nil
}

// sendSeriesToSonarr adds the series to its resolved Sonarr server, with the given seasons
// monitored. tvdbID is passed in by the caller (rather than read from media.TVDBID) so this
// works correctly even if the Media record's own TVDBID hasn't been backfilled yet. isAnime
// (#298) selects the server's anime-specific quality profile/root folder/language profile/
// tags/series type in place of its normal ones, each falling back to the normal field when its
// anime-specific override is unset -- see resolveSonarrAnimeOverrides.
func (s *Service) sendSeriesToSonarr(ctx context.Context, media *db.Media, req *db.MediaRequest, seasons []int, tvdbID int64, isAnime bool) error {
	server, err := s.sonarrServerForRequest(ctx, req)
	if err != nil {
		return err
	}

	profileID, languageProfileID, rootFolder, seriesType, baseTags := resolveSonarrAnimeOverrides(server, isAnime)

	if req.ProfileID != nil {
		profileID = *req.ProfileID
	}
	if req.RootFolder != nil {
		rootFolder = *req.RootFolder
	}
	if req.LanguageProfileID != nil {
		languageProfileID = req.LanguageProfileID
	}
	if req.Tags != nil {
		baseTags = req.Tags
	}

	client := sonarrClientFor(server)
	tags := s.withRequesterTag(ctx, server.TagRequests, req.RequestedByID, req.ID, baseTags,
		func(ctx context.Context, userID int64, displayName string) (int64, error) {
			return resolveOrCreateSonarrTag(ctx, client, userID, displayName)
		})

	added, err := client.AddSeries(ctx, mediaservers.AddSeriesOptions{
		TVDBID: tvdbID, QualityProfileID: profileID, LanguageProfileID: languageProfileID,
		Seasons: seasons, SeasonFolder: server.SeasonFolder, RootFolderPath: rootFolder,
		SeriesType: seriesType, Tags: tags, Monitored: true, SearchNow: !server.PreventSearch,
	})
	if err != nil {
		return fmt.Errorf("adding series to sonarr: %w", err)
	}

	if _, err := s.media.UpdateMediaServiceLink(ctx, media.ID, req.Is4K, &server.ID, &added.ID, &added.TitleSlug); err != nil {
		return fmt.Errorf("recording sonarr service link: %w", err)
	}
	if _, err := s.media.UpdateMediaStatusTrack(ctx, media.ID, req.Is4K, db.MediaStatusProcessing); err != nil {
		return fmt.Errorf("updating media status: %w", err)
	}
	for _, sn := range seasons {
		if err := s.updateSeasonStatusTrack(ctx, media.ID, sn, req.Is4K, db.MediaStatusProcessing); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) sonarrServerForRequest(ctx context.Context, req *db.MediaRequest) (*db.SonarrServer, error) {
	if req.ServerID != nil {
		return s.servers.GetSonarrServerByID(ctx, *req.ServerID)
	}
	return s.servers.GetDefaultSonarrServer(ctx, req.Is4K)
}

func (s *Service) updateSeasonStatusTrack(ctx context.Context, mediaID int64, seasonNumber int, is4k bool, status db.MediaStatus) error {
	seasons, err := s.media.GetSeasonsByMediaID(ctx, mediaID)
	if err != nil {
		return fmt.Errorf("listing seasons: %w", err)
	}
	for _, season := range seasons {
		if season.SeasonNumber != seasonNumber {
			continue
		}
		newStatus, new4k := season.Status, season.Status4K
		if is4k {
			new4k = status
		} else {
			newStatus = status
		}
		if _, err := s.media.UpdateSeasonStatus(ctx, season.ID, newStatus, new4k); err != nil {
			return fmt.Errorf("updating season %d status: %w", seasonNumber, err)
		}
		return nil
	}
	return nil
}
