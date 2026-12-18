import { PermissionManageSettings, PermissionManageUsers } from './auth/permissions'

/** The new sidebar sections (#281) that don't have their own bespoke page/layout yet. Each one
 * gets exactly one flat top-level sidebar link (matching how Indexers and Settings already work
 * -- see IndexersLayout.tsx's own comment on why its five sub-areas are an in-page tab bar, not
 * expandable sidebar entries) plus a generic `SectionTabsLayout` that renders this section's
 * `tabs` as that same tab bar. Search & Request is NOT here: it already has its own hand-built
 * collapsible sidebar group (#278) with its own permission rules, kept as-is in Layout.tsx.
 *
 * `built: true` on a tab means a real page already exists at that exact path (wired up
 * elsewhere in App.tsx); `SectionTabsLayout` renders it via the normal nested-route Outlet, same
 * as any other child route -- the flag only tells App.tsx's route generator not to also
 * generate a ComingSoonPage for it. `soonDomain: true` marks a whole backend domain that isn't
 * implemented yet at all (autobrr, reserved by #240) for the "SOON" sidebar badge.
 */

export interface NavTab {
  label: string
  path: string
  built?: boolean
}

export interface NavSection {
  id: string
  label: string
  /** Index path -- both the sidebar link's target and the layout's own `index` route. */
  path: string
  soonDomain?: boolean
  /** What to build this section's unbuilt tabs from. */
  refNote: string
  tabs: NavTab[]
  /** Omit to show to every signed-in user. */
  permission?: number[]
}

export const NAV_SECTIONS: NavSection[] = [
  {
    id: 'movies',
    label: 'Movies',
    path: '/library/movies',
    refNote: 'Radarr — poster-grid library, Add New search flow, Calendar, Queue table.',
    tabs: [
      { label: 'Movies', path: '/library/movies' },
      { label: 'Add New', path: '/library/movies/add-new' },
      { label: 'Library Import', path: '/library/movies/library-import' },
      { label: 'Collections', path: '/library/movies/collections' },
      { label: 'Calendar', path: '/library/movies/calendar' },
      { label: 'Statistics', path: '/library/movies/statistics' },
      { label: 'Activity', path: '/library/movies/activity' },
      { label: 'History', path: '/library/movies/history' },
      { label: 'Blocklist', path: '/library/movies/blocklist' },
      { label: 'Wanted', path: '/library/movies/wanted' },
      { label: 'Settings', path: '/library/movies/settings' },
    ],
  },
  {
    id: 'series',
    label: 'TV Series',
    path: '/library/series',
    refNote: 'Sonarr — same shell as Movies, but no "Collections" (Sonarr has none).',
    tabs: [
      { label: 'Series', path: '/library/series' },
      { label: 'Add New', path: '/library/series/add-new' },
      { label: 'Library Import', path: '/library/series/library-import' },
      { label: 'Calendar', path: '/library/series/calendar' },
      { label: 'Statistics', path: '/library/series/statistics' },
      { label: 'Activity', path: '/library/series/activity' },
      { label: 'History', path: '/library/series/history' },
      { label: 'Blocklist', path: '/library/series/blocklist' },
      { label: 'Wanted', path: '/library/series/wanted' },
      { label: 'Settings', path: '/library/series/settings' },
    ],
  },
  {
    id: 'music',
    label: 'Music',
    path: '/library/music',
    refNote: 'Lidarr — artist grid (not posters), Unmapped Files reconciliation table, Statistics tab.',
    tabs: [
      { label: 'Artists', path: '/library/music' },
      { label: 'Add New', path: '/library/music/add-new' },
      { label: 'Library Import', path: '/library/music/library-import' },
      { label: 'Unmapped Files', path: '/library/music/unmapped-files' },
      { label: 'Calendar', path: '/library/music/calendar' },
      { label: 'Statistics', path: '/library/music/statistics' },
      { label: 'Activity', path: '/library/music/activity' },
      { label: 'History', path: '/library/music/history' },
      { label: 'Blocklist', path: '/library/music/blocklist' },
      { label: 'Wanted', path: '/library/music/wanted' },
      { label: 'Settings', path: '/library/music/settings' },
    ],
  },
  {
    id: 'subtitles',
    label: 'Subtitles',
    path: '/library/subtitles',
    refNote: 'Bazarr — per-file coverage badges, language profile chips, provider scoring sliders.',
    tabs: [
      { label: 'Movies', path: '/library/subtitles' },
      { label: 'Series', path: '/library/subtitles/series' },
      { label: 'Wanted', path: '/library/subtitles/wanted' },
      { label: 'History', path: '/library/subtitles/history' },
      { label: 'Settings', path: '/library/subtitles/settings' },
    ],
  },
  {
    id: 'downloaders',
    label: 'Downloaders',
    path: '/downloaders',
    refNote:
      'qBittorrent WebUI (torrent/queue table) + Gluetun control-server (VPN health card). Castrarium only talks to their published APIs, never their own UI or source.',
    tabs: [
      { label: 'Activity', path: '/downloaders' },
      { label: 'Queue', path: '/downloaders/queue' },
      { label: 'History', path: '/downloaders/history' },
      { label: 'VPN Status', path: '/downloaders/vpn-status' },
      { label: 'Settings', path: '/downloaders/settings' },
    ],
  },
  {
    id: 'autobrr',
    label: 'Autobrr',
    path: '/autobrr',
    soonDomain: true,
    refNote:
      'autobrr — filter rule-builder, IRC network cards, release match/reject feed. Domain reserved by #240; internal/autobrr/ is not yet implemented.',
    tabs: [
      { label: 'Filters', path: '/autobrr' },
      { label: 'Indexers', path: '/autobrr/indexers' },
      { label: 'Releases', path: '/autobrr/releases' },
      { label: 'IRC Status', path: '/autobrr/irc-status' },
      { label: 'Settings', path: '/autobrr/settings' },
    ],
  },
  {
    id: 'users',
    label: 'Users',
    path: '/admin/users',
    permission: [PermissionManageUsers],
    refNote: 'Seerr Settings → Users — table with role + request-limit columns, per-user detail/edit drawer.',
    tabs: [{ label: 'All Users', path: '/admin/users', built: true }],
  },
  {
    id: 'settings',
    label: 'Settings',
    path: '/admin/settings',
    permission: [PermissionManageSettings],
    refNote:
      'Composite shell — one shared tab layout reused across Movies/Series/Music (Media Mgmt/Profiles/Quality/Custom Formats/Import Lists are identical across Radarr/Sonarr/Lidarr). The full tree (#292) is still being built out inside the existing Settings page.',
    tabs: [{ label: 'General', path: '/admin/settings', built: true }],
  },
  {
    id: 'system',
    label: 'System',
    path: '/system',
    refNote:
      'Radarr/Sonarr/Lidarr/Prowlarr System page — Status/Tasks/Backup/Updates/Events/Log Files tab set, identical across all four upstream apps; build once.',
    tabs: [
      { label: 'Status', path: '/system' },
      { label: 'Tasks', path: '/system/tasks' },
      { label: 'Backup', path: '/system/backup' },
      { label: 'Updates', path: '/system/updates' },
      { label: 'Events', path: '/system/events' },
      { label: 'Log Files', path: '/system/log-files' },
      { label: 'VPN & Client Health', path: '/system/vpn-client-health' },
    ],
  },
]
