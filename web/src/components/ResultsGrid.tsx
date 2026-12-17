import { useState } from 'react'
import { Link } from 'react-router-dom'
import { apiPost, ApiError } from '../api/client'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import { MediaStatus, type SearchResult } from '../api/types'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionRequest, PermissionRequestMovie, PermissionRequestTV } from '../auth/permissions'
import { useMediaStatusBatch } from '../hooks/useMediaStatusBatch'

function resultTitle(result: SearchResult): string {
  return result.title || result.name || 'Untitled'
}

function resultYear(result: SearchResult): string {
  const date = result.releaseDate || result.firstAirDate
  return date ? date.slice(0, 4) : ''
}

// The frontend detail-page routes are /movies/:id and /series/:id (plural) -- deliberately not
// /movie/:id or /tv/:id, which are already the real backend API paths (#90).
function resultDetailPath(result: SearchResult): string {
  return result.mediaType === 'movie' ? `/movies/${result.id}` : `/series/${result.id}`
}

// Maps a tracked MediaStatus to the pill Seerr's own real cards show -- Unknown/Blocklisted/
// Deleted, and anything not tracked at all (status undefined), render no badge rather than a
// confusing one.
function statusBadge(status: MediaStatus | undefined): { label: string; className: string } | null {
  switch (status) {
    case MediaStatus.Available:
      return { label: 'Available', className: 'status-badge status-badge-available' }
    case MediaStatus.PartiallyAvailable:
      return { label: 'Partially Available', className: 'status-badge status-badge-partial' }
    case MediaStatus.Pending:
    case MediaStatus.Processing:
      return { label: 'Requested', className: 'status-badge status-badge-requested' }
    default:
      return null
  }
}

// Same "is there anything to request here" classification MediaDetailPage's own availability()
// uses -- Available/PartiallyAvailable/already-Pending-or-Processing/Blocklisted all have nothing
// to request (for different reasons: it's already there/in flight, or an admin disallowed it);
// untracked, Unknown, or previously Deleted is requestable. Kept as its own small helper here
// rather than importing MediaDetailPage's (that one returns a richer badge shape this card
// doesn't need, and this card's own statusBadge() above already covers the "show a badge" half).
function isRequestable(status: MediaStatus | undefined): boolean {
  switch (status) {
    case MediaStatus.Available:
    case MediaStatus.PartiallyAvailable:
    case MediaStatus.Pending:
    case MediaStatus.Processing:
    case MediaStatus.Blocklisted:
      return false
    default:
      return true
  }
}

/** The poster-card rendering shared by search, discover, browse, and (later) watchlist (#92) --
 * one place for the card markup so all four stay visually consistent. variant 'grid' (default)
 * wraps in a responsive wall of cards (search/browse pages); 'carousel' wraps in a horizontally
 * scrolling row (Seerr's own actual discover-home treatment -- verified against its live UI, not
 * guessed). Each card links to its detail page (#90); person results have no detail page yet
 * (no GET /person/{id} route), so they're filtered out below, same as before #90. */
export function ResultsGrid({
  results,
  variant = 'grid',
}: {
  results: SearchResult[]
  variant?: 'grid' | 'carousel'
}) {
  const { data: statusBatch } = useMediaStatusBatch(results)
  const { user } = useAuth()
  // Cards just requested in this session, so the button/badge flips to "Requested" immediately
  // without waiting on a status-batch refetch -- same reasoning as MediaDetailPage's own
  // justRequested state.
  const [justRequested, setJustRequested] = useState<Set<string>>(new Set())
  const [requestingKey, setRequestingKey] = useState<string | null>(null)
  const [requestError, setRequestError] = useState<string | null>(null)

  async function request(result: SearchResult, key: string) {
    setRequestingKey(key)
    setRequestError(null)
    try {
      await apiPost('/request', { mediaType: result.mediaType, tmdbId: result.id, allSeasons: result.mediaType === 'tv' })
      setJustRequested((prev) => new Set(prev).add(key))
    } catch (err) {
      setRequestError(err instanceof ApiError ? err.message : 'something went wrong requesting this')
    } finally {
      setRequestingKey(null)
    }
  }

  return (
    <div className={variant === 'carousel' ? 'carousel' : 'results-grid'}>
      {results
        .filter((r) => r.mediaType !== 'person')
        .map((result) => {
          const key = `${result.mediaType}-${result.id}`
          const status =
            result.mediaType === 'movie' ? statusBatch?.movie[result.id] : statusBatch?.tv[result.id]
          const requested = justRequested.has(key)
          const badge = requested ? { label: 'Requested', className: 'status-badge status-badge-requested' } : statusBadge(status)
          const canRequestThis =
            user !== null &&
            hasAnyPermission(user.permissions, PermissionRequest, result.mediaType === 'movie' ? PermissionRequestMovie : PermissionRequestTV)
          const showRequestButton = !requested && isRequestable(status) && canRequestThis

          return (
            <Link className="result-card" to={resultDetailPath(result)} key={key}>
              <div className="poster-frame">
                {result.posterPath ? (
                  <img className="poster" src={`${TMDB_POSTER_BASE}${result.posterPath}`} alt={resultTitle(result)} />
                ) : (
                  <div className="poster-placeholder">No poster</div>
                )}
                <span className="media-type-badge">{result.mediaType}</span>
                {badge && <span className={badge.className}>{badge.label}</span>}
                {showRequestButton && (
                  <button
                    className="poster-request-button"
                    type="button"
                    disabled={requestingKey === key}
                    onClick={(e) => {
                      e.preventDefault()
                      e.stopPropagation()
                      request(result, key)
                    }}
                  >
                    {requestingKey === key ? 'Requesting…' : '⬇ Request'}
                  </button>
                )}
              </div>
              <div className="result-info">
                <p className="result-title">{resultTitle(result)}</p>
                <p className="result-meta">
                  {result.mediaType}
                  {resultYear(result) ? ` · ${resultYear(result)}` : ''}
                </p>
              </div>
            </Link>
          )
        })}
      {requestError && <p className="error-text">{requestError}</p>}
    </div>
  )
}
