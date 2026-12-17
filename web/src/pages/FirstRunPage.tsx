import { useEffect, useState } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { apiGet, apiPost } from '../api/client'
import { useAuth } from '../auth/authCtx'
import type { FirstRunStatus } from '../api/types'

/** #201: application-wide first-run setup wizard, shown once after an admin's first login on a
 * fresh instance. Deliberately not a form that configures anything itself -- each step links out
 * to the existing settings page that already owns that configuration (Media Server Connection ->
 * the Services settings tab), and this page just tracks/reflects live completion plus the one
 * "I'm done with this" action (Finish/Skip, both just mark the wizard itself complete). See
 * internal/firstrun's own doc comment for why a metadata-provider step isn't one of the steps
 * here -- install.sh and docker-compose.yml already make that impossible to skip at deploy time,
 * unlike Media Server Connection, which genuinely is left to this wizard. */
export function FirstRunPage() {
  const { user } = useAuth()
  const [status, setStatus] = useState<FirstRunStatus | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [finishing, setFinishing] = useState(false)
  const [finishError, setFinishError] = useState<string | null>(null)

  async function refresh() {
    try {
      setStatus(await apiGet<FirstRunStatus>('/firstrun/status'))
    } catch {
      setLoadError('Could not load setup status.')
    }
  }

  // A small, deliberate duplicate of refresh() above rather than calling it from here -- refresh
  // is also passed to FirstRunStepRow as an event handler (a step completing re-checks status),
  // and inlining the mount-time fetch keeps its actual async work (the only thing that matters
  // to the lint rule this silences) directly inside the effect rather than one call removed.
  useEffect(() => {
    let cancelled = false
    apiGet<FirstRunStatus>('/firstrun/status')
      .then((s) => {
        if (!cancelled) setStatus(s)
      })
      .catch(() => {
        if (!cancelled) setLoadError('Could not load setup status.')
      })
    return () => {
      cancelled = true
    }
  }, [])

  if (!user) {
    return <Navigate to="/login" replace />
  }

  async function finish() {
    setFinishing(true)
    setFinishError(null)
    try {
      await apiPost('/firstrun/complete')
      window.location.href = '/'
    } catch {
      setFinishError('Something went wrong -- please try again.')
      setFinishing(false)
    }
  }

  return (
    <div className="firstrun-page">
      <div className="login-logo">
        <img src="/favicon.svg" alt="" width={40} height={40} />
      </div>
      <h1>Welcome to Castrarium</h1>
      <p className="meta-text" style={{ textAlign: 'center', marginTop: 0 }}>
        A couple of things worth setting up before you get started. You can skip this and come
        back to it later from Settings.
      </p>

      {!status && !loadError && <p className="empty-state">Loading…</p>}
      {loadError && <p className="error-text">{loadError}</p>}

      {status && (
        <div className="firstrun-steps">
          {status.steps.length === 0 ? (
            <p className="empty-state">Nothing left to set up.</p>
          ) : (
            status.steps.map((step) => <FirstRunStepRow key={step.id} step={step} onRefresh={refresh} />)
          )}
        </div>
      )}

      {finishError && <p className="error-text">{finishError}</p>}

      <div className="firstrun-actions">
        <button className="btn" type="button" onClick={finish} disabled={finishing}>
          Skip Setup
        </button>
        <button className="btn btn-primary" type="button" onClick={finish} disabled={finishing}>
          {finishing ? 'Finishing…' : 'Finish'}
        </button>
      </div>
    </div>
  )
}

function FirstRunStepRow({ step, onRefresh }: { step: { id: string; title: string; description: string; completed: boolean }; onRefresh: () => void }) {
  return (
    <div className="firstrun-step">
      <div className="firstrun-step-status">
        {step.completed ? (
          <span className="status-pill status-pill-available">Done</span>
        ) : (
          <span className="genre-chip">Not done</span>
        )}
      </div>
      <div className="firstrun-step-body">
        <div className="firstrun-step-title">{step.title}</div>
        <p className="meta-text">{step.description}</p>
        {!step.completed && (
          <div className="firstrun-step-actions">
            {step.id === 'media-server' && (
              <Link className="btn" to="/admin/settings">
                Go to Settings
              </Link>
            )}
            <button className="btn" type="button" onClick={onRefresh}>
              Check again
            </button>
          </div>
        )}
      </div>
    </div>
  )
}
