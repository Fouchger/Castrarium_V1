import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { LoginPage } from './pages/LoginPage'
import { FirstRunPage } from './pages/FirstRunPage'
import { ComingSoonPage } from './pages/ComingSoonPage'
import { DashboardPage } from './pages/DashboardPage'
import { SectionTabsLayout } from './pages/SectionTabsLayout'
import { NAV_SECTIONS } from './nav'
import { DiscoverPage } from './pages/DiscoverPage'
import { BlocklistPage } from './pages/BlocklistPage'
import { BrowsePage } from './pages/BrowsePage'
import { ForgotPasswordPage } from './pages/ForgotPasswordPage'
import { IndexersLayout } from './pages/indexers/IndexersLayout'
import { IndexersListPage } from './pages/indexers/IndexersListPage'
import { IndexersStatsPage } from './pages/indexers/IndexersStatsPage'
import { IndexersSearchPage } from './pages/indexers/IndexersSearchPage'
import { IndexersHistoryPage } from './pages/indexers/IndexersHistoryPage'
import { IndexersSettingsPage } from './pages/indexers/IndexersSettingsPage'
import { IssueDetailPage } from './pages/IssueDetailPage'
import { IssuesPage } from './pages/IssuesPage'
import { MediaDetailPage } from './pages/MediaDetailPage'
import { ProfilePage } from './pages/ProfilePage'
import { RequestsPage } from './pages/RequestsPage'
import { ResetPasswordPage } from './pages/ResetPasswordPage'
import { SearchPage } from './pages/SearchPage'
import { SettingsPage } from './pages/SettingsPage'
import { UserDetailPage } from './pages/UserDetailPage'
import { UsersPage } from './pages/UsersPage'
import { WatchlistPage } from './pages/WatchlistPage'
import { AuthProvider } from './auth/AuthContext'
import { LocaleProvider } from './i18n/LocaleContext'

export function App() {
  return (
    <LocaleProvider>
    <BrowserRouter>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/first-run" element={<FirstRunPage />} />
          <Route path="/forgot-password" element={<ForgotPasswordPage />} />
          <Route path="/reset-password/:token" element={<ResetPasswordPage />} />
          <Route element={<Layout />}>
            {/* #282: "/" is now the cross-module Dashboard, not Discover -- Discover moved to its
                own /discover path below so it has somewhere to live now the root is taken. */}
            <Route path="/" element={<DashboardPage />} />
            <Route path="/discover" element={<DiscoverPage />} />
            {/* Search & Request's Music tab (#283): no Music domain behind it yet. */}
            <Route
              path="/discover/music"
              element={
                <ComingSoonPage
                  section="Search & Request"
                  page="Music"
                  refNote="Seerr has no music domain to model this on -- this tab exists so a Lidarr-backed Music domain (#287) has somewhere to surface requests once it lands."
                />
              }
            />
            <Route path="/profile" element={<ProfilePage />} />
            <Route path="/movies" element={<BrowsePage mediaType="movie" />} />
            <Route path="/series" element={<BrowsePage mediaType="tv" />} />
            {/* Frontend routes are deliberately /movies/:id and /series/:id (plural), not
                /movie/:id or /tv/:id: those singular paths are already registered, server-side,
                as the real API routes (GET /movie/{id}, GET /tv/{id}) that this very page fetches
                from. Reusing them here would mean a hard refresh or a shared link to a detail
                page hits Go's http.ServeMux API route instead of the SPA's static-file/index.html
                fallback (internal/webui) -- a real bug this avoids, not a style choice. */}
            <Route path="/movies/:id" element={<MediaDetailPage mediaType="movie" />} />
            <Route path="/series/:id" element={<MediaDetailPage mediaType="tv" />} />
            {/* /discover/watchlist, not /watchlist: the latter is already the real backend API
                route (GET /watchlist) this page fetches from -- same routing-collision bug (and
                same fix) as #90's /movies/:id, /series/:id. This also happens to mirror
                upstream Seerr's own src/pages/discover/watchlist.tsx path. */}
            <Route path="/discover/watchlist" element={<WatchlistPage />} />
            <Route path="/requests" element={<RequestsPage />} />
            {/* /issues, /issues/:id (plural) -- GET /issue/{id} (singular) is the real API route
                this page's detail view fetches from; same routing-collision avoidance as above. */}
            <Route path="/issues" element={<IssuesPage />} />
            <Route path="/issues/:id" element={<IssueDetailPage />} />
            {/* /admin/users, /admin/blocklist -- not /user or /blocklist, which are already the
                real backend API routes (GET /user, GET /blocklist) these pages fetch from. Same
                routing-collision avoidance as the rest of this slice's own frontend routes. */}
            <Route path="/admin/users" element={<UsersPage />} />
            <Route path="/admin/users/:id" element={<UserDetailPage />} />
            <Route path="/admin/blocklist" element={<BlocklistPage />} />
            {/* /admin/indexers, not /indexers -- deliberately under the same /admin prefix as
                Users/Blocklist/Settings above, none of which is a real backend API route prefix
                (see vite.config.ts's own apiPaths list). A bare /indexers would very likely
                collide with a future backend REST route for indexer CRUD (GET /indexers,
                GET /indexers/{id}), the exact same routing-collision bug class already hit and
                fixed for /movies, /discover/watchlist, and /firstrun -- avoided up front here
                since #181's whole job is giving every later Indexers child issue somewhere safe
                to mount. */}
            <Route path="/admin/indexers" element={<IndexersLayout />}>
              <Route index element={<IndexersListPage />} />
              <Route path="stats" element={<IndexersStatsPage />} />
              <Route path="search" element={<IndexersSearchPage />} />
              <Route path="history" element={<IndexersHistoryPage />} />
              <Route path="settings" element={<IndexersSettingsPage />} />
            </Route>
            <Route path="/admin/settings" element={<SettingsPage />} />
            <Route path="/search" element={<SearchPage />} />
            {/* #281's remaining sections (Movies/TV Series/Music/Subtitles/Downloaders/Autobrr/
                System): each gets SectionTabsLayout (IndexersLayout's pattern, generalized) and
                a ComingSoonPage per tab -- real content lands via #285-290/#293, porting from
                archive/dev-v1-2026-12-19. Users and Settings aren't generated here: each has
                only one tab, so it's just the plain route above, no tab bar needed. */}
            {NAV_SECTIONS.filter((section) => section.tabs.length > 1).map((section) => (
              <Route key={section.id} path={section.path} element={<SectionTabsLayout section={section} />}>
                {section.tabs.map((tab) => {
                  const relativePath = tab.path === section.path ? undefined : tab.path.slice(section.path.length + 1)
                  const element = (
                    <ComingSoonPage
                      section={section.label}
                      page={tab.label}
                      refNote={section.refNote}
                      soonDomain={section.soonDomain}
                    />
                  )
                  return relativePath ? (
                    <Route key={tab.path} path={relativePath} element={element} />
                  ) : (
                    <Route key={tab.path} index element={element} />
                  )
                })}
              </Route>
            ))}
          </Route>
        </Routes>
      </AuthProvider>
    </BrowserRouter>
    </LocaleProvider>
  )
}
