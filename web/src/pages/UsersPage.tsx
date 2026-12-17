import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { apiDelete, apiGet, apiPost, apiPut, ApiError } from '../api/client'
import type { CreateUserResponse, User } from '../api/types'
import {
  PermissionAdmin,
  PermissionManageBlocklist,
  PermissionManageIssues,
  PermissionManageRequests,
  PermissionManageSettings,
  PermissionManageUsers,
} from '../auth/permissions'
import { useApiGet } from '../hooks/useApiGet'

// A representative subset of internal/auth's 23 permission bits -- the "admin capability" grants
// an admin realistically toggles from a user-list quick edit. The full per-request/auto-approve
// bit matrix (and the rest of Seerr's own real tabbed Permissions editor) is deferred -- see this
// PR's own description.
const ADMIN_PERMISSION_TOGGLES: { bit: number; label: string }[] = [
  { bit: PermissionAdmin, label: 'Admin (full access)' },
  { bit: PermissionManageUsers, label: 'Manage Users' },
  { bit: PermissionManageSettings, label: 'Manage Settings' },
  { bit: PermissionManageRequests, label: 'Manage Requests' },
  { bit: PermissionManageIssues, label: 'Manage Issues' },
  { bit: PermissionManageBlocklist, label: 'Manage Blocklist' },
]

function roleLabel(permissions: number): string {
  return (permissions & PermissionAdmin) !== 0 ? 'Admin' : 'Member'
}

type SortColumn = 'user' | 'type' | 'role' | 'joined'

function sortUsers(users: User[], column: SortColumn, direction: 'asc' | 'desc'): User[] {
  const sorted = [...users].sort((a, b) => {
    switch (column) {
      case 'user':
        return displayName(a).localeCompare(displayName(b))
      case 'type':
        return a.userType.localeCompare(b.userType)
      case 'role':
        return roleLabel(a.permissions).localeCompare(roleLabel(b.permissions))
      case 'joined':
        return new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime()
    }
  })
  return direction === 'asc' ? sorted : sorted.reverse()
}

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
      <div className="permission-toggles">
        {ADMIN_PERMISSION_TOGGLES.map((p) => (
          <label key={p.bit} className="permission-toggle">
            <input type="checkbox" checked={(permissions & p.bit) !== 0} onChange={() => toggle(p.bit)} />
            {p.label}
          </label>
        ))}
      </div>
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

/** Admin user management (#94): list every account, create a local one, import Plex users, edit
 * (username + a representative subset of permissions), delete. Enforcement is server-side
 * (PermissionManageUsers on every /user route) -- this page only hides actions a non-admin
 * couldn't use anyway. */
export function UsersPage() {
  const { loading, error, data } = useApiGet<User[]>('/user')
  const [users, setUsers] = useState<User[]>([])
  const [editingID, setEditingID] = useState<number | null>(null)
  const [creating, setCreating] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [importing, setImporting] = useState(false)
  const [sortColumn, setSortColumn] = useState<SortColumn>('joined')
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('desc')

  function sortBy(column: SortColumn) {
    if (column === sortColumn) {
      setSortDirection((d) => (d === 'asc' ? 'desc' : 'asc'))
    } else {
      setSortColumn(column)
      setSortDirection('asc')
    }
  }

  function sortIndicator(column: SortColumn) {
    if (column !== sortColumn) {
      return null
    }
    return sortDirection === 'asc' ? ' ▲' : ' ▼'
  }

  useEffect(() => {
    setUsers(data ?? [])
  }, [data])

  async function importPlexUsers() {
    setImporting(true)
    setActionError(null)
    try {
      await apiPost('/user/import-from-plex')
      setUsers(await apiGet<User[]>('/user'))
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
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    }
  }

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

      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {actionError && <p className="error-text">{actionError}</p>}
      {!loading && !error && users.length === 0 && <p className="empty-state">No users yet.</p>}

      {!loading && !error && users.length > 0 && (
        <table className="data-table">
          <thead>
            <tr>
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
            {sortUsers(users, sortColumn, sortDirection).map((u) =>
              editingID === u.id ? (
                <tr key={u.id}>
                  <td colSpan={5}>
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
                    <Link to={`/admin/users/${u.id}`}>{displayName(u)}</Link>
                    <p className="meta-text">{u.email}</p>
                  </td>
                  <td>{u.userType}</td>
                  <td>{roleLabel(u.permissions)}</td>
                  <td>{new Date(u.createdAt).toLocaleDateString()}</td>
                  <td>
                    <div className="request-actions">
                      <button className="btn" onClick={() => setEditingID(u.id)}>
                        Edit
                      </button>
                      <button className="btn btn-danger" onClick={() => remove(u.id)}>
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ),
            )}
          </tbody>
        </table>
      )}
    </div>
  )
}
