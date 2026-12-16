import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { apiPost, ApiError } from '../api/client'

/** Password reset completion (#96): POST /auth/reset-password/{token}. */
export function ResetPasswordPage() {
  const { token } = useParams<{ token: string }>()
  const navigate = useNavigate()
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (password !== confirmPassword) {
      setError("passwords don't match")
      return
    }
    setSubmitting(true)
    try {
      await apiPost(`/auth/reset-password/${token}`, { password })
      navigate('/login')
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
      <h1>Choose a new password</h1>
      <form className="login-form" onSubmit={submit}>
        <input
          className="text-input"
          type="password"
          placeholder="New password"
          autoComplete="new-password"
          minLength={8}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
        />
        <input
          className="text-input"
          type="password"
          placeholder="Confirm new password"
          autoComplete="new-password"
          minLength={8}
          value={confirmPassword}
          onChange={(e) => setConfirmPassword(e.target.value)}
          required
        />
        {error && <p className="error-text">{error}</p>}
        <button className="btn btn-primary" type="submit" disabled={submitting}>
          {submitting ? 'Saving…' : 'Set new password'}
        </button>
      </form>
      <p className="meta-text">
        <Link to="/login">Back to sign in</Link>
      </p>
    </div>
  )
}
