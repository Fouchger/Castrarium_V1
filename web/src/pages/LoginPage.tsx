import { useState, type FormEvent } from 'react'
import { Navigate } from 'react-router-dom'
import { ApiError } from '../api/client'
import { useAuth } from '../auth/authCtx'
import { signInWithPlex } from '../auth/plexAuth'

type Tab = 'local' | 'jellyfin'

export function LoginPage() {
  const { user, loading, loginLocal, loginPlex, loginJellyfin } = useAuth()
  const [tab, setTab] = useState<Tab>('local')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [jellyfinUsername, setJellyfinUsername] = useState('')
  const [jellyfinPassword, setJellyfinPassword] = useState('')
  const [jellyfinEmail, setJellyfinEmail] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [plexPending, setPlexPending] = useState(false)

  if (loading) {
    return null
  }
  if (user) {
    return <Navigate to="/" replace />
  }

  async function handleLocalSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      await loginLocal(email, password)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong signing in')
    } finally {
      setSubmitting(false)
    }
  }

  async function handleJellyfinSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      await loginJellyfin(jellyfinUsername, jellyfinPassword, jellyfinEmail || undefined)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong signing in')
    } finally {
      setSubmitting(false)
    }
  }

  async function handlePlexClick() {
    setError(null)
    setPlexPending(true)
    try {
      const token = await signInWithPlex()
      await loginPlex(token)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'something went wrong signing in with Plex')
    } finally {
      setPlexPending(false)
    }
  }

  return (
    <div className="login-page">
      <h1>Sign in to Castrarium</h1>

      <div className="sso-buttons">
        <button className="btn" onClick={handlePlexClick} disabled={plexPending}>
          {plexPending ? 'Waiting for Plex…' : 'Sign in with Plex'}
        </button>
        <button
          className="btn"
          onClick={() => {
            setError(null)
            setTab(tab === 'jellyfin' ? 'local' : 'jellyfin')
          }}
        >
          Sign in with Jellyfin
        </button>
      </div>

      <div className="login-divider">or</div>

      {error && <p className="error-text">{error}</p>}

      {tab === 'local' ? (
        <form className="login-form" onSubmit={handleLocalSubmit}>
          <input
            className="text-input"
            type="email"
            placeholder="Email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
          <input
            className="text-input"
            type="password"
            placeholder="Password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
          <button className="btn btn-primary" type="submit" disabled={submitting}>
            {submitting ? 'Signing in…' : 'Sign in'}
          </button>
        </form>
      ) : (
        <form className="login-form" onSubmit={handleJellyfinSubmit}>
          <input
            className="text-input"
            type="text"
            placeholder="Jellyfin username"
            autoComplete="username"
            value={jellyfinUsername}
            onChange={(e) => setJellyfinUsername(e.target.value)}
            required
          />
          <input
            className="text-input"
            type="password"
            placeholder="Jellyfin password"
            autoComplete="current-password"
            value={jellyfinPassword}
            onChange={(e) => setJellyfinPassword(e.target.value)}
            required
          />
          <input
            className="text-input"
            type="email"
            placeholder="Email (only needed the very first time, to create the admin account)"
            autoComplete="email"
            value={jellyfinEmail}
            onChange={(e) => setJellyfinEmail(e.target.value)}
          />
          <button className="btn btn-primary" type="submit" disabled={submitting}>
            {submitting ? 'Signing in…' : 'Sign in'}
          </button>
        </form>
      )}
    </div>
  )
}
