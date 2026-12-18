import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, apiGet } from '../api/client'
import type { SearchResponse } from '../api/types'
import { TMDBAttribution } from '../components/TMDBAttribution'
import { ResultsGrid } from '../components/ResultsGrid'

export function SearchPage() {
  const [params] = useSearchParams()
  const query = params.get('query') ?? ''
  const [response, setResponse] = useState<SearchResponse | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(query !== '')
  // Resetting to the "about to search" state happens during render when query changes, not at
  // the top of the effect below -- the effect is left to do only the actual async search.
  const [trackedQuery, setTrackedQuery] = useState(query)
  if (query !== trackedQuery) {
    setTrackedQuery(query)
    setResponse(null)
    setError(null)
    setLoading(query !== '')
  }

  useEffect(() => {
    if (!query) {
      return
    }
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
      <ResultsGrid results={response.results} />
      <TMDBAttribution notice={response.attribution} />
    </div>
  )
}
