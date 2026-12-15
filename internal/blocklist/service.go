// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/entity/Blocklist.ts's addToBlocklist and server/routes/blocklist.ts's DELETE handler
// (permission-boundary and find-or-create/status-reset logic adapted, not transliterated),
// commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: Unblock resets the Media record's status (both tracks, to Unknown) rather than
// deleting the whole Media row the way upstream's DELETE /blocklist/:id handler does -- deleting
// the row would cascade-delete any MediaRequest history that references it via Castrarium's own
// FK constraints, a destructive side effect worth avoiding. Collection-level
// blocklisting/unblocklisting (POST/DELETE /blocklist/collection/:id) is out of scope -- a real
// tracked gap, not a silent drop.
package blocklist

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

// ErrPermissionDenied is returned when the requester lacks the permission for the operation
// they're attempting.
var ErrPermissionDenied = errors.New("you do not have permission to do that")

// Service implements #51's blocklist workflow.
type Service struct {
	blocklist *db.BlocklistRepository
	media     *db.MediaRepository
}

// NewService builds a Service.
func NewService(blocklist *db.BlocklistRepository, media *db.MediaRepository) *Service {
	return &Service{blocklist: blocklist, media: media}
}

// Block blocks tmdbID/mediaType -- it (and any Media record for it, existing or newly created)
// is marked MediaStatusBlocklisted on both the standard and 4K tracks, so #44's request
// workflow rejects any future request for it. Returns ErrPermissionDenied if requester lacks
// PermissionManageBlocklist, or db.ErrAlreadyBlocklisted if it's already blocked.
func (s *Service) Block(ctx context.Context, requester *db.User, tmdbID int64, mediaType db.MediaType, title *string) (*db.BlocklistEntry, error) {
	if !auth.HasAny(requester.Permissions, auth.PermissionManageBlocklist) {
		return nil, ErrPermissionDenied
	}

	entry, err := s.blocklist.Create(ctx, tmdbID, mediaType, title, requester.ID)
	if err != nil {
		return nil, err
	}

	media, err := s.media.GetMediaByTMDBID(ctx, tmdbID, mediaType)
	if errors.Is(err, db.ErrMediaNotFound) {
		if _, err := s.media.CreateMedia(ctx, mediaType, tmdbID, nil, db.MediaStatusBlocklisted, db.MediaStatusBlocklisted); err != nil {
			return nil, fmt.Errorf("creating blocklisted media record: %w", err)
		}
		return entry, nil
	}
	if err != nil {
		return nil, fmt.Errorf("looking up media: %w", err)
	}
	if _, err := s.media.UpdateMediaStatus(ctx, media.ID, db.MediaStatusBlocklisted, db.MediaStatusBlocklisted); err != nil {
		return nil, fmt.Errorf("updating media status: %w", err)
	}
	return entry, nil
}

// Unblock unblocks tmdbID/mediaType, resetting any Media record's status (both tracks) back to
// Unknown. Returns ErrPermissionDenied if requester lacks PermissionManageBlocklist, or
// db.ErrBlocklistEntryNotFound if it isn't blocked.
func (s *Service) Unblock(ctx context.Context, requester *db.User, tmdbID int64, mediaType db.MediaType) error {
	if !auth.HasAny(requester.Permissions, auth.PermissionManageBlocklist) {
		return ErrPermissionDenied
	}

	if err := s.blocklist.Delete(ctx, tmdbID, mediaType); err != nil {
		return err
	}

	media, err := s.media.GetMediaByTMDBID(ctx, tmdbID, mediaType)
	if errors.Is(err, db.ErrMediaNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("looking up media: %w", err)
	}
	if _, err := s.media.UpdateMediaStatus(ctx, media.ID, db.MediaStatusUnknown, db.MediaStatusUnknown); err != nil {
		return fmt.Errorf("resetting media status: %w", err)
	}
	return nil
}

// List lists every blocklisted title. Returns ErrPermissionDenied if requester lacks
// PermissionManageBlocklist or PermissionViewBlocklist.
func (s *Service) List(ctx context.Context, requester *db.User) ([]*db.BlocklistEntry, error) {
	if !auth.HasAny(requester.Permissions, auth.PermissionManageBlocklist, auth.PermissionViewBlocklist) {
		return nil, ErrPermissionDenied
	}
	return s.blocklist.ListAll(ctx)
}
