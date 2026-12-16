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
      <ResultsGrid results={response.results} />
      <TMDBAttribution notice={response.attribution} />
    </div>
  )
}
