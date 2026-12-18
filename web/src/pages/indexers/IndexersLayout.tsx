import { NavLink, Outlet } from 'react-router-dom'

/** The five sub-areas #181's own issue body asks for, matching Prowlarr's real left-nav layout
 * (Indexers / Stats / Search / History / Settings) one level down instead of as Prowlarr's own
 * expandable top-level sidebar entries -- the issue is explicit that this is a route/nav
 * skeleton using Castrarium's *own* existing components, not a chrome port. Reuses the exact
 * tab-bar pattern SettingsPage.tsx already established (.settings-tabs/.settings-tab), just
 * driven by real routes (NavLink) instead of in-component state, since each sub-area here is its
 * own child issue's independent route rather than one shared tabbed page -- see #181's own
 * acceptance criteria ("later child issues fill them in rather than re-creating the route"). */
const TABS: { to: string; label: string; end?: boolean }[] = [
  { to: '/admin/indexers', label: 'Indexers', end: true },
  { to: '/admin/indexers/stats', label: 'Stats' },
  { to: '/admin/indexers/search', label: 'Search' },
  { to: '/admin/indexers/history', label: 'History' },
  { to: '/admin/indexers/settings', label: 'Settings' },
]

export function IndexersLayout() {
  return (
    <div>
      <h1>Indexers</h1>
      <div className="settings-tabs">
        {TABS.map((tab) => (
          <NavLink
            key={tab.to}
            to={tab.to}
            end={tab.end}
            className={({ isActive }) => `settings-tab${isActive ? ' settings-tab-active' : ''}`}
          >
            {tab.label}
          </NavLink>
        ))}
      </div>
      <Outlet />
    </div>
  )
}
