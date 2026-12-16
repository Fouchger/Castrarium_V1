import { MediaStatus, type SearchResult } from '../api/types'
import { useMediaStatusBatch } from '../hooks/useMediaStatusBatch'

// TMDB's own image CDN -- public, no API key needed for image delivery, just the configured
// base URL + size (w342 is a reasonable poster size for a grid of cards). Posters are served
// directly from TMDB's CDN, never proxied or re-hosted by Castrarium. Not exported: nothing
// outside this component needs these yet, and co-exporting plain values/functions alongside a
// component breaks Fast Refresh.
const TMDB_POSTER_BASE = 'https://image.tmdb.org/t/p/w342'

function resultTitle(result: SearchResult): string {
  return result.title || result.name || 'Untitled'
}

function resultYear(result: SearchResult): string {
  const date = result.releaseDate || result.firstAirDate
  return date ? date.slice(0, 4) : ''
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
 * guessed). No link yet: media detail pages (#90) don't exist yet, so there's nowhere to link to. */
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
            <div className="result-card" key={`${result.mediaType}-${result.id}`}>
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
            </div>
          )
        })}
    </div>
  )
}
