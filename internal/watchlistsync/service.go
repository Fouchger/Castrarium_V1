// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/watchlistsync.ts, commit 66153957142510de2e3a79012322ae67f95c824a. Originally
// licensed under MIT. Ported/modified on 2026-12-18. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: reimplemented against Castrarium's own internal/watchlist and internal/requests
// services rather than TypeORM queries. Always requests non-4K (is4k: false, matching upstream
// exactly) and, for TV, every available season (AllSeasons: true, also matching upstream's
// `seasons: 'all'`). Upstream pre-filters a title already covered by one of the user's own
// existing auto-requests before even trying it; here that's left to CreateMovieRequest/
// CreateTVRequest's own duplicate check (added for this issue) returning ErrDuplicateRequest --
// same end result (skipped, debug-logged), one fewer query. Upstream also throws a dedicated
// "Missing TVDB ID from Plex Metadata" error for a TV item with no tvdbId from Plex; Castrarium's
// CreateTVRequest never needs that ID from Plex at all, it fetches TMDB's own show details
// (including TVDB ID) itself, so there's no equivalent failure mode to guard against here.
package watchlistsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/requests"
	"github.com/Fouchger/Castrarium/internal/watchlist"
)

// Service runs the watchlist-sync pass: for every user who has opted in, auto-request whatever
// on their Plex watchlist isn't already requested, available, or blocklisted.
type Service struct {
	users     *db.UserRepository
	watchlist *watchlist.Service
	requests  *requests.Service
	logger    *slog.Logger
}

// NewService builds a Service.
func NewService(users *db.UserRepository, watchlistSvc *watchlist.Service, requestsSvc *requests.Service, logger *slog.Logger) *Service {
	return &Service{users: users, watchlist: watchlistSvc, requests: requestsSvc, logger: logger}
}

// SyncAll runs one sync pass over every user with watchlist sync enabled. This is the job
// registered on internal/jobs.Scheduler (see internal/app/app.go) -- a single user's failure
// (a Plex API error, a TMDB lookup failure) is logged and skipped, never aborting the whole run.
func (s *Service) SyncAll(ctx context.Context) error {
	users, err := s.users.ListUsersWithWatchlistSync(ctx)
	if err != nil {
		return fmt.Errorf("listing watchlist-sync users: %w", err)
	}
	for _, user := range users {
		s.syncUser(ctx, user)
	}
	return nil
}

// syncUser syncs one user's watchlist, matching upstream's own two-part gate: at least one
// AutoRequest* permission, exercised per-item below against the specific media type.
func (s *Service) syncUser(ctx context.Context, user *db.User) {
	if !auth.HasAny(user.Permissions, auth.PermissionAutoRequest, auth.PermissionAutoRequestMovie, auth.PermissionAutoRequestTV) {
		return
	}

	page, err := s.watchlist.GetWatchlist(ctx, user, 1)
	if err != nil {
		s.logger.Error("fetching watchlist for sync", "userId", user.ID, "error", err)
		return
	}

	for _, item := range page.Results {
		s.syncItem(ctx, user, item)
	}
}

func (s *Service) syncItem(ctx context.Context, user *db.User, item watchlist.Item) {
	switch item.MediaType {
	case db.MediaTypeMovie:
		if !user.WatchlistSyncMovies || !auth.HasAny(user.Permissions, auth.PermissionAutoRequest, auth.PermissionAutoRequestMovie) {
			return
		}
		// A movie counts as already handled by anything other than Unknown (no request/media
		// activity yet) or Deleted (was removed, free to re-request) -- matching upstream's
		// `m.status !== UNKNOWN && m.status !== DELETED` skip condition exactly.
		if item.Status != nil && *item.Status != db.MediaStatusUnknown && *item.Status != db.MediaStatusDeleted {
			return
		}
		_, err := s.requests.CreateMovieRequest(ctx, user, requests.CreateMovieRequestInput{
			TMDBID: int64(item.TMDBID), IsAutoRequest: true,
		})
		s.logResult(user, item.Title, err)

	case db.MediaTypeTV:
		if !user.WatchlistSyncTV || !auth.HasAny(user.Permissions, auth.PermissionAutoRequest, auth.PermissionAutoRequestTV) {
			return
		}
		// A TV show only counts as already handled once it's fully Available -- a Pending/
		// Processing/PartiallyAvailable show may still have un-requested seasons, which
		// CreateTVRequest's own season filter (and ErrNoSeasonsAvailable) resolves -- matching
		// upstream's own `m.status === AVAILABLE` skip condition (Blocklisted is also skipped,
		// but CreateTVRequest already returns ErrMediaBlocklisted for that case below).
		if item.Status != nil && *item.Status == db.MediaStatusAvailable {
			return
		}
		_, err := s.requests.CreateTVRequest(ctx, user, requests.CreateTVRequestInput{
			TMDBID: int64(item.TMDBID), AllSeasons: true, IsAutoRequest: true,
		})
		s.logResult(user, item.Title, err)
	}
}

// logResult mirrors upstream's own log-level switch exactly: an expected, "this just isn't a
// good time to auto-request this" failure (permission, duplicate, quota, no seasons left) is
// debug-only; a blocklisted title is completely silent ("to avoid spam", upstream's own
// comment); anything else is a real error -- it means something is actually broken.
func (s *Service) logResult(user *db.User, title string, err error) {
	if err == nil {
		s.logger.Info("auto-requested from watchlist", "userId", user.ID, "title", title)
		return
	}
	switch {
	case errors.Is(err, requests.ErrMediaBlocklisted):
	case errors.Is(err, requests.ErrPermissionDenied),
		errors.Is(err, requests.ErrDuplicateRequest),
		errors.Is(err, requests.ErrQuotaExceeded),
		errors.Is(err, requests.ErrNoSeasonsAvailable):
		s.logger.Debug("watchlist auto-request not created", "userId", user.ID, "title", title, "error", err)
	default:
		s.logger.Error("watchlist auto-request failed", "userId", user.ID, "title", title, "error", err)
	}
}
