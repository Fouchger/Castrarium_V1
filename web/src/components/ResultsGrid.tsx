import { Link } from 'react-router-dom'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import { MediaStatus, type SearchResult } from '../api/types'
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

  return (
    <div className={variant === 'carousel' ? 'carousel' : 'results-grid'}>
      {results
        .filter((r) => r.mediaType !== 'person')
        .map((result) => {
          const status =
            result.mediaType === 'movie' ? statusBatch?.movie[result.id] : statusBatch?.tv[result.id]
          const badge = statusBadge(status)

          return (
            <Link className="result-card" to={resultDetailPath(result)} key={`${result.mediaType}-${result.id}`}>
              <div className="poster-frame">
                {result.posterPath ? (
                  <img className="poster" src={`${TMDB_POSTER_BASE}${result.posterPath}`} alt={resultTitle(result)} />
                ) : (
                  <div className="poster-placeholder">No poster</div>
                )}
                <span className="media-type-badge">{result.mediaType}</span>
                {badge && <span className={badge.className}>{badge.label}</span>}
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
    </div>
  )
}
