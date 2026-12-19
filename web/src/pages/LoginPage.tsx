import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { defineMessages, useIntl } from 'react-intl'
import { ApiError, apiGet } from '../api/client'
import { useAuth } from '../auth/authCtx'
import { signInWithPlex } from '../auth/plexAuth'
import { useJellyfinQuickConnect } from '../auth/jellyfinQuickConnect'
import { BackdropFader } from '../components/BackdropFader'
import { LanguagePicker } from '../components/LanguagePicker'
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

// #312: every user-facing string on this page goes through react-intl, matching Seerr's own
// components.Login namespace convention (src/components/Login/*.tsx) -- the first page wired
// this way, per that issue's own scope (plumbing, not a translation effort: only en/defaultMessage
// exists today).
const messages = defineMessages({
  setupTitle: { id: 'login.setupTitle', defaultMessage: 'Set up Castrarium' },
  signinTitle: { id: 'login.signinTitle', defaultMessage: 'Sign in to Castrarium' },
  setupHint: {
    id: 'login.setupHint',
    defaultMessage:
      'No admin account exists yet. Sign in with Plex or Jellyfin to use that account as the admin, or create a local admin account below.',
  },
  signinWithPlex: { id: 'login.signinWithPlex', defaultMessage: 'Sign in with Plex' },
  waitingForPlex: { id: 'login.waitingForPlex', defaultMessage: 'Waiting for Plex…' },
  signinWithJellyfin: { id: 'login.signinWithJellyfin', defaultMessage: 'Sign in with Jellyfin' },
  or: { id: 'login.or', defaultMessage: 'or' },
  emailPlaceholder: { id: 'login.emailPlaceholder', defaultMessage: 'Email' },
  passwordPlaceholder: { id: 'login.passwordPlaceholder', defaultMessage: 'Password' },
  confirmPasswordPlaceholder: { id: 'login.confirmPasswordPlaceholder', defaultMessage: 'Confirm password' },
  emailRequired: { id: 'login.emailRequired', defaultMessage: 'an email is required' },
  emailWhitespace: { id: 'login.emailWhitespace', defaultMessage: 'the email ends with whitespace' },
  usernameRequired: { id: 'login.usernameRequired', defaultMessage: 'a username is required' },
  usernameWhitespace: { id: 'login.usernameWhitespace', defaultMessage: 'the username ends with whitespace' },
  creatingAdmin: { id: 'login.creatingAdmin', defaultMessage: 'Creating admin account…' },
  signingIn: { id: 'login.signingIn', defaultMessage: 'Signing in…' },
  createAdmin: { id: 'login.createAdmin', defaultMessage: 'Create admin account' },
  signIn: { id: 'login.signIn', defaultMessage: 'Sign in' },
  forgotPassword: { id: 'login.forgotPassword', defaultMessage: 'Forgot password?' },
  jellyfinUsernamePlaceholder: { id: 'login.jellyfinUsernamePlaceholder', defaultMessage: 'Jellyfin username' },
  jellyfinPasswordPlaceholder: { id: 'login.jellyfinPasswordPlaceholder', defaultMessage: 'Jellyfin password' },
  jellyfinEmailPlaceholder: {
    id: 'login.jellyfinEmailPlaceholder',
    defaultMessage: 'Email (only needed the very first time, to create the admin account)',
  },
  quickConnect: { id: 'login.quickConnect', defaultMessage: 'Quick Connect' },
  quickConnectSubtitle: {
    id: 'login.quickConnectSubtitle',
    defaultMessage: 'Enter this code in your Jellyfin app under Quick Connect, or approve it there.',
  },
  quickConnectStarting: { id: 'login.quickConnectStarting', defaultMessage: 'Starting Quick Connect…' },
  passwordsDontMatch: { id: 'login.passwordsDontMatch', defaultMessage: "passwords don't match" },
  somethingWentWrong: { id: 'login.somethingWentWrong', defaultMessage: 'something went wrong signing in' },
  somethingWentWrongPlex: {
    id: 'login.somethingWentWrongPlex',
    defaultMessage: 'something went wrong signing in with Plex',
  },
})

export function LoginPage() {
  const intl = useIntl()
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
      setError(intl.formatMessage(messages.passwordsDontMatch))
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
      setError(err instanceof ApiError ? err.message : intl.formatMessage(messages.somethingWentWrong))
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
      setError(err instanceof ApiError ? err.message : intl.formatMessage(messages.somethingWentWrong))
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
      setError(err instanceof Error ? err.message : intl.formatMessage(messages.somethingWentWrongPlex))
    } finally {
      setPlexPending(false)
    }
  }

  const emailRequiredError = emailTouched && !email ? intl.formatMessage(messages.emailRequired) : null
  const emailWhitespaceWarning =
    emailTouched && email && hasTrailingWhitespace(email) ? intl.formatMessage(messages.emailWhitespace) : null
  const jellyfinUsernameRequiredError =
    jellyfinUsernameTouched && !jellyfinUsername ? intl.formatMessage(messages.usernameRequired) : null
  const jellyfinUsernameWhitespaceWarning =
    jellyfinUsernameTouched && jellyfinUsername && hasTrailingWhitespace(jellyfinUsername)
      ? intl.formatMessage(messages.usernameWhitespace)
      : null

  // Trailing whitespace is a non-blocking tip, not a validation error -- matches Seerr's own
  // LocalLogin.tsx, where the same check feeds a separate warning, not its Yup schema's isValid.
  const localFormValid = !!email && !!password && (!needsSetup || !!confirmPassword)
  const jellyfinFormValid = !!jellyfinUsername && !!jellyfinPassword

  const showForgotPassword = !needsSetup && !!setupStatus?.emailConfigured

  return (
    <div className="login-page-wrapper">
      <BackdropFader backdrops={backdrops} />
      <div className="login-page-corner">
        <LanguagePicker />
      </div>
      <div className="login-page">
        <div className="login-logo">
          <img src="/castrarium-logo.svg" alt="Castrarium" height={28} />
        </div>
        <h1>{intl.formatMessage(needsSetup ? messages.setupTitle : messages.signinTitle)}</h1>
        {needsSetup && <p className="setup-hint">{intl.formatMessage(messages.setupHint)}</p>}

        <div className="sso-buttons">
          <button className="btn" onClick={handlePlexClick} disabled={plexPending}>
            {intl.formatMessage(plexPending ? messages.waitingForPlex : messages.signinWithPlex)}
          </button>
          <button
            className="btn"
            onClick={() => {
              setError(null)
              setTab(tab === 'jellyfin' ? 'local' : 'jellyfin')
            }}
          >
            {intl.formatMessage(messages.signinWithJellyfin)}
          </button>
        </div>

        <div className="login-divider">{intl.formatMessage(messages.or)}</div>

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
                  placeholder={intl.formatMessage(messages.emailPlaceholder)}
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
                placeholder={intl.formatMessage(messages.passwordPlaceholder)}
                autoComplete={needsSetup ? 'new-password' : 'current-password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                minLength={needsSetup ? 8 : undefined}
                required
              />
              {needsSetup && (
                <PasswordInput
                  className="text-input"
                  placeholder={intl.formatMessage(messages.confirmPasswordPlaceholder)}
                  autoComplete="new-password"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  required
                />
              )}
              <button className="btn btn-primary" type="submit" disabled={submitting || !localFormValid}>
                {intl.formatMessage(
                  submitting
                    ? needsSetup
                      ? messages.creatingAdmin
                      : messages.signingIn
                    : needsSetup
                      ? messages.createAdmin
                      : messages.signIn,
                )}
              </button>
              {showForgotPassword && (
                <p className="meta-text">
                  <Link to="/forgot-password">{intl.formatMessage(messages.forgotPassword)}</Link>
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
                  placeholder={intl.formatMessage(messages.jellyfinUsernamePlaceholder)}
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
                placeholder={intl.formatMessage(messages.jellyfinPasswordPlaceholder)}
                autoComplete="current-password"
                value={jellyfinPassword}
                onChange={(e) => setJellyfinPassword(e.target.value)}
                required
              />
              <input
                className="text-input"
                type="email"
                placeholder={intl.formatMessage(messages.jellyfinEmailPlaceholder)}
                autoComplete="email"
                value={jellyfinEmail}
                onChange={(e) => setJellyfinEmail(e.target.value)}
              />
              <button className="btn btn-primary" type="submit" disabled={submitting || !jellyfinFormValid}>
                {intl.formatMessage(submitting ? messages.signingIn : messages.signIn)}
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
                  {intl.formatMessage(messages.quickConnect)}
                </button>
              )}
            </form>
          )}
        </div>
      </div>

      {quickConnectOpen && (
        <Modal
          title={intl.formatMessage(messages.quickConnect)}
          subtitle={intl.formatMessage(messages.quickConnectSubtitle)}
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
            <p className="meta-text">{intl.formatMessage(messages.quickConnectStarting)}</p>
          )}
        </Modal>
      )}
    </div>
  )
}
