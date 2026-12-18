import type { ReactNode } from 'react'

// A minimal, reusable modal dialog -- Castrarium's first (see index.css's own disclosed-gap
// comment on .release-list, and MediaDetailPage's request flow, which both previously worked
// around not having one). Matches Seerr's own Modal component's shape closely enough to host a
// direct port of its usage pattern (title/subTitle/children/cancel+ok buttons), not its exact
// markup -- this app's own button/surface classes are reused instead of duplicating a second
// design system.
export function Modal({
  title,
  subtitle,
  children,
  onCancel,
  onOk,
  okText = 'OK',
  cancelText = 'Cancel',
  okDisabled = false,
  okButtonClassName = 'btn-primary',
}: {
  title: string
  subtitle?: string
  children?: ReactNode
  onCancel: () => void
  onOk?: () => void
  okText?: string
  cancelText?: string
  okDisabled?: boolean
  okButtonClassName?: 'btn-primary' | 'btn-danger'
}) {
  return (
    <div className="modal-backdrop" onClick={onCancel}>
      <div className="modal-dialog" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h2>{title}</h2>
          {subtitle && <p className="meta-text">{subtitle}</p>}
        </div>
        <div className="modal-body">{children}</div>
        <div className="modal-footer">
          <button className="btn" type="button" onClick={onCancel}>
            {cancelText}
          </button>
          {onOk && (
            <button className={`btn ${okButtonClassName}`} type="button" disabled={okDisabled} onClick={onOk}>
              {okText}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
