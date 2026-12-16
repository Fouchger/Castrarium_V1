import { useEffect, useState } from 'react'
import { apiDelete, apiPut, ApiError } from '../api/client'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import { RequestStatus, type RequestView, type UserSummary } from '../api/types'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionManageRequests } from '../auth/permissions'
import { useApiGet } from '../hooks/useApiGet'

function requestTitle(req: RequestView): string {
  return req.media.title || req.media.name || 'Untitled'
}

function requestYear(req: RequestView): string {
  const date = req.media.releaseDate || req.media.firstAirDate
  return date ? date.slice(0, 4) : ''
}

function timeAgo(iso: string): string {
  const days = Math.floor((Date.now() - new Date(iso).getTime()) / (1000 * 60 * 60 * 24))
  if (days <= 0) {
    return 'today'
  }
  return days === 1 ? '1 day ago' : `${days} days ago`
}

// The request's own approval status, not the underlying media's availability (that's #89's
// status badge on discover/search/browse cards) -- this page is about the approve/decline
// workflow itself.
function statusPill(status: RequestStatus): { label: string; className: string } {
  switch (status) {
    case RequestStatus.Approved:
      return { label: 'Approved', className: 'status-pill status-pill-partial' }
    case RequestStatus.Completed:
      return { label: 'Available', className: 'status-pill status-pill-available' }
    case RequestStatus.Declined:
      return { label: 'Declined', className: 'status-pill status-pill-declined' }
    case RequestStatus.Failed:
      return { label: 'Failed', className: 'status-pill status-pill-declined' }
    case RequestStatus.Pending:
    default:
      return { label: 'Pending', className: 'status-pill status-pill-requested' }
  }
}

/** Requests (#91): the signed-in user's own request history, or -- for an account with
 * ManageRequests -- every request in the system, with approve/decline/delete actions. Which one
 * GET /request returns is decided server-side (internal/api/request.go's List handler), not
 * here; this page just renders what it's given and shows actions only when the current user's
 * own permissions would actually be allowed to use them (the real enforcement is server-side
 * either way -- RequirePermission on the route -- this is only about not showing a button that
 * would just 403). */
export function RequestsPage() {
  const { user } = useAuth()
  const { loading, error, data } = useApiGet<RequestView[]>('/request')
  const [requests, setRequests] = useState<RequestView[]>([])
  const [actionError, setActionError] = useState<string | null>(null)
  const [pendingActionID, setPendingActionID] = useState<number | null>(null)

  useEffect(() => {
    setRequests(data ?? [])
  }, [data])

  const canManage = user !== null && hasAnyPermission(user.permissions, PermissionManageRequests)

  function selfSummary(): UserSummary {
    return { id: user?.id ?? 0, displayName: user?.username || user?.email || 'you' }
  }

  async function act(id: number, run: () => Promise<void>, apply: (req: RequestView) => RequestView | null) {
    setActionError(null)
    setPendingActionID(id)
    try {
      await run()
      setRequests((prev) => prev.map((r) => (r.id === id ? (apply(r) ?? r) : r)).filter((r): r is RequestView => r !== null))
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setPendingActionID(null)
    }
  }

  const approve = (id: number) =>
    act(
      id,
      () => apiPut(`/request/${id}/approve`),
      (r) => ({ ...r, status: RequestStatus.Approved, modifiedBy: selfSummary() }),
    )
  const decline = (id: number) =>
    act(
      id,
      () => apiPut(`/request/${id}/decline`),
      (r) => ({ ...r, status: RequestStatus.Declined, modifiedBy: selfSummary() }),
    )
  const remove = (id: number) =>
    act(
      id,
      () => apiDelete(`/request/${id}`),
      () => null,
    )

  return (
    <div>
      <h1>Requests</h1>
      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {actionError && <p className="error-text">{actionError}</p>}
      {!loading && !error && requests.length === 0 && <p className="empty-state">No requests yet.</p>}

      {!loading && !error && requests.length > 0 && (
        <div className="request-list">
          {requests.map((req) => {
            const pill = statusPill(req.status)
            const busy = pendingActionID === req.id
            return (
              <div className="request-row" key={req.id}>
                {req.media.posterPath ? (
                  <img className="request-poster" src={`${TMDB_POSTER_BASE}${req.media.posterPath}`} alt={requestTitle(req)} />
                ) : (
                  <div className="request-poster request-poster-placeholder">No poster</div>
                )}
                <div className="request-info">
                  <p className="request-title">
                    {requestYear(req) ? `${requestYear(req)} ` : ''}
                    {requestTitle(req)}
                  </p>
                  <p className="meta-text">{req.mediaType === 'movie' ? 'Movie' : 'Series'}</p>
                  <p className="meta-text">
                    Requested {timeAgo(req.createdAt)} by {req.requestedBy.displayName}
                  </p>
                  {req.modifiedBy && (
                    <p className="meta-text">
                      Modified {timeAgo(req.updatedAt)} by {req.modifiedBy.displayName}
                    </p>
                  )}
                </div>
                <span className={pill.className}>{pill.label}</span>
                {canManage && (
                  <div className="request-actions">
                    {req.status === RequestStatus.Pending && (
                      <>
                        <button className="btn btn-secondary" disabled={busy} onClick={() => approve(req.id)}>
                          Approve
                        </button>
                        <button className="btn btn-danger" disabled={busy} onClick={() => decline(req.id)}>
                          Decline
                        </button>
                      </>
                    )}
                    <button className="btn btn-danger" disabled={busy} onClick={() => remove(req.id)}>
                      Delete Request
                    </button>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
