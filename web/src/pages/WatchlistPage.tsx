import { useEffect, useState } from 'react'
import { apiGet } from '../api/client'
import type { MovieDetail, SearchResult, TVShowDetail, WatchlistItem, WatchlistPage } from '../api/types'
import { ResultsGrid } from '../components/ResultsGrid'
import { useApiGet } from '../hooks/useApiGet'

// internal/watchlist.Item carries just tmdbId/mediaType/title+status -- no posterPath/overview,
// so a card's poster is backfilled per-item below (#171) from the same /movie/:id or /tv/:id
// endpoint MediaDetailPage already uses, rather than requiring a backend change.
function toSearchResult(item: WatchlistItem): SearchResult {
  return {
    id: item.tmdbId,
    mediaType: item.mediaType,
    title: item.mediaType === 'movie' ? item.title : undefined,
    name: item.mediaType === 'tv' ? item.title : undefined,
  }
}

function withPoster(result: SearchResult, detail: MovieDetail | TVShowDetail | null): SearchResult {
  if (!detail) {
    return result
  }
  return { ...result, posterPath: detail.posterPath, overview: detail.overview }
}

/** Watchlist (#92): the signed-in user's synced Plex watchlist, reusing #89/#90's own
 * ResultsGrid/detail-link components rather than duplicating them (the issue's own dependency
 * note). A requester with no Plex token (a Jellyfin or local account) always gets an empty page,
 * by backend design (internal/watchlist's own doc comment, #48) -- shown here as the same empty
 * state as a Plex account with nothing on their watchlist. */
export function WatchlistPage() {
  const { loading, error, data } = useApiGet<WatchlistPage>('/watchlist')
  const items = data?.results ?? []
  // Keyed by "movie-123"/"tv-456" so a failed or still-pending detail fetch for one item never
  // blocks another's poster, and a stale fetch from a previous items list can't clobber a newer
  // one's result.
  const [posters, setPosters] = useState<Record<string, MovieDetail | TVShowDetail | null>>({})

  useEffect(() => {
    let cancelled = false
    for (const item of items) {
      const key = `${item.mediaType}-${item.tmdbId}`
      if (key in posters) {
        continue
      }
      apiGet<MovieDetail | TVShowDetail>(`/${item.mediaType}/${item.tmdbId}`)
        .then((detail) => {
          if (!cancelled) {
            setPosters((prev) => ({ ...prev, [key]: detail }))
          }
        })
        .catch(() => {
          if (!cancelled) {
            setPosters((prev) => ({ ...prev, [key]: null }))
          }
        })
    }
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [items])

  const results = items.map((item) => withPoster(toSearchResult(item), posters[`${item.mediaType}-${item.tmdbId}`] ?? null))

  return (
    <div>
      <h1>Watchlist</h1>
      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {!loading && !error && results.length === 0 && (
        <p className="empty-state">Nothing on your watchlist yet.</p>
      )}
      {!loading && !error && results.length > 0 && <ResultsGrid results={results} />}
    </div>
  )
}
