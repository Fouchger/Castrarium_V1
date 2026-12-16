import { useState, type FormEvent } from 'react'
import { Link, Navigate, Outlet, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../auth/authCtx'

/** The authenticated shell #40's acceptance criteria asks for: a persistent top nav (search box,
 * logged-in user, logout) wrapping every page that needs a session. Pages that don't (just
 * /login right now) render outside this. */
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
      <nav className="top-nav">
        <Link to="/" className="brand">
          <span className="logo-chip">
            <img src="/favicon.svg" alt="" />
          </span>
          Castrarium
        </Link>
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
      </nav>
      <main className="main-content">
        <Outlet />
      </main>
    </div>
  )
}
