import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { apiDelete, apiGet, apiPost, apiPut, ApiError } from '../api/client'
import type { CreateUserResponse, User, UsersResult } from '../api/types'
import { PermissionAdmin } from '../auth/permissions'
import { PermissionToggles } from '../components/PermissionToggles'
import { useApiGet } from '../hooks/useApiGet'

// Matches internal/auth.OwnerUserID -- id 1, Castrarium's first-ever account, which already has
// real server-side protection (can't be deleted, can't have ADMIN revoked by anyone but itself)
// but was showing as plain "Admin" in this list with no visual distinction at all (#168).
const OWNER_USER_ID = 1

function roleLabel(user: User): string {
  if (user.id === OWNER_USER_ID) {
    return 'Owner'
  }
  return (user.permissions & PermissionAdmin) !== 0 ? 'Admin' : 'Member'
}

// Maps this table's own column names to GET /user's `sort` param (#166) -- 'joined' sends no
// `sort` at all, matching the backend's own default (most recently created first), the ordering
// this list has always used.
type SortColumn = 'user' | 'type' | 'role' | 'joined'

function sortParam(column: SortColumn): string {
  switch (column) {
    case 'user':
      return 'displayName'
    case 'type':
      return 'userType'
    case 'role':
      return 'role'
    case 'joined':
      return ''
  }
}

const PAGE_SIZE_OPTIONS = [5, 10, 25, 50, 100]

function displayName(u: User): string {
  return u.username || u.email
}

/** Shared with the admin per-user detail page (#122) -- same username + permission-toggle edit
 * form, so an edit started from either the list or the detail view behaves identically. */
export function EditUserRow({ user, onSaved, onCancel }: { user: User; onSaved: (u: User) => void; onCancel: () => void }) {
  const [username, setUsername] = useState(user.username ?? '')
  const [permissions, setPermissions] = useState(user.permissions)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function toggle(bit: number) {
    setPermissions((p) => (p & bit ? p & ~bit : p | bit))
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError(null)
    try {
      const updated = await apiPut<User>(`/user/${user.id}`, { username: username || null, permissions })
      onSaved(updated)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <form className="user-edit-row" onSubmit={save}>
      <input className="text-input" value={username} onChange={(e) => setUsername(e.target.value)} placeholder="Username" />
      <PermissionToggles value={permissions} onChange={toggle} />
      {error && <p className="error-text">{error}</p>}
      <div className="request-actions">
        <button className="btn btn-primary" type="submit" disabled={saving}>
          Save
        </button>
        <button className="btn" type="button" onClick={onCancel} disabled={saving}>
          Cancel
        </button>
      </div>
    </form>
  )
}

function CreateUserForm({ onCreated, onClose }: { onCreated: (u: User) => void; onClose: () => void }) {
  const [email, setEmail] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [generatedPassword, setGeneratedPassword] = useState<string | null>(null)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      const created = await apiPost<CreateUserResponse>('/user', { email, username, password })
      onCreated(created)
      setEmail('')
      setUsername('')
      setPassword('')
      setGeneratedPassword(created.generatedPassword ?? null)
      if (!created.generatedPassword) {
        onClose()
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSubmitting(false)
    }
  }

  if (generatedPassword) {
    return (
      <p className="meta-text">
        User created. Generated password (already emailed): <strong>{generatedPassword}</strong>{' '}
        <button className="btn" onClick={onClose}>
          Done
        </button>
      </p>
    )
  }

  return (
    <form className="issue-report-form" onSubmit={submit}>
      <input className="text-input" type="email" placeholder="Email" value={email} onChange={(e) => setEmail(e.target.value)} required />
      <input className="text-input" placeholder="Username (optional)" value={username} onChange={(e) => setUsername(e.target.value)} />
      <input
        className="text-input"
        type="password"
        placeholder="Password (optional -- generated if blank)"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
      />
      <div className="issue-report-form-actions">
        <button className="btn btn-primary" type="submit" disabled={submitting}>
          Create
        </button>
        <button className="btn" type="button" onClick={onClose} disabled={submitting}>
          Cancel
        </button>
      </div>
      {error && <p className="error-text">{error}</p>}
    </form>
  )
}

/** Bulk-editing form for every selected row (#167) -- reuses PermissionToggles/EditUserRow's same
 * pattern, but starts from permissions 0 (there's no single meaningful "current value" across a
 * mixed selection) and PUTs the bulk endpoint, which silently skips any selected id it can't
 * touch (self, the owner unless you are the owner, another admin unless you're the owner -- see
 * auth.Service.UpdateUsersPermissions) rather than failing the whole request. */
function BulkEditForm({
  ids,
  onSaved,
  onCancel,
}: {
  ids: number[]
  onSaved: (updated: User[]) => void
  onCancel: () => void
}) {
  const [permissions, setPermissions] = useState(0)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function toggle(bit: number) {
    setPermissions((p) => (p & bit ? p & ~bit : p | bit))
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError(null)
    try {
      const updated = await apiPut<User[]>('/user', { ids, permissions })
      onSaved(updated)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <form className="user-edit-row" onSubmit={save}>
      <p className="meta-text">Setting permissions for {ids.length} selected user{ids.length === 1 ? '' : 's'}:</p>
      <PermissionToggles value={permissions} onChange={toggle} />
      {error && <p className="error-text">{error}</p>}
      <div className="request-actions">
        <button className="btn btn-primary" type="submit" disabled={saving}>
          Save
        </button>
        <button className="btn" type="button" onClick={onCancel} disabled={saving}>
          Cancel
        </button>
      </div>
    </form>
  )
}

/** Admin user management (#94): list every account, create a local one, import Plex users, edit
 * (username + a representative subset of permissions), delete, search/sort/paginate (#166), and
 * bulk-edit permissions across a selection (#167). Enforcement is server-side
 * (PermissionManageUsers on every /user route) -- this page only hides actions a non-admin
 * couldn't use anyway. */
export function UsersPage() {
  const [rawQuery, setRawQuery] = useState('')
  const [query, setQuery] = useState('')
  const [sortColumn, setSortColumn] = useState<SortColumn>('joined')
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('desc')
  const [pageSize, setPageSize] = useState(25)
  const [page, setPage] = useState(0)

  // Debounced search (#166): waits 300ms after the user stops typing before it actually changes
  // the fetch, rather than firing a request per keystroke.
  useEffect(() => {
    const id = setTimeout(() => {
      setQuery(rawQuery)
      setPage(0)
    }, 300)
    return () => clearTimeout(id)
  }, [rawQuery])

  const params = new URLSearchParams({
    sortDirection: sortDirection === 'asc' ? 'asc' : 'desc',
    take: String(pageSize),
    skip: String(page * pageSize),
  })
  const sort = sortParam(sortColumn)
  if (sort) params.set('sort', sort)
  if (query) params.set('q', query)
  const { loading, error, data } = useApiGet<UsersResult>(`/user?${params.toString()}`)

  const [users, setUsers] = useState<User[]>([])
  const [editingID, setEditingID] = useState<number | null>(null)
  const [creating, setCreating] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [importing, setImporting] = useState(false)
  const [selectedIDs, setSelectedIDs] = useState<Set<number>>(new Set())
  const [bulkEditing, setBulkEditing] = useState(false)

  function sortBy(column: SortColumn) {
    if (column === sortColumn) {
      setSortDirection((d) => (d === 'asc' ? 'desc' : 'asc'))
    } else {
      setSortColumn(column)
      setSortDirection('asc')
    }
    setPage(0)
  }

  function sortIndicator(column: SortColumn) {
    if (column !== sortColumn) {
      return null
    }
    return sortDirection === 'asc' ? ' ▲' : ' ▼'
  }

  // users starts as a copy of the fetched data, then gets optimistically mutated locally
  // (create/delete/bulk-edit below) -- re-synced from render, not an effect, whenever the fetch
  // actually produces a new value; the selection is cleared at the same time, since it's keyed by
  // ids from the previous page's results.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setUsers(data?.results ?? [])
    setSelectedIDs(new Set())
  }

  function toggleSelected(id: number) {
    setSelectedIDs((prev) => {
      const next = new Set(prev)
      if (next.has(id)) {
        next.delete(id)
      } else {
        next.add(id)
      }
      return next
    })
  }

  function toggleSelectAll() {
    setSelectedIDs((prev) => (prev.size === users.length ? new Set() : new Set(users.map((u) => u.id))))
  }

  async function importPlexUsers() {
    setImporting(true)
    setActionError(null)
    try {
      await apiPost('/user/import-from-plex')
      const refreshed = await apiGet<UsersResult>(`/user?${params.toString()}`)
      setUsers(refreshed.results)
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong importing Plex users')
    } finally {
      setImporting(false)
    }
  }

  async function remove(id: number) {
    setActionError(null)
    try {
      await apiDelete(`/user/${id}`)
      setUsers((prev) => prev.filter((u) => u.id !== id))
      setSelectedIDs((prev) => {
        const next = new Set(prev)
        next.delete(id)
        return next
      })
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    }
  }

  function finishBulkEdit(updated: User[]) {
    const byID = new Map(updated.map((u) => [u.id, u]))
    setUsers((prev) => prev.map((u) => byID.get(u.id) ?? u))
    if (updated.length < selectedIDs.size) {
      setActionError(
        `${updated.length} of ${selectedIDs.size} selected users were updated -- the rest (yourself, the owner account, or another admin's account) can't be changed this way.`,
      )
    } else {
      setActionError(null)
    }
    setSelectedIDs(new Set())
    setBulkEditing(false)
  }

  const isFiltered = query !== ''

  return (
    <div>
      <div className="browse-header">
        <h1>User List</h1>
        <div className="request-actions">
          {!creating && (
            <button className="btn btn-primary" onClick={() => setCreating(true)}>
              Create Local User
            </button>
          )}
          <button className="btn" onClick={importPlexUsers} disabled={importing}>
            {importing ? 'Importing…' : 'Import Plex Users'}
          </button>
        </div>
      </div>
      {/* Jellyfin import isn't built here: POST /user/import-from-jellyfin takes explicit
          jellyfinUserIds, but there's no endpoint to discover which accounts exist on the
          server to pick from -- a real backend gap, not something this page can work around. */}
      {creating && (
        <CreateUserForm
          onCreated={(u) => setUsers((prev) => [u, ...prev])}
          onClose={() => setCreating(false)}
        />
      )}

      <form className="browse-header" onSubmit={(e) => e.preventDefault()}>
        <input
          className="text-input"
          type="search"
          placeholder="Search by username or email"
          value={rawQuery}
          onChange={(e) => setRawQuery(e.target.value)}
        />
        <select
          className="text-input"
          value={pageSize}
          onChange={(e) => {
            setPageSize(Number(e.target.value))
            setPage(0)
          }}
        >
          {PAGE_SIZE_OPTIONS.map((size) => (
            <option key={size} value={size}>
              {size} per page
            </option>
          ))}
        </select>
        {selectedIDs.size > 0 && !bulkEditing && (
          <button className="btn btn-primary" type="button" onClick={() => setBulkEditing(true)}>
            Bulk Edit ({selectedIDs.size})
          </button>
        )}
      </form>

      {bulkEditing && (
        <BulkEditForm ids={[...selectedIDs]} onSaved={finishBulkEdit} onCancel={() => setBulkEditing(false)} />
      )}

      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {actionError && <p className="error-text">{actionError}</p>}
      {!loading && !error && users.length === 0 && (
        <p className="empty-state">No users {isFiltered ? 'match this search.' : 'yet.'}</p>
      )}

      {!loading && !error && users.length > 0 && (
        <table className="data-table">
          <thead>
            <tr>
              <th>
                <input
                  type="checkbox"
                  checked={selectedIDs.size === users.length}
                  onChange={toggleSelectAll}
                  aria-label="Select all"
                />
              </th>
              <th className="sortable-column" onClick={() => sortBy('user')}>
                User{sortIndicator('user')}
              </th>
              <th className="sortable-column" onClick={() => sortBy('type')}>
                Type{sortIndicator('type')}
              </th>
              <th className="sortable-column" onClick={() => sortBy('role')}>
                Role{sortIndicator('role')}
              </th>
              <th className="sortable-column" onClick={() => sortBy('joined')}>
                Joined{sortIndicator('joined')}
              </th>
              <th />
            </tr>
          </thead>
          <tbody>
            {users.map((u) =>
              editingID === u.id ? (
                <tr key={u.id}>
                  <td colSpan={6}>
                    <EditUserRow
                      user={u}
                      onCancel={() => setEditingID(null)}
                      onSaved={(updated) => {
                        setUsers((prev) => prev.map((x) => (x.id === updated.id ? updated : x)))
                        setEditingID(null)
                      }}
                    />
                  </td>
                </tr>
              ) : (
                <tr key={u.id}>
                  <td>
                    <input
                      type="checkbox"
                      checked={selectedIDs.has(u.id)}
                      onChange={() => toggleSelected(u.id)}
                      aria-label={`Select ${displayName(u)}`}
                    />
                  </td>
                  <td>
                    <Link to={`/admin/users/${u.id}`}>{displayName(u)}</Link>
                    <p className="meta-text">{u.email}</p>
                  </td>
                  <td>{u.userType}</td>
                  <td>{roleLabel(u)}</td>
                  <td>{new Date(u.createdAt).toLocaleDateString()}</td>
                  <td>
                    <div className="request-actions">
                      <button className="btn" onClick={() => setEditingID(u.id)}>
                        Edit
                      </button>
                      {u.id !== OWNER_USER_ID && (
                        <button className="btn btn-danger" onClick={() => remove(u.id)}>
                          Delete
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ),
            )}
          </tbody>
        </table>
      )}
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
    </div>
  )
}
