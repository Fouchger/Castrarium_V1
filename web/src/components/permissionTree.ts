// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// src/components/PermissionEdit/index.tsx, commit 62f45d2b1fd4b697697d2b0af81c4d9f548fad6d
// (grouping/labels/nesting), re-read in full at commit 66153957142510de2e3a79012322ae67f95c824a
// (#264, confirming the same labels and adding each node's real description text, from that same
// file's own `messages` object). Originally licensed under MIT. Ported/modified on 2026-12-17,
// descriptions added 2026-12-18. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: ported the permission tree's grouping/labels/descriptions only, not the
// component itself -- React Intl message catalog and per-media-server-type dynamic label text
// (Plex vs. Jellyfin vs. Emby wording on the Watchlist entry) collapsed to one static English
// label/description each, since Castrarium's PermissionToggles has no i18n layer yet and no need
// to vary by server type for this one label. Flag values (PermissionNode.bit) are Castrarium's
// own bitmask, assigned independently of upstream's own Permission enum values -- see
// internal/auth/permissions.go's own header for why. Limited, across three separate changes
// (#150, #151, #154), to the bits internal/auth/permissions.go actually defines.
// PermissionManageSettings/PermissionManageIndexers have no Seerr equivalent at all -- their
// descriptions are original Castrarium text, not ported, written in the same style.
//
// Kept in its own file, not PermissionToggles.tsx, so that file exports only the component --
// sharing a plain constant from a component file breaks Fast Refresh for it.
import {
  PermissionAdmin,
  PermissionAutoApprove,
  PermissionAutoApprove4K,
  PermissionAutoApprove4KMovie,
  PermissionAutoApprove4KTV,
  PermissionAutoApproveMovie,
  PermissionAutoApproveTV,
  PermissionAutoRequest,
  PermissionAutoRequestMovie,
  PermissionAutoRequestTV,
  PermissionCreateIssues,
  PermissionManageBlocklist,
  PermissionManageIndexers,
  PermissionManageIssues,
  PermissionManageRequests,
  PermissionManageSettings,
  PermissionManageUsers,
  PermissionRecentView,
  PermissionRequest,
  PermissionRequest4K,
  PermissionRequest4KMovie,
  PermissionRequest4KTV,
  PermissionRequestAdvanced,
  PermissionRequestMovie,
  PermissionRequestTV,
  PermissionRequestView,
  PermissionViewBlocklist,
  PermissionViewIssues,
  PermissionWatchlistView,
} from '../auth/permissions'

export interface PermissionNode {
  bit: number
  label: string
  description: string
  children?: PermissionNode[]
}

// Mirrors seerr-team/seerr's real PermissionEdit tree (grouping + labels), limited to the bits
// internal/auth/permissions.go actually defines -- #150, #151, #154.
// PermissionManageSettings has no Seerr equivalent at all -- an original Castrarium addition,
// placed alongside the other top-level admin-capability bits. PermissionManageIndexers (#181)
// is the same kind of addition, for Castrarium's own Prowlarr-equivalent domain, which Seerr has
// no concept of at all.
export const PERMISSION_TREE: PermissionNode[] = [
  { bit: PermissionAdmin, label: 'Admin', description: 'Full administrator access. Bypasses all other permission checks.' },
  {
    bit: PermissionManageUsers,
    label: 'Manage Users',
    description: 'Grant permission to manage users. Users with this permission cannot modify users with or grant the Admin privilege.',
  },
  // PermissionManageSettings/PermissionManageIndexers have no Seerr equivalent at all --
  // original Castrarium descriptions, same style as the ported ones.
  { bit: PermissionManageSettings, label: 'Manage Settings', description: 'Grant permission to view and change instance-wide settings.' },
  {
    bit: PermissionManageIndexers,
    label: 'Manage Indexers',
    description: 'Grant permission to add, edit, and remove indexers and their connected apps/proxies.',
  },
  {
    bit: PermissionManageRequests,
    label: 'Manage Requests',
    description:
      'Grant permission to manage media requests. All requests made by a user with this permission will be automatically approved.',
    children: [
      { bit: PermissionRequestAdvanced, label: 'Advanced Requests', description: 'Grant permission to modify advanced media request options.' },
      { bit: PermissionRequestView, label: 'View Requests', description: 'Grant permission to view media requests submitted by other users.' },
      { bit: PermissionRecentView, label: 'View Recently Added', description: 'Grant permission to view the list of recently added media.' },
      {
        bit: PermissionWatchlistView,
        label: 'View Watchlists',
        description: "Grant permission to view other users' Plex/Jellyfin Watchlists.",
      },
    ],
  },
  {
    bit: PermissionRequest,
    label: 'Request',
    description: 'Grant permission to submit requests for non-4K media.',
    children: [
      { bit: PermissionRequestMovie, label: 'Request Movies', description: 'Grant permission to submit requests for non-4K movies.' },
      { bit: PermissionRequestTV, label: 'Request Series', description: 'Grant permission to submit requests for non-4K series.' },
    ],
  },
  {
    bit: PermissionAutoApprove,
    label: 'Auto-Approve',
    description: 'Grant automatic approval for all non-4K media requests.',
    children: [
      { bit: PermissionAutoApproveMovie, label: 'Auto-Approve Movies', description: 'Grant automatic approval for non-4K movie requests.' },
      { bit: PermissionAutoApproveTV, label: 'Auto-Approve Series', description: 'Grant automatic approval for non-4K series requests.' },
    ],
  },
  {
    bit: PermissionRequest4K,
    label: 'Request 4K',
    description: 'Grant permission to submit requests for 4K media.',
    children: [
      { bit: PermissionRequest4KMovie, label: 'Request 4K Movies', description: 'Grant permission to submit requests for 4K movies.' },
      { bit: PermissionRequest4KTV, label: 'Request 4K Series', description: 'Grant permission to submit requests for 4K series.' },
    ],
  },
  {
    bit: PermissionAutoApprove4K,
    label: 'Auto-Approve 4K',
    description: 'Grant automatic approval for all 4K media requests.',
    children: [
      { bit: PermissionAutoApprove4KMovie, label: 'Auto-Approve 4K Movies', description: 'Grant automatic approval for 4K movie requests.' },
      { bit: PermissionAutoApprove4KTV, label: 'Auto-Approve 4K Series', description: 'Grant automatic approval for 4K series requests.' },
    ],
  },
  {
    bit: PermissionAutoRequest,
    label: 'Auto-Request',
    description: 'Grant permission to automatically submit requests for non-4K media via Plex Watchlist.',
    children: [
      {
        bit: PermissionAutoRequestMovie,
        label: 'Auto-Request Movies',
        description: 'Grant permission to automatically submit requests for non-4K movies via Plex Watchlist.',
      },
      {
        bit: PermissionAutoRequestTV,
        label: 'Auto-Request Series',
        description: 'Grant permission to automatically submit requests for non-4K series via Plex Watchlist.',
      },
    ],
  },
  {
    bit: PermissionManageIssues,
    label: 'Manage Issues',
    description: 'Grant permission to manage media issues.',
    children: [
      { bit: PermissionCreateIssues, label: 'Report Issues', description: 'Grant permission to report media issues.' },
      { bit: PermissionViewIssues, label: 'View Issues', description: 'Grant permission to view media issues reported by other users.' },
    ],
  },
  {
    bit: PermissionManageBlocklist,
    label: 'Manage Blocklist',
    description: 'Grant permission to manage blocklisted media.',
    children: [{ bit: PermissionViewBlocklist, label: 'View Blocklisted Media', description: 'Grant permission to view blocklisted media.' }],
  },
]
