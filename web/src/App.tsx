import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { LoginPage } from './pages/LoginPage'
import { DiscoverPage } from './pages/DiscoverPage'
import { BrowsePage } from './pages/BrowsePage'
import { MediaDetailPage } from './pages/MediaDetailPage'
import { RequestsPage } from './pages/RequestsPage'
import { SearchPage } from './pages/SearchPage'
import { AuthProvider } from './auth/AuthContext'

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route element={<Layout />}>
            <Route path="/" element={<DiscoverPage />} />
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
            <Route path="/requests" element={<RequestsPage />} />
            <Route path="/search" element={<SearchPage />} />
          </Route>
        </Routes>
      </AuthProvider>
    </BrowserRouter>
  )
}
