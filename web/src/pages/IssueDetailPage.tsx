import { useEffect, useState, type FormEvent } from 'react'
import { useParams } from 'react-router-dom'
import ReactMarkdown from 'react-markdown'
import { apiGet, apiPost, apiPut, ApiError } from '../api/client'
import { TMDB_BACKDROP_BASE, TMDB_POSTER_BASE } from '../api/tmdb'
import {
  IssueStatus,
  IssueType,
  type CommentView,
  type IssueView,
  type MovieDetail,
  type TVShowDetail,
  type UserSummary,
} from '../api/types'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionManageIssues } from '../auth/permissions'
import { useApiGet } from '../hooks/useApiGet'
import { Avatar } from '../components/Avatar'

// #334: restricted to a small, safe element set (matching Seerr's own allowlist) -- anything
// not listed here renders as plain text instead of its raw markup, so a comment can't inject
// arbitrary HTML/links/images.
const MARKDOWN_ALLOWED_TAGS = ['p', 'em', 'strong', 'ul', 'ol', 'li']

function issueTitle(issue: IssueView): string {
  return issue.media.title || issue.media.name || 'Untitled'
}

function issueTypeLabel(t: IssueType): string {
  switch (t) {
    case IssueType.Video:
      return 'Video'
    case IssueType.Audio:
      return 'Audio'
    case IssueType.Subtitles:
      return 'Subtitles'
    default:
      return 'Other'
  }
}

/** One issue's detail/comment thread (#93): title/poster, status, the reporter/resolver, the
 * full comment thread, a form to add a comment (anyone who can view the issue -- the server
 * re-checks this, see internal/issues.Service.AddComment), and Resolve/Reopen (ManageIssues
 * only, same UI-gating-is-not-enforcement posture as #91's approve/decline buttons). */
export function IssueDetailPage() {
  const { id } = useParams<{ id: string }>()
  const { user } = useAuth()
  const { loading, error, data } = useApiGet<IssueView>(id ? `/issue/${id}` : null)
  const commentsState = useApiGet<CommentView[]>(id ? `/issue/${id}/comment` : null)

  const [issue, setIssue] = useState<IssueView | null>(null)
  const [comments, setComments] = useState<CommentView[]>([])
  const [draft, setDraft] = useState('')
  const [actionError, setActionError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  // IssueView.media is a plain SearchResult -- no backdropPath or plexUrl -- so both are
  // backfilled from the same per-item TMDB detail fetch #171 (Watchlist posters) and #124
  // (Play on Plex) already established, in one combined request rather than two.
  const [backdropPath, setBackdropPath] = useState<string | undefined>(undefined)
  const [plexUrl, setPlexUrl] = useState<string | undefined>(undefined)

  // issue/comments start as a copy of the fetched data, then get optimistically mutated locally
  // (setStatus/submitComment below) -- re-synced from render, not an effect, whenever the fetch
  // actually produces a new value (e.g. the fetch resolves, or the user navigates to a different
  // issue's id), discarding any earlier optimistic edits; see react.dev's own "adjusting state
  // when a prop changes" pattern.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setIssue(data)
  }
  const [trackedComments, setTrackedComments] = useState(commentsState.data)
  if (commentsState.data !== trackedComments) {
    setTrackedComments(commentsState.data)
    setComments(commentsState.data ?? [])
  }

  useEffect(() => {
    if (!data) {
      return
    }
    let cancelled = false
    apiGet<MovieDetail | TVShowDetail>(`/${data.media.mediaType}/${data.media.id}`)
      .then((detail) => {
        if (!cancelled) {
          setBackdropPath(detail.backdropPath)
          setPlexUrl(detail.plexUrl)
        }
      })
      .catch(() => {
        /* no hero image or deep link if the lookup fails -- not worth surfacing as a
           page-level error */
      })
    return () => {
      cancelled = true
    }
  }, [data])

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !issue) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  const canManage = user !== null && hasAnyPermission(user.permissions, PermissionManageIssues)

  function selfSummary(): UserSummary {
    return { id: user?.id ?? 0, displayName: user?.username || user?.email || 'you' }
  }

  async function setStatus(action: 'resolve' | 'reopen') {
    setBusy(true)
    setActionError(null)
    try {
      await apiPut(`/issue/${id}/${action}`)
      setIssue((prev) =>
        prev && { ...prev, status: action === 'resolve' ? IssueStatus.Resolved : IssueStatus.Open, modifiedBy: selfSummary() },
      )
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
    }
  }

  async function submitComment(e: FormEvent) {
    e.preventDefault()
    if (!draft.trim()) {
      return
    }
    setBusy(true)
    setActionError(null)
    try {
      const comment = await apiPost<CommentView>(`/issue/${id}/comment`, { message: draft.trim() })
      setComments((prev) => [...prev, comment])
      setDraft('')
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      {backdropPath && <div className="detail-backdrop" style={{ backgroundImage: `url(${TMDB_BACKDROP_BASE}${backdropPath})` }} />}
      <h1>{issueTitle(issue)}</h1>
      <div className="request-row">
        {issue.media.posterPath ? (
          <img className="request-poster" src={`${TMDB_POSTER_BASE}${issue.media.posterPath}`} alt={issueTitle(issue)} />
        ) : (
          <div className="request-poster request-poster-placeholder">No poster</div>
        )}
        <div className="request-info">
          <p className="meta-text">{issueTypeLabel(issue.issueType)} issue</p>
          <p className="meta-text request-attribution">
            <Avatar name={issue.reportedBy.displayName} avatarUrl={issue.reportedBy.avatarUrl} size={18} />
            Reported by {issue.reportedBy.displayName}
          </p>
          {issue.modifiedBy && (
            <p className="meta-text request-attribution">
              <Avatar name={issue.modifiedBy.displayName} avatarUrl={issue.modifiedBy.avatarUrl} size={18} />
              Last updated by {issue.modifiedBy.displayName}
            </p>
          )}
          <p className="meta-text">Last updated {new Date(issue.updatedAt).toLocaleString()}</p>
        </div>
        <span className={issue.status === IssueStatus.Resolved ? 'status-pill status-pill-available' : 'status-pill status-pill-requested'}>
          {issue.status === IssueStatus.Resolved ? 'Resolved' : 'Open'}
        </span>
        <div className="request-actions">
          {plexUrl && (
            <a className="btn plex-play-button" href={plexUrl} target="_blank" rel="noreferrer">
              ▶ Play on Plex
            </a>
          )}
          {canManage &&
            (issue.status === IssueStatus.Open ? (
              <button className="btn btn-secondary" disabled={busy} onClick={() => setStatus('resolve')}>
                Resolve
              </button>
            ) : (
              <button className="btn" disabled={busy} onClick={() => setStatus('reopen')}>
                Reopen
              </button>
            ))}
        </div>
      </div>
      {actionError && <p className="error-text">{actionError}</p>}

      <section className="discover-row">
        <h2>Comments</h2>
        {commentsState.loading && <p className="empty-state">Loading…</p>}
        {commentsState.error && <p className="error-text">{commentsState.error}</p>}
        {!commentsState.loading && !commentsState.error && comments.length === 0 && (
          <p className="empty-state">No comments yet.</p>
        )}
        {!commentsState.loading && comments.length > 0 && (
          <div className="request-list">
            {comments.map((c) => (
              <div className="request-row" key={c.id}>
                <Avatar name={c.user.displayName} avatarUrl={c.user.avatarUrl} size={28} />
                <div className="request-info">
                  <p className="request-title">{c.user.displayName}</p>
                  <div className="comment-body">
                    <ReactMarkdown allowedElements={MARKDOWN_ALLOWED_TAGS} unwrapDisallowed>
                      {c.message}
                    </ReactMarkdown>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
        <form className="comment-form" onSubmit={submitComment}>
          <input
            className="text-input"
            placeholder="Add a comment"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            disabled={busy}
          />
          <button className="btn btn-primary" type="submit" disabled={busy || !draft.trim()}>
            Comment
          </button>
        </form>
      </section>
    </div>
  )
}
