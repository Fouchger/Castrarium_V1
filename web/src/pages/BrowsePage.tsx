import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import type { SearchResponse } from '../api/types'
import { ResultsGrid } from '../components/ResultsGrid'
import { TMDBAttribution } from '../components/TMDBAttribution'
import { useApiGet } from '../hooks/useApiGet'

const SORT_OPTIONS = [
  { value: 'popularity.desc', label: 'Popularity Descending' },
  { value: 'popularity.asc', label: 'Popularity Ascending' },
  { value: 'vote_average.desc', label: 'Rating Descending' },
  { value: 'vote_average.asc', label: 'Rating Ascending' },
]

/** The dedicated full-page grid for /movies and /series (#89) -- matching Seerr's own real
 * "Movies"/"Series" pages (a sort control + a full grid, not a carousel), verified against its
 * live UI. Shared by both routes, parameterized by mediaType, since the only real difference is
 * which discover endpoint it hits. */
export function BrowsePage({ mediaType }: { mediaType: 'movie' | 'tv' }) {
  const [params] = useSearchParams()
  const genre = params.get('genre')
  const genreName = params.get('genreName')
  // company (movies) / network (series) back the Studios/Networks rows on Discover (#123) --
  // same "/movies or /series, pre-filtered" pattern as genre above.
  const company = params.get('company')
  const network = params.get('network')
  // keyword (#124) applies to both movies and series, unlike company/network above, which are
  // each only meaningful for one media type.
  const keyword = params.get('keyword')
  const filterName = params.get('companyName') ?? params.get('networkName') ?? params.get('keywordName')
  const [sortBy, setSortBy] = useState(SORT_OPTIONS[0].value)

  const endpoint = mediaType === 'movie' ? '/discover/movies' : '/discover/tv'
  const query = new URLSearchParams({ sortBy })
  if (genre) {
    query.set('genre', genre)
  }
  if (mediaType === 'movie' && company) {
    query.set('company', company)
  }
  if (mediaType === 'tv' && network) {
    query.set('network', network)
  }
  if (keyword) {
    query.set('keyword', keyword)
  }
  const { loading, error, data } = useApiGet<SearchResponse>(`${endpoint}?${query.toString()}`)

  const filterLabel = genreName ?? filterName
  const heading = filterLabel ? `${filterLabel} ${mediaType === 'movie' ? 'Movies' : 'Series'}` : mediaType === 'movie' ? 'Movies' : 'Series'

  return (
    <div>
      <div className="browse-header">
        <h1>{heading}</h1>
        <select className="text-input" value={sortBy} onChange={(e) => setSortBy(e.target.value)}>
          {SORT_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      </div>

      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {!loading && !error && data && data.results.length === 0 && (
        <p className="empty-state">Nothing found.</p>
      )}
      {!loading && !error && data && data.results.length > 0 && (
        <>
          <ResultsGrid results={data.results} />
          <TMDBAttribution notice={data.attribution} />
        </>
      )}
    </div>
  )
}
