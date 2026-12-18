import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { apiDelete, ApiError } from '../api/client'
import type { User, UsersResult } from '../api/types'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionManageRequests, PermissionManageUsers } from '../auth/permissions'
import { useApiGet } from '../hooks/useApiGet'
import { EditUserRow } from './UsersPage'
import { UserProfileView } from './ProfilePage'

/** Admin-viewable per-user detail page (#122) -- reuses ProfilePage's own view (stat tiles,
 * Recent Requests, Watchlist carousels) for an arbitrary account instead of only the signed-in
 * admin's own, closing most of epic #121's "Users" gap against Seerr's real /users/:id. There's
 * no single-user GET endpoint (#94 only ever needed the full list) -- this finds its target in
 * that same list rather than adding one just for this page. Edit/Delete reuse UsersPage's own
 * EditUserRow and action, so behavior matches the list exactly; editing replaces the view with
 * the form (same pattern EditUserRow already uses on the list), not Seerr's own full tabbed
 * editor -- out of scope here, same reasoning as ProfilePage's own "Edit Settings". */
export function UserDetailPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { user: viewer } = useAuth()
  // #169: viewing *someone else's* quota needs ManageUsers *and* ManageRequests (an "and", not
  // the usual "or" most /user/{id}/... routes use) -- matches the server-side check exactly, so
  // this is purely about not firing a request that would just come back 403.
  const canViewQuota = viewer !== null && hasAnyPermission(viewer.permissions, PermissionManageUsers) && hasAnyPermission(viewer.permissions, PermissionManageRequests)
  // #170: viewing *someone else's* watch history needs ManageUsers -- matches the server-side
  // self-or-ManageUsers check exactly.
  const canViewWatchHistory = viewer !== null && hasAnyPermission(viewer.permissions, PermissionManageUsers)
  // #166 changed GET /user's response to the paginated {pageInfo, results} shape; no `take` here,
  // so the backend still returns every matching row unbounded (take=0 means no limit) -- this
  // page needs the full list to find its target by id, same as before.
  const { loading, error, data } = useApiGet<UsersResult>('/user')
  const [editing, setEditing] = useState(false)
  const [override, setOverride] = useState<User | null>(null)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  const user = override ?? data?.results.find((u) => String(u.id) === id) ?? null

  async function remove() {
    if (!user) return
    setDeleteError(null)
    try {
      await apiDelete(`/user/${user.id}`)
      navigate('/admin/users')
    } catch (err) {
      setDeleteError(err instanceof ApiError ? err.message : 'something went wrong')
    }
  }

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error) {
    return <p className="error-text">{error}</p>
  }
  if (!user) {
    return <p className="error-text">User not found.</p>
  }

  if (editing) {
    return (
      <EditUserRow
        user={user}
        onCancel={() => setEditing(false)}
        onSaved={(updated) => {
          setOverride(updated)
          setEditing(false)
        }}
      />
    )
  }

  return (
    <>
      {deleteError && <p className="error-text">{deleteError}</p>}
      <UserProfileView
        user={user}
        requestsPath="/request"
        watchlistPath={`/user/${user.id}/watchlist`}
        quotaPath={canViewQuota ? `/user/${user.id}/quota` : null}
        watchHistoryPath={canViewWatchHistory ? `/user/${user.id}/watch-history` : null}
        headerActions={
          <div className="request-actions">
            <button className="btn" onClick={() => setEditing(true)}>
              Edit
            </button>
            <button className="btn btn-danger" onClick={remove}>
              Delete
            </button>
          </div>
        }
      />
    </>
  )
}
