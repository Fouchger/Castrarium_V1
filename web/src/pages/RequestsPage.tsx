import { useEffect, useState, type FormEvent } from 'react'
import { apiDelete, apiPut, ApiError } from '../api/client'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import { RequestStatus, type RequestsResult, type RequestView, type UserSummary } from '../api/types'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionManageRequests } from '../auth/permissions'
import { useApiGet } from '../hooks/useApiGet'
import { Avatar } from '../components/Avatar'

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

const STATUS_FILTERS: { value: string; label: string }[] = [
  { value: '', label: 'All Statuses' },
  { value: String(RequestStatus.Pending), label: 'Pending' },
  { value: String(RequestStatus.Approved), label: 'Approved' },
  { value: String(RequestStatus.Completed), label: 'Available' },
  { value: String(RequestStatus.Declined), label: 'Declined' },
  { value: String(RequestStatus.Failed), label: 'Failed' },
]

const PAGE_SIZE_OPTIONS = [5, 10, 25, 50, 100]

// Filter/sort/page-size choices persist across visits (#163), matching real Seerr's own
// Requests page -- a fresh value replaces whatever was there, so an old malformed value (an
// earlier shape, a hand-edited one) just falls back to the default below rather than breaking.
const STORAGE_KEY = 'castrarium.requestsPage.prefs'

interface StoredPrefs {
  mediaType: string
  status: string
  sortBy: string
  descending: boolean
  pageSize: number
}

function loadPrefs(): StoredPrefs {
  const fallback: StoredPrefs = { mediaType: '', status: '', sortBy: 'createdAt', descending: true, pageSize: 25 }
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) {
      return fallback
    }
    return { ...fallback, ...JSON.parse(raw) }
  } catch {
    return fallback
  }
}

/** Requests (#91): the signed-in user's own request history, or -- for an account with
 * ManageRequests -- every request in the system, with approve/decline/delete actions, plus
 * media-type/status filters, sort, and pagination (#161/#162/#163). Which set of requests
 * GET /request returns is decided server-side (internal/api/request.go's List handler), not
 * here; this page just renders what it's given and shows actions only when the current user's
 * own permissions would actually be allowed to use them (the real enforcement is server-side
 * either way -- RequirePermission on the route -- this is only about not showing a button that
 * would just 403). */
export function RequestsPage() {
  const { user } = useAuth()
  const [prefs, setPrefs] = useState<StoredPrefs>(loadPrefs)
  const [page, setPage] = useState(0)
  const [requests, setRequests] = useState<RequestView[]>([])
  const [actionError, setActionError] = useState<string | null>(null)
  const [pendingActionID, setPendingActionID] = useState<number | null>(null)

  useEffect(() => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs))
  }, [prefs])

  const params = new URLSearchParams({
    sortBy: prefs.sortBy,
    sortDirection: prefs.descending ? 'desc' : 'asc',
    take: String(prefs.pageSize),
    skip: String(page * prefs.pageSize),
  })
  if (prefs.mediaType) params.set('mediaType', prefs.mediaType)
  if (prefs.status) params.set('status', prefs.status)
  const { loading, error, data } = useApiGet<RequestsResult>(`/request?${params.toString()}`)

  // requests starts as a copy of the fetched data, then gets optimistically mutated locally
  // (approve/decline/etc. below) -- re-synced from render, not an effect, whenever the fetch
  // actually produces a new value.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setRequests(data?.results ?? [])
  }

  const canManage = user !== null && hasAnyPermission(user.permissions, PermissionManageRequests)
  const isFiltered = prefs.mediaType !== '' || prefs.status !== ''

  function updatePrefs(patch: Partial<StoredPrefs>) {
    setPrefs((p) => ({ ...p, ...patch }))
    setPage(0)
  }

  function resetFilters() {
    updatePrefs({ mediaType: '', status: '' })
  }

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
  const removeFromService = (id: number) =>
    act(
      id,
      () => apiDelete(`/request/${id}/service`),
      (r) => r,
    )

  function submitFilters(e: FormEvent) {
    e.preventDefault()
  }

  return (
    <div>
      <h1>Requests</h1>
      <form className="browse-header" onSubmit={submitFilters}>
        <select className="text-input" value={prefs.mediaType} onChange={(e) => updatePrefs({ mediaType: e.target.value })}>
          <option value="">All Types</option>
          <option value="movie">Movies</option>
          <option value="tv">Series</option>
        </select>
        <select className="text-input" value={prefs.status} onChange={(e) => updatePrefs({ status: e.target.value })}>
          {STATUS_FILTERS.map((s) => (
            <option key={s.value} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
        <select className="text-input" value={prefs.sortBy} onChange={(e) => updatePrefs({ sortBy: e.target.value })}>
          <option value="createdAt">Most Recent</option>
          <option value="updatedAt">Last Modified</option>
        </select>
        <button className="btn" type="button" onClick={() => updatePrefs({ descending: !prefs.descending })}>
          {prefs.descending ? '↓ Descending' : '↑ Ascending'}
        </button>
        <select className="text-input" value={prefs.pageSize} onChange={(e) => updatePrefs({ pageSize: Number(e.target.value) })}>
          {PAGE_SIZE_OPTIONS.map((size) => (
            <option key={size} value={size}>
              {size} per page
            </option>
          ))}
        </select>
      </form>

      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {actionError && <p className="error-text">{actionError}</p>}
      {!loading && !error && requests.length === 0 && (
        <p className="empty-state">
          No requests {isFiltered ? 'match these filters.' : 'yet.'}
          {isFiltered && (
            <>
              {' '}
              <button className="btn" type="button" onClick={resetFilters}>
                Show All Requests
              </button>
            </>
          )}
        </p>
      )}

      {!loading && !error && requests.length > 0 && (
        <>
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
                    {req.profileName && <p className="meta-text">Profile: {req.profileName}</p>}
                    <p className="meta-text request-attribution">
                      <Avatar name={req.requestedBy.displayName} avatarUrl={req.requestedBy.avatarUrl} size={18} />
                      Requested {timeAgo(req.createdAt)} by {req.requestedBy.displayName}
                    </p>
                    {req.modifiedBy && (
                      <p className="meta-text request-attribution">
                        <Avatar name={req.modifiedBy.displayName} avatarUrl={req.modifiedBy.avatarUrl} size={18} />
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
                      {(req.status === RequestStatus.Approved || req.status === RequestStatus.Completed) && (
                        <button className="btn" disabled={busy} onClick={() => removeFromService(req.id)}>
                          Remove from {req.mediaType === 'movie' ? 'Radarr' : 'Sonarr'}
                        </button>
                      )}
                      <button className="btn btn-danger" disabled={busy} onClick={() => remove(req.id)}>
                        Delete Request
                      </button>
                    </div>
                  )}
                  {/* #361: the requester themselves may cancel their own request while it's
                      still Pending, matching Seerr's own self-service "Cancel Request" -- a
                      separate, narrower affordance from the manager actions above, so a plain
                      user (never a manager) sees this instead, not both. */}
                  {!canManage && req.status === RequestStatus.Pending && user !== null && req.requestedBy.id === user.id && (
                    <div className="request-actions">
                      <button className="btn btn-danger" disabled={busy} onClick={() => remove(req.id)}>
                        Cancel Request
                      </button>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
          {data && (
            <div className="pagination-controls">
              <button className="btn" type="button" disabled={page === 0} onClick={() => setPage((p) => p - 1)}>
                Previous
              </button>
              <span className="meta-text">
                Page {data.pageInfo.page} of {Math.max(data.pageInfo.pages, 1)} ({data.pageInfo.results} total)
              </span>
              <button className="btn" type="button" disabled={page + 1 >= data.pageInfo.pages} onClick={() => setPage((p) => p + 1)}>
                Next
              </button>
            </div>
          )}
        </>
      )}
    </div>
  )
}
