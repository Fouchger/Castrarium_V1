import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, apiGet } from '../api/client'
import type { SearchResponse, SearchResult } from '../api/types'
import { ResultsGrid } from '../components/ResultsGrid'
import { TMDBAttribution } from '../components/TMDBAttribution'

// Release-date and title sort keys differ between TMDB's /discover/movie and /discover/tv (the
// latter uses first_air_date/name, not release_date/title) -- #158, confirmed against the live
// API for both media types before adding these.
function sortOptions(mediaType: 'movie' | 'tv') {
  const dateKey = mediaType === 'movie' ? 'primary_release_date' : 'first_air_date'
  const titleKey = mediaType === 'movie' ? 'title' : 'name'
  return [
    { value: 'popularity.desc', label: 'Popularity Descending' },
    { value: 'popularity.asc', label: 'Popularity Ascending' },
    { value: `${dateKey}.desc`, label: 'Release Date Descending' },
    { value: `${dateKey}.asc`, label: 'Release Date Ascending' },
    { value: 'vote_average.desc', label: 'Rating Descending' },
    { value: 'vote_average.asc', label: 'Rating Ascending' },
    { value: `${titleKey}.asc`, label: 'Title (A-Z) Ascending' },
    { value: `${titleKey}.desc`, label: 'Title (Z-A) Descending' },
  ]
}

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
  const options = sortOptions(mediaType)
  const [sortBy, setSortBy] = useState(options[0].value)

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
  // #159: Seerr infinite-scrolls Browse well past TMDB's first page of 20 -- this page used to
  // never send `page` at all. Base query string (everything but `page` itself) identifies when
  // the active filters/sort changed vs. just advancing to the next page, same distinction
  // useApiGet's own trackedPath makes for a single fetch.
  const baseQuery = `${endpoint}?${query.toString()}`
  const [page, setPage] = useState(1)
  const [results, setResults] = useState<SearchResult[]>([])
  const [totalPages, setTotalPages] = useState(1)
  const [attribution, setAttribution] = useState('')
  const [error, setError] = useState<string | null>(null)
  // `settledKey` is the last `${baseQuery}&page=${page}` the effect below actually finished
  // fetching (success or error) -- comparing it against the CURRENT target, during render, is
  // how `loading` is derived, same "trackedPath" idiom useApiGet.ts already uses, rather than a
  // separate loading flag set synchronously inside the effect (which just triggers an extra,
  // unnecessary render).
  const targetKey = `${baseQuery}&page=${page}`
  const [settledKey, setSettledKey] = useState<string | null>(null)
  const loading = targetKey !== settledKey
  // A filter/sort change must drop whatever Browse had accumulated and start over at page 1 --
  // derived during render (not an effect) so it lands in the same tick as the dependent fetch
  // below picks up the new targetKey.
  const [trackedQuery, setTrackedQuery] = useState(baseQuery)
  if (baseQuery !== trackedQuery) {
    setTrackedQuery(baseQuery)
    setPage(1)
    setResults([])
    setError(null)
  }

  useEffect(() => {
    let cancelled = false
    apiGet<SearchResponse>(targetKey)
      .then((data) => {
        if (cancelled) return
        setResults((prev) => (page === 1 ? data.results : [...prev, ...data.results]))
        setTotalPages(data.totalPages)
        setAttribution(data.attribution)
        setError(null)
        setSettledKey(targetKey)
      })
      .catch((err) => {
        if (cancelled) return
        setError(err instanceof ApiError ? err.message : 'something went wrong loading this')
        setSettledKey(targetKey)
      })
    return () => {
      cancelled = true
    }
    // page is covered by targetKey (it's part of the string); listing only targetKey keeps this
    // from re-running on a `page` set that doesn't actually change targetKey (it always does).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [targetKey])

  const initialLoading = loading && page === 1
  const loadingMore = loading && page > 1
  const canLoadMore = page < totalPages
  const sentinelRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = sentinelRef.current
    if (!el || !canLoadMore) {
      return
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && !loading) {
          setPage((p) => p + 1)
        }
      },
      { rootMargin: '600px' },
    )
    observer.observe(el)
    return () => observer.disconnect()
  }, [canLoadMore, loading])

  const filterLabel = genreName ?? filterName
  const heading = filterLabel ? `${filterLabel} ${mediaType === 'movie' ? 'Movies' : 'Series'}` : mediaType === 'movie' ? 'Movies' : 'Series'

  return (
    <div>
      <div className="browse-header">
        <h1>{heading}</h1>
        <select className="text-input" value={sortBy} onChange={(e) => setSortBy(e.target.value)}>
          {options.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      </div>

      {initialLoading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {!initialLoading && !error && results.length === 0 && <p className="empty-state">Nothing found.</p>}
      {!initialLoading && !error && results.length > 0 && (
        <>
          <ResultsGrid results={results} />
          {canLoadMore && (
            <div ref={sentinelRef} className="browse-load-more-sentinel">
              {loadingMore && <p className="empty-state">Loading more…</p>}
            </div>
          )}
          <TMDBAttribution notice={attribution} />
        </>
      )}
    </div>
  )
}
