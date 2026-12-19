// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/subscriber/MediaRequestSubscriber.ts (its sanitizeDisplayName helper and the
// resolve-or-create-tag logic inside sendToRadarr/sendToSonarr), commit
// 66153957142510de2e3a79012322ae67f95c824a. Originally licensed under MIT.
// Ported/modified on 2026-12-19. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: split into one generic-over-nothing pair of helpers (resolveOrCreateRadarrTag/
// resolveOrCreateSonarrTag) called from movie.go/tv.go, instead of inlined into one giant
// subscriber method -- Castrarium's sendMovieToRadarr/sendSeriesToSonarr are already their own
// functions, unlike upstream's single sendToRadarr/sendToSonarr. Logging uses log/slog instead
// of upstream's own logger.
package requests

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"

	"golang.org/x/text/unicode/norm"
)

var (
	whitespaceRun  = regexp.MustCompile(`\s+`)
	nonAlnumHyphen = regexp.MustCompile(`[^a-zA-Z0-9-]`)
	hyphenRun      = regexp.MustCompile(`-+`)
)

// sanitizeDisplayName turns a requester's display name into the tag-label-safe suffix of their
// per-requester Radarr/Sonarr tag: Unicode-normalize to NFD and drop combining marks (so e.g.
// "José" -> "Jose"), collapse whitespace to a single hyphen, strip anything left that isn't
// alphanumeric or a hyphen, collapse repeated hyphens, and trim leading/trailing hyphens --
// exactly upstream's own normalize/replace chain, just as Go.
func sanitizeDisplayName(displayName string) string {
	var stripped strings.Builder
	for _, r := range norm.NFD.String(displayName) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		stripped.WriteRune(r)
	}
	s := whitespaceRun.ReplaceAllString(stripped.String(), "-")
	s = nonAlnumHyphen.ReplaceAllString(s, "")
	s = hyphenRun.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// requesterTagLabel is the tag label a requester's tag is created with -- "<userId>-<sanitized
// display name>". Matching it back on a later grab checks both this hyphen form and the older
// "<userId> - <name>" (spaced) form upstream once used, for back-compat with tags a pre-this-fix
// Castrarium (or an imported Seerr instance) may already have created.
func requesterTagLabel(userID int64, displayName string) string {
	return fmt.Sprintf("%d-%s", userID, sanitizeDisplayName(displayName))
}

func findRequesterTagID(userID int64, label string) bool {
	oldPrefix := fmt.Sprintf("%d - ", userID)
	newPrefix := fmt.Sprintf("%d-", userID)
	return strings.HasPrefix(label, oldPrefix) || strings.HasPrefix(label, newPrefix)
}

// requesterDisplayName mirrors the frontend's own user.username ?? user.email convention
// (web/src/components/Layout.tsx's UserMenu) -- one display name regardless of login method.
func requesterDisplayName(u *db.User) string {
	if u.Username != nil && *u.Username != "" {
		return *u.Username
	}
	return u.Email
}

// resolveOrCreateRadarrTag finds the requester's existing tag on server (by userID prefix) or
// creates one, returning its id. A failure here is never fatal to the grab itself -- callers log
// and proceed without the tag, matching upstream's own "Requester has no tag and failed to add
// one" warn-and-continue.
func resolveOrCreateRadarrTag(ctx context.Context, client *mediaservers.RadarrClient, userID int64, displayName string) (int64, error) {
	tags, err := client.GetTags(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing radarr tags: %w", err)
	}
	for _, t := range tags {
		if findRequesterTagID(userID, t.Label) {
			return t.ID, nil
		}
	}
	created, err := client.CreateTag(ctx, requesterTagLabel(userID, displayName))
	if err != nil {
		return 0, fmt.Errorf("creating radarr tag: %w", err)
	}
	return created.ID, nil
}

// resolveOrCreateSonarrTag is resolveOrCreateRadarrTag's Sonarr twin.
func resolveOrCreateSonarrTag(ctx context.Context, client *mediaservers.SonarrClient, userID int64, displayName string) (int64, error) {
	tags, err := client.GetTags(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing sonarr tags: %w", err)
	}
	for _, t := range tags {
		if findRequesterTagID(userID, t.Label) {
			return t.ID, nil
		}
	}
	created, err := client.CreateTag(ctx, requesterTagLabel(userID, displayName))
	if err != nil {
		return 0, fmt.Errorf("creating sonarr tag: %w", err)
	}
	return created.ID, nil
}

// withRequesterTag returns tags plus the requester's resolved-or-created tag id appended, if
// tagRequests is on and resolution succeeds -- otherwise tags unchanged. Never returns an error:
// a lookup/creation failure is logged and treated as "no tag to add", not a failed grab.
func (s *Service) withRequesterTag(
	ctx context.Context, tagRequests bool, requestedByID int64, requestID int64, tags []int64,
	resolve func(ctx context.Context, userID int64, displayName string) (int64, error),
) []int64 {
	if !tagRequests {
		return tags
	}
	requester, err := s.users.GetByID(ctx, requestedByID)
	if err != nil {
		slog.Default().Warn("tag requests: could not load requester", "error", err, "requestId", requestID)
		return tags
	}
	tagID, err := resolve(ctx, requester.ID, requesterDisplayName(requester))
	if err != nil {
		slog.Default().Warn("tag requests: could not resolve/create requester tag", "error", err, "requestId", requestID, "userId", requester.ID)
		return tags
	}
	if slices.Contains(tags, tagID) {
		return tags
	}
	return append(slices.Clone(tags), tagID)
}
