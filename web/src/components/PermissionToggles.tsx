import { PERMISSION_TREE, type PermissionNode } from './permissionTree'

function Row({ node, depth, value, onChange }: { node: PermissionNode; depth: number; value: number; onChange: (bit: number) => void }) {
  return (
    <>
      <div className="permission-toggle-row" style={{ paddingLeft: `${depth * 1.25}rem` }}>
        <label className="permission-toggle">
          <input type="checkbox" checked={(value & node.bit) !== 0} onChange={() => onChange(node.bit)} />
          {node.label}
        </label>
        <p className="meta-text permission-toggle-description">{node.description}</p>
      </div>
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
