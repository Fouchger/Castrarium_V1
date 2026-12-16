import { useState, type FormEvent } from 'react'
import { Link, Navigate, NavLink, Outlet, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionManageBlocklist, PermissionManageUsers, PermissionViewBlocklist } from '../auth/permissions'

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
        </ul>
        {/* The real Castrarium module this maps to (#95) isn't built yet -- kept visible but
            disabled, same convention as the V2 reference, rather than a dead link pretending to
            work (AGENTS.md: "a stub presented as working behavior is not" fine). */}
        <ul className="sidebar-nav sidebar-nav-disabled">
          <li>
            <span aria-disabled="true">Settings</span>
          </li>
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
          <div className="user-menu">
            <span>{user.username ?? user.email}</span>
            <button className="btn" onClick={() => logout()}>
              Log out
            </button>
          </div>
        </header>
        <main className="main-content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
