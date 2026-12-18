import { Link } from 'react-router-dom'

/** #282: one card per module in a single view, so nothing requires leaving the dashboard to see
 * what's happening across the whole app. Modeled on Seerr's own home + Radarr/Sonarr/Lidarr's
 * "Activity" widgets (one card each). Stat values are layout placeholders (em dash), not
 * fabricated numbers -- wiring each card to real data is its own module's job, not this shell's. */
const MODULES: { label: string; path: string; source: string; stats: string[] }[] = [
  { label: 'Search & Request', path: '/discover', source: 'Seerr home', stats: ['Pending requests', 'Approved today', 'Open issues'] },
  { label: 'Movies', path: '/library/movies', source: 'Radarr Activity', stats: ['Monitored', 'Missing', 'Downloading'] },
  { label: 'TV Series', path: '/library/series', source: 'Sonarr Activity', stats: ['Monitored', 'Missing episodes', 'Downloading'] },
  { label: 'Music', path: '/library/music', source: 'Lidarr Activity', stats: ['Artists monitored', 'Missing albums', 'Downloading'] },
  { label: 'Subtitles', path: '/library/subtitles', source: 'Bazarr Wanted', stats: ['Missing subs', 'Synced today', 'Providers up'] },
  { label: 'Indexers', path: '/admin/indexers', source: 'Prowlarr Stats', stats: ['Indexers up', 'Queries today', 'Grabs today'] },
  { label: 'Downloaders', path: '/downloaders', source: 'qBittorrent + Gluetun', stats: ['Active torrents', 'Queue size', 'VPN status'] },
  { label: 'Autobrr', path: '/autobrr', source: 'autobrr Releases', stats: ['Filters active', 'Matches today', 'IRC connected'] },
]

export function DashboardPage() {
  return (
    <div className="dashboard-page">
      <h1>Dashboard</h1>
      <p className="dashboard-intro">
        One card per module, each pulling its own "Activity"/"Stats"/"Wanted" widget from the app it stands in for.
      </p>
      <div className="dashboard-grid">
        {MODULES.map((m) => (
          <Link key={m.path} to={m.path} className="dashboard-card">
            <div className="dashboard-card-title">{m.label}</div>
            {m.stats.map((s) => (
              <div key={s} className="dashboard-card-stat">
                <span>{s}</span>
                <span className="dashboard-card-stat-value">—</span>
              </div>
            ))}
            <div className="dashboard-card-source">from {m.source}</div>
          </Link>
        ))}
      </div>
      <p className="dashboard-footnote">
        Values shown as — are layout placeholders, not real data; each card links through to its module's own page.
      </p>
    </div>
  )
}
