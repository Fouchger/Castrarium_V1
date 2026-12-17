import {
  PermissionAdmin,
  PermissionAutoApprove,
  PermissionAutoApprove4K,
  PermissionAutoApprove4KMovie,
  PermissionAutoApprove4KTV,
  PermissionAutoApproveMovie,
  PermissionAutoApproveTV,
  PermissionCreateIssues,
  PermissionManageBlocklist,
  PermissionManageIssues,
  PermissionManageRequests,
  PermissionManageSettings,
  PermissionManageUsers,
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
} from '../auth/permissions'

interface PermissionNode {
  bit: number
  label: string
  children?: PermissionNode[]
}

// Mirrors seerr-team/seerr's real PermissionEdit tree (grouping + labels), limited to the bits
// internal/auth/permissions.go actually defines -- #150. Three groups Seerr has are left out
// because the underlying bits don't exist in Go yet, each tracked as its own issue rather than
// faked here: View Recently Added / View Watchlists (#151), the whole Auto-Request group (#154).
// PermissionManageSettings has no Seerr equivalent at all -- an original Castrarium addition,
// placed alongside the other top-level admin-capability bits.
export const PERMISSION_TREE: PermissionNode[] = [
  { bit: PermissionAdmin, label: 'Admin' },
  { bit: PermissionManageUsers, label: 'Manage Users' },
  { bit: PermissionManageSettings, label: 'Manage Settings' },
  {
    bit: PermissionManageRequests,
    label: 'Manage Requests',
    children: [
      { bit: PermissionRequestAdvanced, label: 'Advanced Requests' },
      { bit: PermissionRequestView, label: 'View Requests' },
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
