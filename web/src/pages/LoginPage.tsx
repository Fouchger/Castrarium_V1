import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { ApiError, apiGet } from '../api/client'
import { useAuth } from '../auth/authCtx'
import { signInWithPlex } from '../auth/plexAuth'
import { useJellyfinQuickConnect } from '../auth/jellyfinQuickConnect'
import { BackdropFader } from '../components/BackdropFader'
import { Modal } from '../components/Modal'
import { PasswordInput } from '../components/PasswordInput'

type Tab = 'local' | 'jellyfin'

interface SetupStatus {
  needsSetup: boolean
  emailConfigured: boolean
}

function hasTrailingWhitespace(value: string) {
  return /\s$/.test(value)
}

export function LoginPage() {
  const { user, loading, loginLocal, registerFirstAdmin, loginPlex, loginJellyfin, setUser } = useAuth()
  const [tab, setTab] = useState<Tab>('local')
  const [email, setEmail] = useState('')
  const [emailTouched, setEmailTouched] = useState(false)
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [jellyfinUsername, setJellyfinUsername] = useState('')
  const [jellyfinUsernameTouched, setJellyfinUsernameTouched] = useState(false)
  const [jellyfinPassword, setJellyfinPassword] = useState('')
  const [jellyfinEmail, setJellyfinEmail] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [plexPending, setPlexPending] = useState(false)
  const [backdrops, setBackdrops] = useState<string[]>([])
  const firstFieldRef = useRef<HTMLInputElement>(null)
  // null while unknown (still fetching) -- never show either form until we actually know, so a
  // fresh install can't flash the normal sign-in form (which would just confusingly 401) first.
  const [setupStatus, setSetupStatus] = useState<SetupStatus | null>(null)

  const quickConnect = useJellyfinQuickConnect((loggedInUser) => setUser(loggedInUser))
  const [quickConnectOpen, setQuickConnectOpen] = useState(false)

  useEffect(() => {
    apiGet<SetupStatus>('/auth/setup-status')
      .then(setSetupStatus)
      .catch(() => setSetupStatus({ needsSetup: false, emailConfigured: false })) // fail closed
  }, [])

  // #310: a rotating TMDB backdrop behind the card, like Seerr's own login page -- best-effort,
  // a failure here (e.g. no TMDB key configured) just means no backdrop, never blocks sign-in.
  useEffect(() => {
    apiGet<{ backdrops: string[] }>('/backdrops')
      .then((res) => setBackdrops(res.backdrops))
      .catch(() => setBackdrops([]))
  }, [])

  // #311: focus the first field of whichever form is showing, and whenever the tab switches.
  useEffect(() => {
    firstFieldRef.current?.focus()
  }, [tab])

  const needsSetup = setupStatus?.needsSetup ?? null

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

  const emailRequiredError = emailTouched && !email ? 'an email is required' : null
  const emailWhitespaceWarning = emailTouched && email && hasTrailingWhitespace(email) ? 'the email ends with whitespace' : null
  const jellyfinUsernameRequiredError =
    jellyfinUsernameTouched && !jellyfinUsername ? 'a username is required' : null
  const jellyfinUsernameWhitespaceWarning =
    jellyfinUsernameTouched && jellyfinUsername && hasTrailingWhitespace(jellyfinUsername)
      ? 'the username ends with whitespace'
      : null

  // Trailing whitespace is a non-blocking tip, not a validation error -- matches Seerr's own
  // LocalLogin.tsx, where the same check feeds a separate warning, not its Yup schema's isValid.
  const localFormValid = !!email && !!password && (!needsSetup || !!confirmPassword)
  const jellyfinFormValid = !!jellyfinUsername && !!jellyfinPassword

  const showForgotPassword = !needsSetup && !!setupStatus?.emailConfigured

  return (
    <div className="login-page-wrapper">
      <BackdropFader backdrops={backdrops} />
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

        <div key={tab} className="login-form-switch">
          {tab === 'local' ? (
            <form className="login-form" onSubmit={handleLocalSubmit}>
              <div className="form-input-field">
                <input
                  ref={firstFieldRef}
                  className="text-input"
                  // type="text" + inputMode="email" deliberately, not type="email" -- an
                  // email-typed input auto-strips leading/trailing whitespace from .value before
                  // it ever reaches this handler (confirmed live), which would make the
                  // trailing-whitespace warning below permanently unreachable. Matches Seerr's
                  // own LocalLogin.tsx field exactly for this reason, not by oversight.
                  type="text"
                  inputMode="email"
                  placeholder="Email"
                  autoComplete="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  onBlur={() => setEmailTouched(true)}
                  required
                />
                {emailWhitespaceWarning && <p className="warning-text">{emailWhitespaceWarning}</p>}
                {emailRequiredError && <p className="error-text">{emailRequiredError}</p>}
              </div>
              <PasswordInput
                className="text-input"
                placeholder="Password"
                autoComplete={needsSetup ? 'new-password' : 'current-password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                minLength={needsSetup ? 8 : undefined}
                required
              />
              {needsSetup && (
                <PasswordInput
                  className="text-input"
                  placeholder="Confirm password"
                  autoComplete="new-password"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  required
                />
              )}
              <button className="btn btn-primary" type="submit" disabled={submitting || !localFormValid}>
                {submitting ? (needsSetup ? 'Creating admin account…' : 'Signing in…') : needsSetup ? 'Create admin account' : 'Sign in'}
              </button>
              {showForgotPassword && (
                <p className="meta-text">
                  <Link to="/forgot-password">Forgot password?</Link>
                </p>
              )}
            </form>
          ) : (
            <form className="login-form" onSubmit={handleJellyfinSubmit}>
              <div className="form-input-field">
                <input
                  ref={firstFieldRef}
                  className="text-input"
                  type="text"
                  placeholder="Jellyfin username"
                  autoComplete="username"
                  value={jellyfinUsername}
                  onChange={(e) => setJellyfinUsername(e.target.value)}
                  onBlur={() => setJellyfinUsernameTouched(true)}
                  required
                />
                {jellyfinUsernameWhitespaceWarning && (
                  <p className="warning-text">{jellyfinUsernameWhitespaceWarning}</p>
                )}
                {jellyfinUsernameRequiredError && <p className="error-text">{jellyfinUsernameRequiredError}</p>}
              </div>
              <PasswordInput
                className="text-input"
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
              <button className="btn btn-primary" type="submit" disabled={submitting || !jellyfinFormValid}>
                {submitting ? 'Signing in…' : 'Sign in'}
              </button>
              {!needsSetup && (
                <button
                  type="button"
                  className="btn btn-ghost"
                  onClick={() => {
                    setError(null)
                    setQuickConnectOpen(true)
                    quickConnect.start(jellyfinEmail || undefined)
                  }}
                >
                  Quick Connect
                </button>
              )}
            </form>
          )}
        </div>
      </div>

      {quickConnectOpen && (
        <Modal
          title="Quick Connect"
          subtitle="Enter this code in your Jellyfin app under Quick Connect, or approve it there."
          onCancel={() => {
            quickConnect.cancel()
            setQuickConnectOpen(false)
          }}
        >
          {quickConnect.error ? (
            <p className="error-text">{quickConnect.error}</p>
          ) : quickConnect.code ? (
            <p className="quick-connect-code">{quickConnect.code}</p>
          ) : (
            <p className="meta-text">Starting Quick Connect…</p>
          )}
        </Modal>
      )}
    </div>
  )
}
