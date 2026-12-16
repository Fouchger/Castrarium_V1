import type { SearchResult, WatchlistItem, WatchlistPage } from '../api/types'
import { ResultsGrid } from '../components/ResultsGrid'
import { useApiGet } from '../hooks/useApiGet'

// ResultsGrid expects SearchResult's shape. A WatchlistItem has no posterPath/overview at all
// (internal/watchlist.Item carries just tmdbId/mediaType/title+status) -- cards render with
// ResultsGrid's existing poster-placeholder fallback, same as any other untracked/no-poster
// result. A real gap in what the backend returns, not something this mapping can fix.
function toSearchResult(item: WatchlistItem): SearchResult {
  return {
    id: item.tmdbId,
    mediaType: item.mediaType,
    title: item.mediaType === 'movie' ? item.title : undefined,
    name: item.mediaType === 'tv' ? item.title : undefined,
  }
}

/** Watchlist (#92): the signed-in user's synced Plex watchlist, reusing #89/#90's own
 * ResultsGrid/detail-link components rather than duplicating them (the issue's own dependency
 * note). A requester with no Plex token (a Jellyfin or local account) always gets an empty page,
 * by backend design (internal/watchlist's own doc comment, #48) -- shown here as the same empty
 * state as a Plex account with nothing on their watchlist. */
export function WatchlistPage() {
  const { loading, error, data } = useApiGet<WatchlistPage>('/watchlist')
  const results = (data?.results ?? []).map(toSearchResult)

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
