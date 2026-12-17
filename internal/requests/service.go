// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/entity/MediaRequest.ts (its request()/createRequest() static method), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream's override-rules system (server/lib/overrideRules.ts,
// server/entity/OverrideRule.ts) is not ported -- it is not tracked as its own Castrarium issue
// yet; a request here always resolves to the configured default server for its media
// type/4k-track unless the requester has RequestAdvanced and supplies an explicit override. The
// per-user, per-media-type quota (upstream: User.movieQuotaLimit/movieQuotaDays columns,
// admin-editable per user, falling back to the instance-wide default) is simplified to one
// instance-wide default only (GeneralSettings, #153) -- a future issue may add the per-user
// override columns upstream has; GetUserQuota's own doc comment tracks this as a real,
// disclosed gap. isAutoRequest/AUTO_REQUEST-triggered requests (e.g. from a watchlist) are out
// of scope -- this package only handles a user directly asking for something.
package requests

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
	"github.com/Fouchger/Castrarium/internal/metadata"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// ErrPermissionDenied is returned when the requester lacks the permission for the request type
// (movie/TV, standard/4K) they're attempting.
var ErrPermissionDenied = errors.New("you do not have permission to make this request")

// ErrQuotaExceeded is returned when the requester has hit their rolling-window request quota
// and lacks ManageRequests (which bypasses quota, matching upstream).
var ErrQuotaExceeded = errors.New("request quota exceeded")

// ErrDuplicateRequest is returned for a movie (or, for TV, every requested season) that already
// has a non-declined, non-completed request.
var ErrDuplicateRequest = errors.New("a request for this media already exists")

// ErrNoSeasonsAvailable is returned when every requested TV season is already requested or
// available, leaving nothing new to request.
var ErrNoSeasonsAvailable = errors.New("no seasons available to request")

// ErrMediaBlocklisted is returned when the target media's relevant status track is already
// MediaStatusBlocklisted.
var ErrMediaBlocklisted = errors.New("this media is blocklisted")

// ErrNoServerConfigured is returned when no server (explicit override or default) is configured
// for the request's media type/4k track.
var ErrNoServerConfigured = errors.New("no radarr/sonarr server is configured for this request")

// Service implements #44's request workflow: create (movie/TV), approve, decline, list.
type Service struct {
	media         *db.MediaRepository
	reqs          *db.RequestRepository
	users         *db.UserRepository
	servers       *db.MediaServerRepository
	tmdb          *metadata.TMDBClient
	settings      *db.GeneralSettingsRepository
	notifications *notifications.Manager
}

// NewService builds a Service. settings' EnableSpecialEpisodes is read fresh on every "request
// all seasons" call (#49), same as the Movie/TVQuota* fields (#153, replacing what used to be a
// QuotaConfig fixed at construction time) -- a changed setting takes effect immediately, no
// restart or re-construction needed. notifier may be nil (no notifications sent) -- most unit/
// integration tests don't need one. users is only used by ViewRequests (#91's list-enrichment) --
// every other method here predates it and doesn't touch it.
func NewService(media *db.MediaRepository, reqs *db.RequestRepository, users *db.UserRepository, servers *db.MediaServerRepository, tmdb *metadata.TMDBClient, settings *db.GeneralSettingsRepository, notifier *notifications.Manager) *Service {
	return &Service{media: media, reqs: reqs, users: users, servers: servers, tmdb: tmdb, settings: settings, notifications: notifier}
}

func canRequestMovie(permissions int64, is4k bool) bool {
	if is4k {
		return auth.HasAny(permissions, auth.PermissionRequest4K, auth.PermissionRequest4KMovie, auth.PermissionManageRequests)
	}
	return auth.HasAny(permissions, auth.PermissionRequest, auth.PermissionRequestMovie, auth.PermissionManageRequests)
}

func canRequestTV(permissions int64, is4k bool) bool {
	if is4k {
		return auth.HasAny(permissions, auth.PermissionRequest4K, auth.PermissionRequest4KTV, auth.PermissionManageRequests)
	}
	return auth.HasAny(permissions, auth.PermissionRequest, auth.PermissionRequestTV, auth.PermissionManageRequests)
}

func canAutoApproveMovie(permissions int64, is4k bool) bool {
	if is4k {
		return auth.HasAny(permissions, auth.PermissionAutoApprove4K, auth.PermissionAutoApprove4KMovie, auth.PermissionManageRequests)
	}
	return auth.HasAny(permissions, auth.PermissionAutoApprove, auth.PermissionAutoApproveMovie, auth.PermissionManageRequests)
}

func canAutoApproveTV(permissions int64, is4k bool) bool {
	if is4k {
		return auth.HasAny(permissions, auth.PermissionAutoApprove4K, auth.PermissionAutoApprove4KTV, auth.PermissionManageRequests)
	}
	return auth.HasAny(permissions, auth.PermissionAutoApprove, auth.PermissionAutoApproveTV, auth.PermissionManageRequests)
}

// checkQuota enforces limit requests per days-long rolling window, unless limit is 0
// (unlimited) or the requester can bypass quota (ManageRequests). The limit/days read fresh
// from GeneralSettings on every call (#153, replacing what used to be a QuotaConfig fixed at
// construction time) -- a changed setting takes effect immediately, no restart or
// re-construction needed.
func (s *Service) checkQuota(ctx context.Context, requesterID int64, permissions int64, mediaType db.MediaType) error {
	if auth.HasAny(permissions, auth.PermissionManageRequests) {
		return nil
	}
	generalSettings, err := s.settings.GetGeneralSettings(ctx)
	if err != nil {
		return fmt.Errorf("reading request quota settings: %w", err)
	}
	limit, days := generalSettings.MovieQuotaLimit, generalSettings.MovieQuotaDays
	if mediaType == db.MediaTypeTV {
		limit, days = generalSettings.TVQuotaLimit, generalSettings.TVQuotaDays
	}
	if limit <= 0 {
		return nil
	}
	since := time.Now().AddDate(0, 0, -days)
	count, err := s.reqs.CountRecentRequestsByUser(ctx, requesterID, mediaType, since)
	if err != nil {
		return fmt.Errorf("checking request quota: %w", err)
	}
	if count >= limit {
		return ErrQuotaExceeded
	}
	return nil
}

// QuotaStatus is one media type's quota state for a user -- #169, verified against
// seerr-team/seerr's own QuotaStatus shape (server/interfaces/api/userInterfaces.ts, commit
// a60e1da). Unlike upstream's optional (pointer) Days/Limit/Remaining, these stay plain ints
// using Castrarium's own established 0-means-unlimited convention (matching
// GeneralSettings.MovieQuotaLimit and friends) -- Remaining/Restricted are only meaningful when
// Limit > 0.
type QuotaStatus struct {
	Days       int  `json:"days"`
	Limit      int  `json:"limit"`
	Used       int  `json:"used"`
	Remaining  int  `json:"remaining"`
	Restricted bool `json:"restricted"`
}

// UserQuota is one user's quota state across both request types -- GET /user/{id}/quota's
// response shape.
type UserQuota struct {
	Movie QuotaStatus `json:"movie"`
	TV    QuotaStatus `json:"tv"`
}

// GetUserQuota computes target's current quota usage for both request types, the same
// instance-wide limit/days checkQuota enforces, read fresh from GeneralSettings. A target who
// holds ManageUsers always gets Limit 0 (unlimited) regardless of the configured default --
// matching upstream's own canBypass check in User.getQuota() (Permission.MANAGE_USERS
// specifically, not MANAGE_REQUESTS -- a deliberate, verified difference from checkQuota's own
// enforcement bypass above), evaluated against the *target* user's own permissions, not the
// caller's: an admin never has a personal quota, whoever is looking at their profile.
//
// TV quota counts media_requests rows, not individual seasons (unlike upstream's own season-
// level SUM) -- matching checkQuota's own existing, already-shipped enforcement semantics
// (CountRecentRequestsByUser), not a new simplification introduced here. Changing that to match
// upstream's per-season counting would change enforcement behavior too, out of scope for a
// display-only issue.
func (s *Service) GetUserQuota(ctx context.Context, target *db.User) (*UserQuota, error) {
	generalSettings, err := s.settings.GetGeneralSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading request quota settings: %w", err)
	}
	movie, err := s.quotaStatus(ctx, target, db.MediaTypeMovie, generalSettings.MovieQuotaLimit, generalSettings.MovieQuotaDays)
	if err != nil {
		return nil, err
	}
	tv, err := s.quotaStatus(ctx, target, db.MediaTypeTV, generalSettings.TVQuotaLimit, generalSettings.TVQuotaDays)
	if err != nil {
		return nil, err
	}
	return &UserQuota{Movie: *movie, TV: *tv}, nil
}

func (s *Service) quotaStatus(ctx context.Context, target *db.User, mediaType db.MediaType, limit, days int) (*QuotaStatus, error) {
	if auth.HasAny(target.Permissions, auth.PermissionManageUsers) {
		limit = 0
	}
	if limit <= 0 {
		return &QuotaStatus{Days: days, Limit: 0}, nil
	}
	since := time.Now().AddDate(0, 0, -days)
	used, err := s.reqs.CountRecentRequestsByUser(ctx, target.ID, mediaType, since)
	if err != nil {
		return nil, fmt.Errorf("counting requests for quota: %w", err)
	}
	remaining := limit - used
	if remaining < 0 {
		remaining = 0
	}
	return &QuotaStatus{Days: days, Limit: limit, Used: used, Remaining: remaining, Restricted: remaining <= 0}, nil
}

// findOrCreateMedia looks up an existing Media row for tmdbID/mediaType, or creates one with
// PENDING status on whichever track (standard/4K) this request targets -- matching upstream's
// "move UNKNOWN/DELETED to PENDING on the relevant track" behavior either way.
func (s *Service) findOrCreateMedia(ctx context.Context, mediaType db.MediaType, tmdbID int64, tvdbID *int64, is4k bool) (*db.Media, error) {
	media, err := s.media.GetMediaByTMDBID(ctx, tmdbID, mediaType)
	if errors.Is(err, db.ErrMediaNotFound) {
		status, status4k := db.MediaStatusUnknown, db.MediaStatusUnknown
		if is4k {
			status4k = db.MediaStatusPending
		} else {
			status = db.MediaStatusPending
		}
		return s.media.CreateMedia(ctx, mediaType, tmdbID, tvdbID, status, status4k)
	}
	if err != nil {
		return nil, fmt.Errorf("looking up media: %w", err)
	}

	track := media.Status
	if is4k {
		track = media.Status4K
	}
	if track == db.MediaStatusUnknown || track == db.MediaStatusDeleted {
		media, err = s.media.UpdateMediaStatusTrack(ctx, media.ID, is4k, db.MediaStatusPending)
		if err != nil {
			return nil, fmt.Errorf("updating media status: %w", err)
		}
	}
	return media, nil
}

func mediaStatusTrack(media *db.Media, is4k bool) db.MediaStatus {
	if is4k {
		return media.Status4K
	}
	return media.Status
}

// radarrClientFor builds a mediaservers.RadarrClient for server.
func radarrClientFor(server *db.RadarrServer) *mediaservers.RadarrClient {
	cfg := mediaservers.ServerConfig{Hostname: server.Hostname, Port: server.Port, UseSSL: server.UseSSL, APIKey: server.APIKey}
	if server.URLBase != nil {
		cfg.URLBase = *server.URLBase
	}
	return mediaservers.NewRadarrClient(cfg.BaseURL(), server.APIKey)
}

// sonarrClientFor builds a mediaservers.SonarrClient for server.
func sonarrClientFor(server *db.SonarrServer) *mediaservers.SonarrClient {
	cfg := mediaservers.ServerConfig{Hostname: server.Hostname, Port: server.Port, UseSSL: server.UseSSL, APIKey: server.APIKey}
	if server.URLBase != nil {
		cfg.URLBase = *server.URLBase
	}
	return mediaservers.NewSonarrClient(cfg.BaseURL(), server.APIKey)
}
