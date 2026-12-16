import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { apiPost, ApiError } from '../api/client'

/** Forgot-password request (#96): POST /auth/reset-password, which always responds success
 * whether or not the email matched an account (internal/api/password_reset.go's own doc comment)
 * -- this page shows the same generic message either way, matching that deliberate behavior. */
export function ForgotPasswordPage() {
  const [email, setEmail] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [submitted, setSubmitted] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      await apiPost('/auth/reset-password', { email })
      setSubmitted(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="login-page">
      <div className="login-logo">
        <img src="/castrarium-logo.svg" alt="Castrarium" height={28} />
      </div>
      <h1>Reset your password</h1>
      {submitted ? (
        <p className="setup-hint">If that email has an account, a password reset link has been sent to it.</p>
      ) : (
        <form className="login-form" onSubmit={submit}>
          <input
            className="text-input"
            type="email"
            placeholder="Email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
          {error && <p className="error-text">{error}</p>}
          <button className="btn btn-primary" type="submit" disabled={submitting}>
            {submitting ? 'Sending…' : 'Send reset link'}
          </button>
        </form>
      )}
      <p className="meta-text">
        <Link to="/login">Back to sign in</Link>
      </p>
    </div>
  )
}
