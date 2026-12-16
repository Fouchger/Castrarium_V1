import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Navigate, NavLink, Outlet, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../auth/authCtx'
import type { User } from '../api/types'
import {
  hasAnyPermission,
  PermissionManageBlocklist,
  PermissionManageSettings,
  PermissionManageUsers,
  PermissionViewBlocklist,
} from '../auth/permissions'

/** The authenticated shell #40's acceptance criteria asks for: a persistent sidebar nav (matching
 * Seerr's own real layout -- verified against its actual rendered UI, not guessed), a top search
 * bar, and the logged-in user + logout. Pages that don't need a session (just /login) render
 * outside this. */
export function Layout() {
  const { user, loading, logout } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const [query, setQuery] = useState(params.get('query') ?? '')

  if (loading) {
    return null
  }
  if (!user) {
    return <Navigate to="/login" replace />
  }

  function handleSearchSubmit(e: FormEvent) {
    e.preventDefault()
    if (query.trim()) {
      navigate(`/search?query=${encodeURIComponent(query.trim())}`)
    }
  }

  return (
    <div className="app-shell">
      <nav className="sidebar" aria-label="Primary">
        <Link to="/" className="brand">
          <span className="logo-chip">
            <img src="/favicon.svg" alt="" />
          </span>
          Castrarium
        </Link>
        <ul className="sidebar-nav">
          <li>
            <NavLink to="/" end>
              Discover
            </NavLink>
          </li>
          <li>
            <NavLink to="/movies">Movies</NavLink>
          </li>
          <li>
            <NavLink to="/series">Series</NavLink>
          </li>
          <li>
            <NavLink to="/discover/watchlist">Watchlist</NavLink>
          </li>
          <li>
            <NavLink to="/requests">Requests</NavLink>
          </li>
          <li>
            <NavLink to="/issues">Issues</NavLink>
          </li>
          {hasAnyPermission(user.permissions, PermissionManageBlocklist, PermissionViewBlocklist) && (
            <li>
              <NavLink to="/admin/blocklist">Blocklist</NavLink>
            </li>
          )}
          {hasAnyPermission(user.permissions, PermissionManageUsers) && (
            <li>
              <NavLink to="/admin/users">Users</NavLink>
            </li>
          )}
          {hasAnyPermission(user.permissions, PermissionManageSettings) && (
            <li>
              <NavLink to="/admin/settings">Settings</NavLink>
            </li>
          )}
        </ul>
      </nav>
      <div className="app-shell-content">
        <header className="top-bar">
          <form className="search-form" onSubmit={handleSearchSubmit}>
            <input
              className="text-input"
              type="search"
              placeholder="Search movies and TV shows"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </form>
          <UserMenu user={user} onLogout={logout} />
        </header>
        <main className="main-content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}

/** Account menu modeled on Seerr's own real header (avatar + name/email dropdown with
 * Profile/Requests/Settings/Sign Out) -- the interaction pattern, not any of its actual code or
 * assets, same "verified against its rendered UI, not guessed" approach as the sidebar above. */
function UserMenu({ user, onLogout }: { user: User; onLogout: () => void }) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const displayName = user.username ?? user.email
  const showEmailSeparately = displayName !== user.email
  const initial = displayName.charAt(0).toUpperCase()

  useEffect(() => {
    if (!open) return
    function onPointerDown(e: PointerEvent) {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [open])

  return (
    <div className="user-menu" ref={rootRef}>
      <button
        type="button"
        className="avatar-btn"
        aria-haspopup="true"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <span className="avatar">{initial}</span>
      </button>
      {open && (
        <div className="user-dropdown" role="menu">
          <div className="user-dropdown-header">
            <span className="avatar avatar-lg">{initial}</span>
            <div className="user-dropdown-identity">
              <div className="user-dropdown-name">{displayName}</div>
              {showEmailSeparately && <div className="user-dropdown-email">{user.email}</div>}
            </div>
          </div>
          <Link to="/profile" role="menuitem" onClick={() => setOpen(false)}>
            Profile
          </Link>
          <Link to="/requests" role="menuitem" onClick={() => setOpen(false)}>
            Requests
          </Link>
          {hasAnyPermission(user.permissions, PermissionManageSettings) && (
            <Link to="/admin/settings" role="menuitem" onClick={() => setOpen(false)}>
              Settings
            </Link>
          )}
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false)
              onLogout()
            }}
          >
            Sign Out
          </button>
        </div>
      )}
    </div>
  )
}
