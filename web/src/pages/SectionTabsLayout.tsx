import { NavLink, Outlet } from 'react-router-dom'
import type { NavSection } from '../nav'

/** Generic version of IndexersLayout.tsx's tab-bar pattern (#181), reused for every new #281
 * section instead of writing nine near-identical layouts. Same `.settings-tabs`/`.settings-tab`
 * CSS Settings/Indexers already use. */
export function SectionTabsLayout({ section }: { section: NavSection }) {
  return (
    <div>
      <h1>
        {section.label}
        {section.soonDomain && <span className="soon-tag">SOON</span>}
      </h1>
      <div className="settings-tabs">
        {section.tabs.map((tab) => (
          <NavLink
            key={tab.path}
            to={tab.path}
            end={tab.path === section.path}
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
