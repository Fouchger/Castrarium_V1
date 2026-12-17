// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// src/components/PermissionEdit/index.tsx, commit 62f45d2b1fd4b697697d2b0af81c4d9f548fad6d.
// Originally licensed under MIT. Ported/modified on 2026-12-17.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: ported the permission tree's grouping/labels/nesting only, not the component
// itself -- React Intl message catalog and per-media-server-type dynamic label text (Plex vs.
// Jellyfin vs. Emby wording on the Watchlist entry) collapsed to one static English label each,
// since Castrarium's PermissionToggles has no i18n layer yet and no need to vary by server type
// for this label. Flag values (PermissionNode.bit) are Castrarium's own bitmask, assigned
// independently of upstream's own Permission enum values -- see internal/auth/permissions.go's
// own header for why. Limited, across two separate changes (#150, #151), to the bits
// internal/auth/permissions.go actually defines.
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

interface PermissionNode {
  bit: number
  label: string
  children?: PermissionNode[]
}

// Mirrors seerr-team/seerr's real PermissionEdit tree (grouping + labels), limited to the bits
// internal/auth/permissions.go actually defines -- #150, #151, #154.
// PermissionManageSettings has no Seerr equivalent at all -- an original Castrarium addition,
// placed alongside the other top-level admin-capability bits. PermissionManageIndexers (#181)
// is the same kind of addition, for Castrarium's own Prowlarr-equivalent domain, which Seerr has
// no concept of at all.
export const PERMISSION_TREE: PermissionNode[] = [
  { bit: PermissionAdmin, label: 'Admin' },
  { bit: PermissionManageUsers, label: 'Manage Users' },
  { bit: PermissionManageSettings, label: 'Manage Settings' },
  { bit: PermissionManageIndexers, label: 'Manage Indexers' },
  {
    bit: PermissionManageRequests,
    label: 'Manage Requests',
    children: [
      { bit: PermissionRequestAdvanced, label: 'Advanced Requests' },
      { bit: PermissionRequestView, label: 'View Requests' },
      { bit: PermissionRecentView, label: 'View Recently Added' },
      { bit: PermissionWatchlistView, label: 'View Watchlists' },
    ],
  },
  {
    bit: PermissionRequest,
    label: 'Request',
    children: [
      { bit: PermissionRequestMovie, label: 'Request Movies' },
      { bit: PermissionRequestTV, label: 'Request Series' },
    ],
  },
  {
    bit: PermissionAutoApprove,
    label: 'Auto-Approve',
    children: [
      { bit: PermissionAutoApproveMovie, label: 'Auto-Approve Movies' },
      { bit: PermissionAutoApproveTV, label: 'Auto-Approve Series' },
    ],
  },
  {
    bit: PermissionRequest4K,
    label: 'Request 4K',
    children: [
      { bit: PermissionRequest4KMovie, label: 'Request 4K Movies' },
      { bit: PermissionRequest4KTV, label: 'Request 4K Series' },
    ],
  },
  {
    bit: PermissionAutoApprove4K,
    label: 'Auto-Approve 4K',
    children: [
      { bit: PermissionAutoApprove4KMovie, label: 'Auto-Approve 4K Movies' },
      { bit: PermissionAutoApprove4KTV, label: 'Auto-Approve 4K Series' },
    ],
  },
  {
    bit: PermissionAutoRequest,
    label: 'Auto-Request',
    children: [
      { bit: PermissionAutoRequestMovie, label: 'Auto-Request Movies' },
      { bit: PermissionAutoRequestTV, label: 'Auto-Request Series' },
    ],
  },
  {
    bit: PermissionManageIssues,
    label: 'Manage Issues',
    children: [
      { bit: PermissionCreateIssues, label: 'Report Issues' },
      { bit: PermissionViewIssues, label: 'View Issues' },
    ],
  },
  {
    bit: PermissionManageBlocklist,
    label: 'Manage Blocklist',
    children: [{ bit: PermissionViewBlocklist, label: 'View Blocklisted Media' }],
  },
]

function Row({ node, depth, value, onChange }: { node: PermissionNode; depth: number; value: number; onChange: (bit: number) => void }) {
  return (
    <>
      <label className="permission-toggle" style={{ paddingLeft: `${depth * 1.25}rem` }}>
        <input type="checkbox" checked={(value & node.bit) !== 0} onChange={() => onChange(node.bit)} />
        {node.label}
      </label>
      {node.children?.map((child) => (
        <Row key={child.bit} node={child} depth={depth + 1} value={value} onChange={onChange} />
      ))}
    </>
  )
}

/** Every permission bit internal/auth/permissions.go actually defines, as a flat list of
 * checkboxes grouped and indented to match seerr-team/seerr's own hierarchy (#150) -- shared
 * between the Users settings tab's default-permissions form and the per-user edit form, since
 * both were previously hand-rolling their own narrow 5-6-bit subset independently. */
export function PermissionToggles({ value, onChange }: { value: number; onChange: (bit: number) => void }) {
  return (
    <div className="permission-toggles permission-tree">
      {PERMISSION_TREE.map((node) => (
        <Row key={node.bit} node={node} depth={0} value={value} onChange={onChange} />
      ))}
    </div>
  )
}
