// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/lib/permissions.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: reimplemented idiomatically in Go rather than transliterated line-by-line --
// the underlying design (a bitmask int, an ADMIN flag that short-circuits every check, and
// and/or combination semantics) is small enough that a direct port would read worse than a
// native version. Flag values are assigned here, independently of upstream's own bit ordering,
// since nothing depends on matching upstream's specific bit positions.
package auth

// Permission is one bit in a User's permissions bitmask (db.User.Permissions).
type Permission int64

const (
	// PermissionAdmin short-circuits every other permission check to true -- see HasAny/HasAll.
	PermissionAdmin Permission = 1 << iota
	PermissionManageSettings
	PermissionManageUsers
	PermissionRequest
	// The following were added for #44 (Request workflow) -- same independent-bit-assignment
	// posture as the doc comment above already states, continuing the sequence.
	PermissionManageRequests
	PermissionRequestMovie
	PermissionRequestTV
	PermissionRequest4K
	PermissionRequest4KMovie
	PermissionRequest4KTV
	PermissionRequestAdvanced
	PermissionRequestView
	PermissionAutoApprove
	PermissionAutoApproveMovie
	PermissionAutoApproveTV
	PermissionAutoApprove4K
	PermissionAutoApprove4KMovie
	PermissionAutoApprove4KTV
	// The following were added for #47 (Issue tracking).
	PermissionManageIssues
	PermissionViewIssues
	PermissionCreateIssues
	// The following were added for #51 (Blocklist).
	PermissionManageBlocklist
	PermissionViewBlocklist
	// The following were added for #151, gating two existing Castrarium features (Discover's
	// Recently Added row, and seeing another user's Plex watchlist) that previously had no
	// permission check at all -- any signed-in user could see them.
	PermissionRecentView
	PermissionWatchlistView
	// PermissionManageIndexers (#181) gates the whole Indexers section (Castrarium's
	// Prowlarr-equivalent domain) -- one bit, not split into manage/view like Blocklist or
	// Issues, since indexer configuration (API keys, capabilities) has no ordinary-user-facing
	// read-only use case the way blocklist entries do.
	PermissionManageIndexers
	// The following were added for #154 (Auto-Request via Plex Watchlist), matching upstream's
	// own Permission.AUTOREQUEST/AUTOREQUEST_MOVIE/AUTOREQUEST_TV split -- a user also needs the
	// matching base Request/RequestMovie/RequestTV permission for the watchlist-sync job to
	// actually place a request on their behalf; these only gate opting into the sync itself.
	PermissionAutoRequest
	PermissionAutoRequestMovie
	PermissionAutoRequestTV
)

// HasAny reports whether granted includes PermissionAdmin, or at least one of required.
// Calling it with no required permissions reports whether granted is an admin.
func HasAny(granted int64, required ...Permission) bool {
	g := Permission(granted)
	if g&PermissionAdmin != 0 {
		return true
	}
	for _, p := range required {
		if g&p != 0 {
			return true
		}
	}
	return false
}

// HasAll reports whether granted includes PermissionAdmin, or every one of required.
// Calling it with no required permissions reports whether granted is an admin.
func HasAll(granted int64, required ...Permission) bool {
	g := Permission(granted)
	if g&PermissionAdmin != 0 {
		return true
	}
	for _, p := range required {
		if g&p == 0 {
			return false
		}
	}
	return true
}
