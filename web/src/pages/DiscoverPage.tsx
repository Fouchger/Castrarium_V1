import { useEffect, useState } from 'react'
import { ApiError, apiGet } from '../api/client'
import type { Genre, SearchResponse } from '../api/types'
import { ResultsGrid } from '../components/ResultsGrid'
import { TMDBAttribution } from '../components/TMDBAttribution'

interface Section {
  title: string
  path: string
}

const SECTIONS: Section[] = [
  { title: 'Trending', path: '/discover/trending' },
  { title: 'Popular Movies', path: '/discover/movies' },
  { title: 'Popular TV Shows', path: '/discover/tv' },
  { title: 'Upcoming Movies', path: '/discover/movies/upcoming' },
  { title: 'Upcoming TV Shows', path: '/discover/tv/upcoming' },
]

type LoadState<T> = { loading: boolean; error: string | null; data: T | null }

// path === null skips the fetch entirely (e.g. no genre picked yet) -- stays in the idle
// {loading: false, data: null} shape rather than firing a request against an empty path.
function useApiGet<T>(path: string | null): LoadState<T> {
  const [state, setState] = useState<LoadState<T>>({ loading: path !== null, error: null, data: null })

  useEffect(() => {
    if (path === null) {
      setState({ loading: false, error: null, data: null })
      return
    }
    let cancelled = false
    setState({ loading: true, error: null, data: null })
    apiGet<T>(path)
      .then((data) => {
        if (!cancelled) setState({ loading: false, error: null, data })
      })
      .catch((err) => {
        if (!cancelled) {
          setState({
            loading: false,
            error: err instanceof ApiError ? err.message : 'something went wrong loading this',
            data: null,
          })
        }
      })
    return () => {
      cancelled = true
    }
  }, [path])

  return state
}

function DiscoverSection({ title, path }: Section) {
  const { loading, error, data } = useApiGet<SearchResponse>(path)

  if (loading) {
    return (
      <section className="discover-section">
        <h2>{title}</h2>
        <p className="empty-state">Loading…</p>
      </section>
    )
  }
  if (error) {
    return (
      <section className="discover-section">
        <h2>{title}</h2>
        <p className="error-text">{error}</p>
      </section>
    )
  }
  if (!data || data.results.length === 0) {
    return null
  }

  return (
    <section className="discover-section">
      <h2>{title}</h2>
      <ResultsGrid results={data.results} />
    </section>
  )
}

function GenreBrowser() {
  const movieGenres = useApiGet<Genre[]>('/discover/genres/movie')
  const tvGenres = useApiGet<Genre[]>('/discover/genres/tv')
  const [selected, setSelected] = useState<{ type: 'movie' | 'tv'; id: number; name: string } | null>(null)
  const browsed = useApiGet<SearchResponse>(
    selected ? `/discover/${selected.type === 'movie' ? 'movies' : 'tv'}?genre=${selected.id}` : null,
  )

  return (
    <section className="discover-section">
      <h2>Browse by genre</h2>
      {(movieGenres.error || tvGenres.error) && (
        <p className="error-text">{movieGenres.error || tvGenres.error}</p>
      )}
      <div className="genre-pickers">
        <label>
          Movies
          <select
            className="text-input"
            value={selected?.type === 'movie' ? selected.id : ''}
            onChange={(e) => {
              const id = Number(e.target.value)
              const genre = movieGenres.data?.find((g) => g.id === id)
              setSelected(genre ? { type: 'movie', id: genre.id, name: genre.name } : null)
            }}
          >
            <option value="">Choose a genre…</option>
            {movieGenres.data?.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          TV Shows
          <select
            className="text-input"
            value={selected?.type === 'tv' ? selected.id : ''}
            onChange={(e) => {
              const id = Number(e.target.value)
              const genre = tvGenres.data?.find((g) => g.id === id)
              setSelected(genre ? { type: 'tv', id: genre.id, name: genre.name } : null)
            }}
          >
            <option value="">Choose a genre…</option>
            {tvGenres.data?.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </label>
      </div>

      {selected && browsed.loading && <p className="empty-state">Loading {selected.name}…</p>}
      {selected && browsed.error && <p className="error-text">{browsed.error}</p>}
      {selected && browsed.data && (
        <>
          <h3>{selected.name}</h3>
          {browsed.data.results.length === 0 ? (
            <p className="empty-state">Nothing found for {selected.name}.</p>
          ) : (
            <ResultsGrid results={browsed.data.results} />
          )}
        </>
      )}
    </section>
  )
}

export function DiscoverPage() {
  // Every discover/trending/upcoming response carries the same required TMDB attribution notice
  // search does (internal/metadata's SearchResponse.Attribution is set on every response path) --
  // shown once at the bottom of the page, not duplicated per section.
  const trending = useApiGet<SearchResponse>(SECTIONS[0].path)

  return (
    <div className="discover-page">
      {SECTIONS.map((section) => (
        <DiscoverSection key={section.path} {...section} />
      ))}
      <GenreBrowser />
      {trending.data && <TMDBAttribution notice={trending.data.attribution} />}
    </div>
  )
}
