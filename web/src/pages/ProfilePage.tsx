import { useState, type FormEvent, type ReactNode } from 'react'
import { apiPut, ApiError } from '../api/client'
import type { QuotaStatus, RequestsResult, RequestView, SearchResult, User, UserQuota, WatchHistoryItem, WatchHistoryResponse, WatchlistItem, WatchlistPage } from '../api/types'
import { useAuth } from '../auth/authCtx'
import { Avatar } from '../components/Avatar'
import { ProgressCircle } from '../components/ProgressCircle'
import { ResultsGrid } from '../components/ResultsGrid'
import { useApiGet } from '../hooks/useApiGet'

function requestToSearchResult(req: RequestView): SearchResult {
  return req.media
}

// Same small mapping WatchlistPage (#92) uses -- internal/watchlist.Item carries no poster/
// overview, just tmdbId/mediaType/title+status; duplicated here rather than shared, since it's a
// few lines and the two pages have no other reason to depend on each other.
function watchlistToSearchResult(item: WatchlistItem): SearchResult {
  return {
    id: item.tmdbId,
    mediaType: item.mediaType,
    title: item.mediaType === 'movie' ? item.title : undefined,
    name: item.mediaType === 'tv' ? item.title : undefined,
  }
}

// Same small mapping as watchlistToSearchResult -- internal/watchhistory.Item carries the same
// no-poster/overview shape as internal/watchlist.Item.
function watchHistoryToSearchResult(item: WatchHistoryItem): SearchResult {
  return {
    id: item.tmdbId,
    mediaType: item.mediaType,
    title: item.mediaType === 'movie' ? item.title : undefined,
    name: item.mediaType === 'tv' ? item.title : undefined,
  }
}

// QuotaCard (#169): the remaining/limit + progress-ring version of a Movie/Series stat card,
// verified against seerr-team/seerr's own UserProfile component -- the ring's progress is
// remaining/limit (a full ring means plenty left, an empty one means exhausted), not used/limit.
function QuotaCard({ label, status }: { label: string; status: QuotaStatus }) {
  if (status.limit <= 0) {
    return (
      <div className="profile-stat-card quota-stat-card">
        <span className="meta-text">{label}</span>
        <span className="quota-stat-value">Unlimited</span>
      </div>
    )
  }
  return (
    <div className={`profile-stat-card quota-stat-card${status.restricted ? ' quota-stat-card-restricted' : ''}`}>
      <span className="meta-text">
        {label} (past {status.days} days)
      </span>
      <span className="quota-stat-value">
        <ProgressCircle progress={Math.round((status.remaining / status.limit) * 100)} useHeatLevel className="quota-ring" />
        {status.remaining} of {status.limit} remaining
      </span>
    </div>
  )
}

function EditProfileForm({ user, onSaved, onCancel }: { user: User; onSaved: (u: User) => void; onCancel: () => void }) {
  const [username, setUsername] = useState(user.username ?? '')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function save(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError(null)
    try {
      onSaved(await apiPut<User>(`/user/${user.id}`, { username: username || null }))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <form className="issue-report-form" onSubmit={save}>
      <input className="text-input" value={username} onChange={(e) => setUsername(e.target.value)} placeholder="Display name" />
      <div className="issue-report-form-actions">
        <button className="btn btn-primary" type="submit" disabled={saving}>
          Save
        </button>
        <button className="btn" type="button" onClick={onCancel} disabled={saving}>
          Cancel
        </button>
      </div>
      {error && <p className="error-text">{error}</p>}
    </form>
  )
}

/** The account-view body shared by "My Profile" (#96, the signed-in user's own account) and the
 * admin-only per-user detail page (#122, `/admin/users/:id`) -- display name/email, join date,
 * request stats, recent requests, and (for a Plex-linked account) their watchlist, reusing #89's
 * ResultsGrid carousel for both rather than building new card markup. `requestsPath`/
 * `watchlistPath` differ between the two callers (self uses `/request` + `/watchlist`; the admin
 * view uses the same `/request` -- it already returns every request to an admin, filtered here by
 * `user.id` -- plus `/user/{id}/watchlist`, #122's new admin-only route, since `/watchlist` only
 * ever returns the caller's own). `headerActions` is each caller's own edit/delete affordances,
 * which differ (self: an inline display-name field; admin: username + permissions, reusing
 * UsersPage's own EditUserRow).
 *
 * Deliberately simplified from the issue's own "Real UI reference": no blurred-backdrop hero
 * (nothing in this app currently tracks a "recent activity" image to source one from -- purely
 * decorative, not a missing feature); the quota ring/"Unlimited" display landed later, in #169's
 * own `QuotaCard` below. #359 added the header avatar (via the shared `Avatar` component, #336),
 * matching Seerr's own `ProfileHeader` -- this page had none at all before. */
export function UserProfileView({
  user,
  requestsPath,
  watchlistPath,
  quotaPath,
  watchHistoryPath,
  headerActions,
}: {
  user: User
  requestsPath: string
  // null (#151): the viewer lacks PermissionWatchlistView/PermissionManageUsers for someone
  // else's watchlist -- skip the fetch and hide the section entirely, rather than firing a
  // request that would just come back 403.
  watchlistPath: string | null
  // null (#169): the viewer lacks ManageUsers+ManageRequests (both, an "and") for someone else's
  // quota -- skip the fetch and fall back to the plain lifetime-count cards below, rather than
  // firing a request that would just come back 403.
  quotaPath: string | null
  // null (#170): the viewer lacks ManageUsers for someone else's watch history -- skip the fetch
  // and hide the section entirely, rather than firing a request that would just come back 403.
  watchHistoryPath: string | null
  headerActions?: ReactNode
}) {
  // #161/#162/#163 changed GET /request's response to the paginated {pageInfo, results} shape;
  // no `take` param here, so the backend still returns every matching row unbounded (take=0 means
  // no limit) -- this view needs the full set to compute accurate movie/tv totals, not just the
  // most recent few.
  const requests = useApiGet<RequestsResult>(requestsPath)
  const watchlist = useApiGet<WatchlistPage>(watchlistPath)
  const quota = useApiGet<UserQuota>(quotaPath)
  const watchHistory = useApiGet<WatchHistoryResponse>(watchHistoryPath)

  // GET /request returns every request in the system for an admin (ManageRequests/RequestView),
  // not just the caller's own -- filter to the user this view is actually showing, whether
  // that's "self" or another account on the admin detail page.
  const ownRequests = (requests.data?.results ?? []).filter((r) => r.requestedBy.id === user.id)
  const movieRequests = ownRequests.filter((r) => r.mediaType === 'movie').length
  const tvRequests = ownRequests.filter((r) => r.mediaType === 'tv').length
  const recentResults = ownRequests.slice(0, 10).map(requestToSearchResult)
  const watchlistResults = (watchlist.data?.results ?? []).map(watchlistToSearchResult)
  const watchHistoryResults = (watchHistory.data?.recentlyWatched ?? []).map(watchHistoryToSearchResult)

  return (
    <div>
      <div className="browse-header">
        <div className="profile-header-identity">
          <Avatar name={user.username || user.email} avatarUrl={user.avatarUrl} size={80} />
          <div>
            <h1>
              {user.username || user.email}
              {user.username && <span className="profile-header-email">({user.email})</span>}
            </h1>
            <p className="meta-text">
              Joined {new Date(user.createdAt).toLocaleDateString()} · User ID: {user.id}
            </p>
          </div>
        </div>
        {headerActions}
      </div>

      <div className="profile-stats">
        <div className="profile-stat-card">
          <span className="profile-stat-value">{ownRequests.length}</span>
          <span className="meta-text">Total Requests</span>
        </div>
        {quota.data ? (
          <QuotaCard label="Movie Requests" status={quota.data.movie} />
        ) : (
          <div className="profile-stat-card">
            <span className="profile-stat-value">{movieRequests}</span>
            <span className="meta-text">Movie Requests</span>
          </div>
        )}
        {quota.data ? (
          <QuotaCard label="Series Requests" status={quota.data.tv} />
        ) : (
          <div className="profile-stat-card">
            <span className="profile-stat-value">{tvRequests}</span>
            <span className="meta-text">Series Requests</span>
          </div>
        )}
      </div>

      <section className="discover-row">
        <h2>Recent Requests</h2>
        {requests.loading && <p className="empty-state">Loading…</p>}
        {requests.error && <p className="error-text">{requests.error}</p>}
        {!requests.loading && !requests.error && recentResults.length === 0 && (
          <p className="empty-state">No requests yet.</p>
        )}
        {recentResults.length > 0 && <ResultsGrid results={recentResults} variant="carousel" />}
      </section>

      {watchlistPath !== null && (
        <section className="discover-row">
          <h2>Plex Watchlist</h2>
          {watchlist.loading && <p className="empty-state">Loading…</p>}
          {watchlist.error && <p className="error-text">{watchlist.error}</p>}
          {!watchlist.loading && !watchlist.error && watchlistResults.length === 0 && (
            <p className="empty-state">Nothing on their watchlist, or this account has no linked Plex watchlist.</p>
          )}
          {watchlistResults.length > 0 && <ResultsGrid results={watchlistResults} variant="carousel" />}
        </section>
      )}

      {watchHistoryPath !== null && (watchHistory.loading || watchHistoryResults.length > 0) && !watchHistory.error && (
        <section className="discover-row">
          <div className="discover-row-header">
            <h2>Recently Watched</h2>
            {watchHistory.data?.tautulliExternalUrl && (
              <a href={watchHistory.data.tautulliExternalUrl} target="_blank" rel="noreferrer" className="meta-text">
                Open in Tautulli ↗
              </a>
            )}
          </div>
          {watchHistory.loading && <p className="empty-state">Loading…</p>}
          {watchHistoryResults.length > 0 && <ResultsGrid results={watchHistoryResults} variant="carousel" />}
        </section>
      )}
    </div>
  )
}

/** WatchlistSyncSettings (#154): self-only toggle pair for the watchlist-sync background job --
 * PUT /user/{id}/watchlist-sync, mirroring upstream's own per-user
 * watchlistSyncMovies/watchlistSyncTv settings (UserGeneralSettings), minus the full tabbed
 * settings page that lives in (upstream's own per-media-server-type "Watchlist" naming collapsed
 * to "Plex Watchlist" here, matching this page's existing "Plex Watchlist" section heading). Only
 * meaningful for a Plex-linked account, so ProfilePage only renders this when user.plexId is set. */
function WatchlistSyncSettings({ user, onSaved }: { user: User; onSaved: (u: User) => void }) {
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function toggle(field: 'watchlistSyncMovies' | 'watchlistSyncTv', value: boolean) {
    setSaving(true)
    setError(null)
    try {
      onSaved(
        await apiPut<User>(`/user/${user.id}/watchlist-sync`, {
          watchlistSyncMovies: field === 'watchlistSyncMovies' ? value : user.watchlistSyncMovies,
          watchlistSyncTv: field === 'watchlistSyncTv' ? value : user.watchlistSyncTv,
        }),
      )
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="discover-row">
      <h2>Watchlist Sync</h2>
      <div className="setting-row">
        <div className="setting-row-label">
          <span>Auto-request movies</span>
        </div>
        <div className="setting-row-control">
          <input
            type="checkbox"
            checked={user.watchlistSyncMovies}
            disabled={saving}
            onChange={(e) => toggle('watchlistSyncMovies', e.target.checked)}
          />
        </div>
        <p className="meta-text">Automatically request movies added to your Plex Watchlist.</p>
      </div>
      <div className="setting-row">
        <div className="setting-row-label">
          <span>Auto-request series</span>
        </div>
        <div className="setting-row-control">
          <input
            type="checkbox"
            checked={user.watchlistSyncTv}
            disabled={saving}
            onChange={(e) => toggle('watchlistSyncTv', e.target.checked)}
          />
        </div>
        <p className="meta-text">Automatically request series added to your Plex Watchlist.</p>
      </div>
      {error && <p className="error-text">{error}</p>}
    </section>
  )
}

/** My Profile (#96): the signed-in user's own account view, via UserProfileView above, plus an
 * inline edit of the one field PUT /user/{id} lets a user change about themselves (username; a
 * permission change through this endpoint is refused server-side, #29's owner-only rule). "Edit
 * Settings" is this page's own inline name field, not the full tabbed General/Password/Linked
 * Accounts/Notifications/Permissions editor described in the issue's reference -- that's a
 * materially bigger feature, and #94's own PR already deferred it for the same reason. */
export function ProfilePage() {
  const { user, setUser } = useAuth()
  const [editing, setEditing] = useState(false)

  if (!user) {
    return null
  }

  return (
    <>
      {editing ? (
        <EditProfileForm
          user={user}
          onCancel={() => setEditing(false)}
          onSaved={(updated) => {
            setUser(updated)
            setEditing(false)
          }}
        />
      ) : (
        <UserProfileView
          user={user}
          requestsPath="/request"
          watchlistPath="/watchlist"
          quotaPath={`/user/${user.id}/quota`}
          watchHistoryPath={`/user/${user.id}/watch-history`}
          headerActions={
            <button className="btn" onClick={() => setEditing(true)}>
              Edit Settings
            </button>
          }
        />
      )}
      {user.plexId && <WatchlistSyncSettings user={user} onSaved={setUser} />}
    </>
  )
}
