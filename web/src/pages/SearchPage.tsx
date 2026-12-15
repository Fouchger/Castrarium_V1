import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, apiGet } from '../api/client'
import type { SearchResponse, SearchResult } from '../api/types'
import { TMDBAttribution } from '../components/TMDBAttribution'

// TMDB's own image CDN -- public, no API key needed for image delivery, just the configured
// base URL + size (w342 is a reasonable poster size for a grid of cards). Posters are served
// directly from TMDB's CDN, never proxied or re-hosted by Castrarium.
const TMDB_POSTER_BASE = 'https://image.tmdb.org/t/p/w342'

function resultTitle(result: SearchResult): string {
  return result.title || result.name || 'Untitled'
}

function resultYear(result: SearchResult): string {
  const date = result.releaseDate || result.firstAirDate
  return date ? date.slice(0, 4) : ''
}

export function SearchPage() {
  const [params] = useSearchParams()
  const query = params.get('query') ?? ''
  const [response, setResponse] = useState<SearchResponse | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!query) {
      return
    }
    setLoading(true)
    setError(null)
    apiGet<SearchResponse>(`/search?query=${encodeURIComponent(query)}`)
      .then(setResponse)
      .catch((err) => setError(err instanceof ApiError ? err.message : 'something went wrong searching'))
      .finally(() => setLoading(false))
  }, [query])

  if (!query) {
    return <p className="empty-state">Search for a movie or TV show to get started.</p>
  }
  if (loading) {
    return <p className="empty-state">Searching…</p>
  }
  if (error) {
    return <p className="error-text">{error}</p>
  }
  if (!response || response.results.length === 0) {
    return <p className="empty-state">No results for "{query}".</p>
  }

  return (
    <div>
      <div className="results-grid">
        {response.results
          .filter((r) => r.mediaType !== 'person')
          .map((result) => (
            <div className="result-card" key={`${result.mediaType}-${result.id}`}>
              {result.posterPath ? (
                <img className="poster" src={`${TMDB_POSTER_BASE}${result.posterPath}`} alt={resultTitle(result)} />
              ) : (
                <div className="poster-placeholder">No poster</div>
              )}
              <div className="result-info">
                <p className="result-title">{resultTitle(result)}</p>
                <p className="result-meta">
                  {result.mediaType}
                  {resultYear(result) ? ` · ${resultYear(result)}` : ''}
                </p>
              </div>
            </div>
          ))}
      </div>
      <TMDBAttribution notice={response.attribution} />
    </div>
  )
}
