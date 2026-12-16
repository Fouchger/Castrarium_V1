import { Link } from 'react-router-dom'
import type { Genre, SearchResponse } from '../api/types'
import { ResultsGrid } from '../components/ResultsGrid'
import { TMDBAttribution } from '../components/TMDBAttribution'
import { useApiGet } from '../hooks/useApiGet'

interface Row {
  title: string
  path: string
}

const ROWS: Row[] = [
  { title: 'Trending', path: '/discover/trending' },
  { title: 'Popular Movies', path: '/discover/movies' },
  { title: 'Popular TV Shows', path: '/discover/tv' },
  { title: 'Upcoming Movies', path: '/discover/movies/upcoming' },
  { title: 'Upcoming TV Shows', path: '/discover/tv/upcoming' },
]

function DiscoverRow({ title, path }: Row) {
  const { loading, error, data } = useApiGet<SearchResponse>(path)

  if (loading) {
    return (
      <section className="discover-row">
        <h2>{title}</h2>
        <p className="empty-state">Loading…</p>
      </section>
    )
  }
  if (error) {
    return (
      <section className="discover-row">
        <h2>{title}</h2>
        <p className="error-text">{error}</p>
      </section>
    )
  }
  if (!data || data.results.length === 0) {
    return null
  }

  return (
    <section className="discover-row">
      <h2>{title}</h2>
      <ResultsGrid results={data.results} variant="carousel" />
    </section>
  )
}

/** A row of colored, clickable genre tiles -- matching Seerr's own real discover-home treatment
 * (verified against its live UI). Each tile links to the matching full browse page (#89),
 * filtered to that genre. */
function GenreTiles({ title, path, browseBase }: { title: string; path: string; browseBase: '/movies' | '/series' }) {
  const { loading, error, data } = useApiGet<Genre[]>(path)

  if (loading) {
    return (
      <section className="discover-row">
        <h2>{title}</h2>
        <p className="empty-state">Loading…</p>
      </section>
    )
  }
  if (error) {
    return (
      <section className="discover-row">
        <h2>{title}</h2>
        <p className="error-text">{error}</p>
      </section>
    )
  }
  if (!data || data.length === 0) {
    return null
  }

  return (
    <section className="discover-row">
      <h2>{title}</h2>
      <div className="tile-row">
        {data.map((genre, i) => (
          <Link
            key={genre.id}
            to={`${browseBase}?genre=${genre.id}&genreName=${encodeURIComponent(genre.name)}`}
            className={`tile tile-color-${i % 10}`}
          >
            {genre.name}
          </Link>
        ))}
      </div>
    </section>
  )
}

/** Recently Added (#123): items added to the configured Plex server's libraries recently --
 * empty (not an error) when no Plex server is configured, same as every other row here that can
 * legitimately have nothing to show. */
function RecentlyAddedRow() {
  const { loading, error, data } = useApiGet<SearchResponse>('/discover/recently-added')

  if (loading) {
    return (
      <section className="discover-row">
        <h2>Recently Added</h2>
        <p className="empty-state">Loading…</p>
      </section>
    )
  }
  if (error) {
    return (
      <section className="discover-row">
        <h2>Recently Added</h2>
        <p className="error-text">{error}</p>
      </section>
    )
  }
  if (!data || data.results.length === 0) {
    return null
  }

  return (
    <section className="discover-row">
      <h2>Recently Added</h2>
      <ResultsGrid results={data.results} variant="carousel" />
    </section>
  )
}

export function DiscoverPage() {
  // Every discover/trending/upcoming response carries the same required TMDB attribution notice
  // search does (internal/metadata's SearchResponse.Attribution is set on every response path) --
  // shown once at the bottom of the page, not duplicated per row.
  const trending = useApiGet<SearchResponse>(ROWS[0].path)

  return (
    <div className="discover-page">
      <RecentlyAddedRow />
      {ROWS.slice(0, 3).map((row) => (
        <DiscoverRow key={row.path} {...row} />
      ))}
      <GenreTiles title="Movie Genres" path="/discover/genres/movie" browseBase="/movies" />
      {ROWS.slice(3).map((row) => (
        <DiscoverRow key={row.path} {...row} />
      ))}
      <GenreTiles title="Series Genres" path="/discover/genres/tv" browseBase="/series" />
      {trending.data && <TMDBAttribution notice={trending.data.attribution} />}
    </div>
  )
}
