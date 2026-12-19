import { useState } from 'react'
import ReactMarkdown from 'react-markdown'
import { apiDelete, apiPut, ApiError } from '../api/client'
import type { CommentView } from '../api/types'
import { Avatar } from './Avatar'
import { Modal } from './Modal'

// #334: restricted to a small, safe element set (matching Seerr's own allowlist) -- anything
// not listed here renders as plain text instead of its raw markup, so a comment can't inject
// arbitrary HTML/links/images.
const MARKDOWN_ALLOWED_TAGS = ['p', 'em', 'strong', 'ul', 'ol', 'li']

function shortDate(iso: string): string {
  return new Date(iso).toLocaleString()
}

/** One comment bubble (#334) -- avatar + speech-bubble shape with a pointer toward the avatar,
 * own comments right-aligned, others left-aligned, matching the general shape of Seerr's own
 * IssueComment component (src/components/IssueDetails/IssueComment/index.tsx) -- not its exact
 * markup: that uses a Headless UI dropdown menu for the edit/delete actions, which this app has
 * no equivalent dependency for, so they're shown as plain inline buttons instead (visible only
 * to whoever is allowed to use them), a disclosed simplification, not a missing feature. */
export function IssueComment({
  comment,
  isOwn,
  canManage,
  onUpdated,
  onDeleted,
}: {
  comment: CommentView
  isOwn: boolean
  canManage: boolean
  onUpdated: (updated: CommentView) => void
  onDeleted: (id: number) => void
}) {
  const [isEditing, setIsEditing] = useState(false)
  const [editDraft, setEditDraft] = useState(comment.message)
  const [showDeleteModal, setShowDeleteModal] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const canAct = isOwn || canManage
  const wasEdited = comment.updatedAt !== comment.createdAt

  async function saveEdit() {
    if (!editDraft.trim()) {
      return
    }
    setBusy(true)
    setError(null)
    try {
      const updated = await apiPut<CommentView>(`/issuecomment/${comment.id}`, { message: editDraft.trim() })
      onUpdated(updated)
      setIsEditing(false)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
    }
  }

  async function confirmDelete() {
    setBusy(true)
    setError(null)
    try {
      await apiDelete(`/issuecomment/${comment.id}`)
      onDeleted(comment.id)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
      setShowDeleteModal(false)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className={`comment-row ${isOwn ? 'comment-row-own' : ''}`}>
      <Avatar name={comment.user.displayName} avatarUrl={comment.user.avatarUrl} size={36} />
      <div className="comment-bubble-wrap">
        <div className={`comment-bubble ${isOwn ? 'comment-bubble-own' : ''}`}>
          {isEditing ? (
            <div className="comment-edit-form">
              <textarea
                className="text-input comment-edit-textarea"
                value={editDraft}
                onChange={(e) => setEditDraft(e.target.value)}
                disabled={busy}
              />
              <div className="comment-edit-actions">
                <button
                  className="btn"
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setIsEditing(false)
                    setEditDraft(comment.message)
                  }}
                >
                  Cancel
                </button>
                <button className="btn btn-primary" type="button" disabled={busy || !editDraft.trim()} onClick={saveEdit}>
                  Save
                </button>
              </div>
            </div>
          ) : (
            <div className="comment-body">
              <ReactMarkdown allowedElements={MARKDOWN_ALLOWED_TAGS} unwrapDisallowed>
                {comment.message}
              </ReactMarkdown>
            </div>
          )}
        </div>
        <div className="comment-meta">
          <span>
            Posted {shortDate(comment.createdAt)} by {comment.user.displayName}
            {wasEdited && ' (Edited)'}
          </span>
          {canAct && !isEditing && (
            <span className="comment-actions">
              {isOwn && (
                <button className="comment-action-link" type="button" onClick={() => setIsEditing(true)}>
                  Edit
                </button>
              )}
              <button className="comment-action-link" type="button" onClick={() => setShowDeleteModal(true)}>
                Delete
              </button>
            </span>
          )}
        </div>
        {error && <p className="error-text">{error}</p>}
      </div>

      {showDeleteModal && (
        <Modal
          title="Delete Comment"
          onCancel={() => setShowDeleteModal(false)}
          onOk={confirmDelete}
          okText="Delete"
          okButtonClassName="btn-danger"
          okDisabled={busy}
        >
          Are you sure you want to delete this comment?
        </Modal>
      )}
    </div>
  )
}
