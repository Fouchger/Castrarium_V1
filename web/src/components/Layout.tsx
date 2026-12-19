import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, matchPath, Navigate, NavLink, Outlet, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../auth/authCtx'
import { apiGet } from '../api/client'
import type { FirstRunStatus, User } from '../api/types'
import {
  hasAnyPermission,
  PermissionManageBlocklist,
  PermissionManageIndexers,
  PermissionManageSettings,
  PermissionViewBlocklist,
} from '../auth/permissions'
import { Avatar } from './Avatar'
import { NAV_SECTIONS } from '../nav'

/** The authenticated shell #40's acceptance criteria asks for: a persistent sidebar nav (matching
 * Seerr's own real layout -- verified against its actual rendered UI, not guessed), a top search
 * bar, and the logged-in user + logout. Pages that don't need a session (just /login) render
 * outside this. */
export function Layout() {
  const { user, loading, logout } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [params] = useSearchParams()
  const [query, setQuery] = useState(params.get('query') ?? '')
  // #201: only an admin can act on the first-run wizard's steps (both touch /settings/* routes
  // gated on ManageSettings), so a non-admin user logging into a freshly-installed instance never
  // sees it blocking them -- it'll show the next time an admin signs in instead. 'unknown' means
  // "don't redirect yet, still checking" -- never flash the app then yank the admin to the
  // wizard, or (worse) flash the wizard then yank back.
  const canCheckFirstRun = !!user && hasAnyPermission(user.permissions, PermissionManageSettings)
  const [firstRunNeeded, setFirstRunNeeded] = useState<'unknown' | boolean>(canCheckFirstRun ? 'unknown' : false)
  // The "not an admin, so no check needed" branch is derived during render (it needs nothing
  // async) rather than set at the top of the effect below, which now only runs the actual fetch.
  const [trackedCanCheck, setTrackedCanCheck] = useState(canCheckFirstRun)
  if (canCheckFirstRun !== trackedCanCheck) {
    setTrackedCanCheck(canCheckFirstRun)
    setFirstRunNeeded(canCheckFirstRun ? 'unknown' : false)
  }

  useEffect(() => {
    if (!canCheckFirstRun) {
      return
    }
    let cancelled = false
    apiGet<FirstRunStatus>('/firstrun/status')
      .then((status) => {
        if (!cancelled) setFirstRunNeeded(!status.wizardCompleted)
      })
      .catch(() => {
        // fail closed -- if the check itself fails, don't block the admin from the app over it
        if (!cancelled) setFirstRunNeeded(false)
      })
    return () => {
      cancelled = true
    }
  }, [canCheckFirstRun])

  const permissions = user?.permissions ?? 0
  // Indexers moved out to its own top-level sidebar entry below (#281) -- it's Prowlarr's own
  // domain, not part of the request portal, and the agreed IA (see the mockup linked on #281)
  // puts it alongside Movies/Series/etc., not nested under Search & Request.
  const discoverGroupItems = [
    { to: '/discover', label: 'Discover', end: true },
    { to: '/movies', label: 'Movies' },
    { to: '/series', label: 'Series' },
    // Music search/request isn't built yet (no Music domain behind it) -- same ComingSoonPage
    // treatment as the new top-level sections below, just inside this existing group.
    { to: '/discover/music', label: 'Music' },
    { to: '/discover/watchlist', label: 'Watchlist' },
    { to: '/requests', label: 'Requests' },
    { to: '/issues', label: 'Issues' },
    hasAnyPermission(permissions, PermissionManageBlocklist, PermissionViewBlocklist) && {
      to: '/admin/blocklist',
      label: 'Blocklist',
    },
  ].filter((item): item is { to: string; label: string; end?: boolean } => !!item)
  const isDiscoverGroupActive = discoverGroupItems.some((item) =>
    matchPath({ path: item.to, end: item.end ?? false }, location.pathname),
  )
  const [discoverExpanded, setDiscoverExpanded] = useState(isDiscoverGroupActive)
  // Same "derive during render" pattern as trackedCanCheck above, not an effect: force the group
  // open the moment navigation lands on one of its subpages, but once open, let a manual collapse
  // (the button below) stick until the next such navigation, rather than snapping back open on
  // every render while already active.
  const [trackedGroupActive, setTrackedGroupActive] = useState(isDiscoverGroupActive)
  if (isDiscoverGroupActive !== trackedGroupActive) {
    setTrackedGroupActive(isDiscoverGroupActive)
    if (isDiscoverGroupActive) {
      setDiscoverExpanded(true)
    }
  }

  if (loading) {
    return null
  }
  if (!user) {
    return <Navigate to="/login" replace />
  }
  if (firstRunNeeded === 'unknown') {
    return null
  }
  // Exempt /admin/settings -- the wizard's own "Go to Settings" link sends an admin here
  // specifically to finish a step (e.g. connect a Radarr/Sonarr server) without needing a
  // separate pass-through mechanism; gating it the same as every other page would just bounce
  // them straight back to /first-run, making that link non-functional. Found by actually
  // clicking the link during manual verification, not spotted by inspection.
  if (firstRunNeeded && location.pathname !== '/admin/settings') {
    return <Navigate to="/first-run" replace />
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
              Dashboard
            </NavLink>
          </li>
          <li className="sidebar-group">
            <button
              type="button"
              className={`sidebar-group-toggle${isDiscoverGroupActive ? ' active' : ''}`}
              aria-expanded={discoverExpanded}
              onClick={() => setDiscoverExpanded((expanded) => !expanded)}
            >
              <span>Search &amp; Request</span>
              <span className="sidebar-group-chevron" aria-hidden="true">
                {discoverExpanded ? '\u25BE' : '\u25B8'}
              </span>
            </button>
            {discoverExpanded && (
              <ul className="sidebar-subnav">
                {discoverGroupItems.map((item) => (
                  <li key={item.to}>
                    <NavLink to={item.to} end={item.end}>
                      {item.label}
                    </NavLink>
                  </li>
                ))}
              </ul>
            )}
          </li>
          {hasAnyPermission(permissions, PermissionManageIndexers) && (
            <li>
              <NavLink to="/admin/indexers">Indexers</NavLink>
            </li>
          )}
          {/* #281's remaining top-level sections: one flat link each (same pattern Indexers and
              Settings already use -- their own sub-areas are an in-page tab bar, via
              SectionTabsLayout, not more sidebar nesting). Unbuilt domains render ComingSoonPage
              tabs until their own child issue (#285-290, #293) ports them from
              archive/dev-v1-2026-12-19. */}
          {NAV_SECTIONS.filter((s) => !s.permission || hasAnyPermission(permissions, ...s.permission)).map((s) => (
            <li key={s.id}>
              <NavLink to={s.path}>
                {s.label}
                {s.soonDomain && <span className="soon-tag">SOON</span>}
              </NavLink>
            </li>
          ))}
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
        <Avatar name={displayName} avatarUrl={user.avatarUrl} size={36} />
      </button>
      {open && (
        <div className="user-dropdown" role="menu">
          <div className="user-dropdown-header">
            <Avatar name={displayName} avatarUrl={user.avatarUrl} size={44} />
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
