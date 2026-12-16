import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { LoginPage } from './pages/LoginPage'
import { DiscoverPage } from './pages/DiscoverPage'
import { BrowsePage } from './pages/BrowsePage'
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
            <Route path="/requests" element={<RequestsPage />} />
            <Route path="/search" element={<SearchPage />} />
          </Route>
        </Routes>
      </AuthProvider>
    </BrowserRouter>
  )
}
