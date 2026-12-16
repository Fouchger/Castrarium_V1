import { useEffect, useState, type FormEvent } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { ApiError, apiGet } from '../api/client'
import { useAuth } from '../auth/authCtx'
import { signInWithPlex } from '../auth/plexAuth'

type Tab = 'local' | 'jellyfin'

export function LoginPage() {
  const { user, loading, loginLocal, registerFirstAdmin, loginPlex, loginJellyfin } = useAuth()
  const [tab, setTab] = useState<Tab>('local')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [jellyfinUsername, setJellyfinUsername] = useState('')
  const [jellyfinPassword, setJellyfinPassword] = useState('')
  const [jellyfinEmail, setJellyfinEmail] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [plexPending, setPlexPending] = useState(false)
  // null while unknown (still fetching) -- never show either form until we actually know, so a
  // fresh install can't flash the normal sign-in form (which would just confusingly 401) first.
  const [needsSetup, setNeedsSetup] = useState<boolean | null>(null)

  useEffect(() => {
    apiGet<{ needsSetup: boolean }>('/auth/setup-status')
      .then((res) => setNeedsSetup(res.needsSetup))
      .catch(() => setNeedsSetup(false)) // fail closed -- assume setup is already done
  }, [])

  if (loading || needsSetup === null) {
    return null
  }
  if (user) {
    return <Navigate to="/" replace />
  }

  async function handleLocalSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)

    if (needsSetup && password !== confirmPassword) {
      setError("passwords don't match")
      return
    }

    setSubmitting(true)
    try {
      if (needsSetup) {
        await registerFirstAdmin(email, password)
      } else {
        await loginLocal(email, password)
      }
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
      <div className="login-logo">
        <img src="/castrarium-logo.svg" alt="Castrarium" height={28} />
      </div>
      <h1>{needsSetup ? 'Set up Castrarium' : 'Sign in to Castrarium'}</h1>
      {needsSetup && (
        <p className="setup-hint">
          No admin account exists yet. Sign in with Plex or Jellyfin to use that account as the
          admin, or create a local admin account below.
        </p>
      )}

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
            autoComplete={needsSetup ? 'new-password' : 'current-password'}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            minLength={needsSetup ? 8 : undefined}
            required
          />
          {needsSetup && (
            <input
              className="text-input"
              type="password"
              placeholder="Confirm password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          )}
          <button className="btn btn-primary" type="submit" disabled={submitting}>
            {submitting ? (needsSetup ? 'Creating admin account…' : 'Signing in…') : needsSetup ? 'Create admin account' : 'Sign in'}
          </button>
          {!needsSetup && (
            <p className="meta-text">
              <Link to="/forgot-password">Forgot password?</Link>
            </p>
          )}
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
