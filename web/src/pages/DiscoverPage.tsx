import { Link } from 'react-router-dom'
import type { Genre, RequestsResult, RequestView, SearchResponse, SearchResult, WatchlistItem, WatchlistPage } from '../api/types'
import { useAuth } from '../auth/authCtx'
import { hasAnyPermission, PermissionRecentView } from '../auth/permissions'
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
  const { user } = useAuth()
  const canView = user !== null && hasAnyPermission(user.permissions, PermissionRecentView)
  const { loading, error, data } = useApiGet<SearchResponse>(canView ? '/discover/recently-added' : null)

  if (!canView) {
    return null
  }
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

// Same small mapping ProfilePage.tsx/WatchlistPage.tsx each already have -- duplicated here
// rather than shared, same reasoning as ProfilePage's own comment on this: a few lines, and
// these pages have no other reason to depend on each other.
function requestToSearchResult(req: RequestView): SearchResult {
  return req.media
}

function watchlistToSearchResult(item: WatchlistItem): SearchResult {
  return {
    id: item.tmdbId,
    mediaType: item.mediaType,
    title: item.mediaType === 'movie' ? item.title : undefined,
    name: item.mediaType === 'tv' ? item.title : undefined,
  }
}

/** Recent Requests (#123): GET /request already scopes itself to "every request" for an admin
 * (ManageRequests/PermissionAdmin) or "just this account's own" for anyone else -- so this row
 * is naturally a system-wide recent-activity feed for an admin and a personal one for everyone
 * else, with no extra backend work or privacy leak either way. */
function RecentRequestsRow() {
  // #161/#162/#163 changed GET /request's response to the paginated {pageInfo, results} shape --
  // take=10 asks the backend to do the limiting (and the actual sorting/filtering this row never
  // needed), rather than fetching everything and slicing client-side.
  const { loading, error, data } = useApiGet<RequestsResult>('/request?take=10')
  const results = (data?.results ?? []).map(requestToSearchResult)

  if (loading) {
    return (
      <section className="discover-row">
        <h2>Recent Requests</h2>
        <p className="empty-state">Loading…</p>
      </section>
    )
  }
  if (error) {
    return (
      <section className="discover-row">
        <h2>Recent Requests</h2>
        <p className="error-text">{error}</p>
      </section>
    )
  }
  if (results.length === 0) {
    return null
  }

  return (
    <section className="discover-row">
      <h2>Recent Requests</h2>
      <ResultsGrid results={results} variant="carousel" />
    </section>
  )
}

/** Your Watchlist (#123): the same GET /watchlist WatchlistPage.tsx's full page and ProfilePage's
 * own carousel already use, surfaced as a row on Discover too -- matching Seerr's own home page,
 * which doesn't make you leave it to see your watchlist. */
function WatchlistRow() {
  const { loading, error, data } = useApiGet<WatchlistPage>('/watchlist')
  const results = (data?.results ?? []).map(watchlistToSearchResult)

  if (loading) {
    return (
      <section className="discover-row">
        <h2>Your Watchlist</h2>
        <p className="empty-state">Loading…</p>
      </section>
    )
  }
  if (error) {
    return (
      <section className="discover-row">
        <h2>Your Watchlist</h2>
        <p className="error-text">{error}</p>
      </section>
    )
  }
  if (results.length === 0) {
    return null
  }

  return (
    <section className="discover-row">
      <h2>Your Watchlist</h2>
      <ResultsGrid results={results} variant="carousel" />
    </section>
  )
}

// Studios/Networks (#123): TMDB company/network ids, each verified directly against
// themoviedb.org (not guessed, not copied from any upstream project's own hardcoded list --
// these are plain TMDB catalog ids, the same kind of public fact a poster path or a genre id
// already is). Deliberately plain text tiles, the same treatment GenreTiles above already uses,
// rather than studio/network logo images -- sidesteps any question of a third-party logo's own
// usage terms entirely, while still closing the actual functional gap (browsing by studio/
// network from Discover). A short, representative set, not an exhaustive one; add more as
// needed, each individually verified the same way.
const STUDIOS: { id: number; name: string }[] = [
  { id: 2, name: 'Walt Disney Pictures' },
  { id: 3, name: 'Pixar' },
  { id: 420, name: 'Marvel Studios' },
  { id: 174, name: 'Warner Bros. Pictures' },
  { id: 33, name: 'Universal Pictures' },
  { id: 1, name: 'Lucasfilm' },
]

const NETWORKS: { id: number; name: string }[] = [
  { id: 213, name: 'Netflix' },
  { id: 49, name: 'HBO' },
  { id: 1024, name: 'Prime Video' },
  { id: 2552, name: 'Apple TV' },
  { id: 88, name: 'FX' },
]

function StudiosRow() {
  return (
    <section className="discover-row">
      <h2>Studios</h2>
      <div className="tile-row">
        {STUDIOS.map((studio, i) => (
          <Link
            key={studio.id}
            to={`/movies?company=${studio.id}&companyName=${encodeURIComponent(studio.name)}`}
            className={`tile tile-color-${i % 10}`}
          >
            {studio.name}
          </Link>
        ))}
      </div>
    </section>
  )
}

function NetworksRow() {
  return (
    <section className="discover-row">
      <h2>Networks</h2>
      <div className="tile-row">
        {NETWORKS.map((network, i) => (
          <Link
            key={network.id}
            to={`/series?network=${network.id}&networkName=${encodeURIComponent(network.name)}`}
            className={`tile tile-color-${i % 10}`}
          >
            {network.name}
          </Link>
        ))}
      </div>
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
      <RecentRequestsRow />
      <WatchlistRow />
      <StudiosRow />
      <GenreTiles title="Movie Genres" path="/discover/genres/movie" browseBase="/movies" />
      {ROWS.slice(3).map((row) => (
        <DiscoverRow key={row.path} {...row} />
      ))}
      <NetworksRow />
      <GenreTiles title="Series Genres" path="/discover/genres/tv" browseBase="/series" />
      {trending.data && <TMDBAttribution notice={trending.data.attribution} />}
    </div>
  )
}
