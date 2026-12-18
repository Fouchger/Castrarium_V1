import { useEffect, useState, type FormEvent } from 'react'
import { apiDelete, apiGet, apiPost, ApiError } from '../api/client'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import type { BlocklistEntry, MovieDetail, SearchResponse, SearchResult, TVShowDetail, User, UsersResult } from '../api/types'
import { useApiGet } from '../hooks/useApiGet'

function entryTitle(entry: BlocklistEntry): string {
  return entry.title || `TMDB #${entry.tmdbId}`
}

function displayName(u: User): string {
  return u.username || u.email
}

function resultTitle(result: SearchResult): string {
  return result.title || result.name || 'Untitled'
}

/** Admin blocklist management (#94): search a title (reusing GET /search, #19) and block it, or
 * unblock an already-blocklisted one. internal/db.BlocklistEntry carries whatever title the
 * blocking admin's client supplied at block time -- no server-side TMDB re-enrichment on list, so
 * a poster only shows for entries blocked from a search result in this same session. */
export function BlocklistPage() {
  const { loading, error, data } = useApiGet<BlocklistEntry[]>('/blocklist')
  // #166 changed GET /user's response to the paginated {pageInfo, results} shape; no `take`
  // here, so the backend still returns every matching row unbounded (take=0 means no limit).
  const usersState = useApiGet<UsersResult>('/user')
  const [entries, setEntries] = useState<BlocklistEntry[]>([])
  const [query, setQuery] = useState('')
  const [searchResults, setSearchResults] = useState<SearchResult[]>([])
  const [searching, setSearching] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  // Each entry already carries blockedById (internal/db.BlocklistEntry, populated server-side) --
  // resolved to a display name via the same admin-only GET /user this page already has access to
  // (#173). Keyed by id -> User rather than id -> name so a user that hasn't loaded yet just
  // shows nothing instead of "undefined".
  const usersByID = new Map((usersState.data?.results ?? []).map((u) => [u.id, u]))
  // Each entry carries tmdbId+mediaType but no poster/backdrop -- backfilled with the same
  // per-item TMDB detail fetch #171 (Watchlist posters) already established.
  const [posters, setPosters] = useState<Record<string, MovieDetail | TVShowDetail | null>>({})

  // entries starts as a copy of the fetched data, then gets optimistically mutated locally
  // (block/unblock below) -- re-synced from render, not an effect, whenever the fetch actually
  // produces a new value.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setEntries(data ?? [])
  }

  useEffect(() => {
    let cancelled = false
    for (const entry of entries) {
      const key = `${entry.mediaType}-${entry.tmdbId}`
      if (key in posters) {
        continue
      }
      apiGet<MovieDetail | TVShowDetail>(`/${entry.mediaType}/${entry.tmdbId}`)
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
  }, [entries])

  async function runSearch(e: FormEvent) {
    e.preventDefault()
    if (!query.trim()) {
      return
    }
    setSearching(true)
    setActionError(null)
    try {
      const resp = await apiGet<SearchResponse>(`/search?query=${encodeURIComponent(query.trim())}`)
      setSearchResults(resp.results.filter((r) => r.mediaType !== 'person'))
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong searching')
    } finally {
      setSearching(false)
    }
  }

  async function block(result: SearchResult) {
    setActionError(null)
    try {
      const entry = await apiPost<BlocklistEntry>('/blocklist', {
        tmdbId: result.id,
        mediaType: result.mediaType,
        title: resultTitle(result),
      })
      setEntries((prev) => [entry, ...prev])
      setSearchResults((prev) => prev.filter((r) => !(r.id === result.id && r.mediaType === result.mediaType)))
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong blocking this title')
    }
  }

  async function unblock(entry: BlocklistEntry) {
    setActionError(null)
    try {
      await apiDelete(`/blocklist/${entry.tmdbId}?mediaType=${entry.mediaType}`)
      setEntries((prev) => prev.filter((e) => e.id !== entry.id))
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong unblocking this title')
    }
  }

  return (
    <div>
      <h1>Blocklist</h1>
      <form className="comment-form" onSubmit={runSearch}>
        <input
          className="text-input"
          placeholder="Search a title to block"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <button className="btn btn-primary" type="submit" disabled={searching}>
          {searching ? 'Searching…' : 'Search'}
        </button>
      </form>
      {actionError && <p className="error-text">{actionError}</p>}

      {searchResults.length > 0 && (
        <section className="discover-row">
          <h2>Search Results</h2>
          <div className="request-list">
            {searchResults.map((r) => (
              <div className="request-row" key={`${r.mediaType}-${r.id}`}>
                {r.posterPath ? (
                  <img className="request-poster" src={`${TMDB_POSTER_BASE}${r.posterPath}`} alt={resultTitle(r)} />
                ) : (
                  <div className="request-poster request-poster-placeholder">No poster</div>
                )}
                <div className="request-info">
                  <p className="request-title">{resultTitle(r)}</p>
                  <p className="meta-text">{r.mediaType === 'movie' ? 'Movie' : 'Series'}</p>
                </div>
                <button className="btn btn-danger" onClick={() => block(r)}>
                  Block
                </button>
              </div>
            ))}
          </div>
        </section>
      )}

      <h2>Blocklisted Titles</h2>
      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {!loading && !error && entries.length === 0 && <p className="empty-state">No blocklisted titles.</p>}
      {!loading && !error && entries.length > 0 && (
        <div className="request-list">
          {entries.map((entry) => {
            const poster = posters[`${entry.mediaType}-${entry.tmdbId}`]
            const blockedBy = usersByID.get(entry.blockedById)
            return (
              <div className="request-row" key={entry.id}>
                {poster?.posterPath ? (
                  <img className="request-poster" src={`${TMDB_POSTER_BASE}${poster.posterPath}`} alt={entryTitle(entry)} />
                ) : (
                  <div className="request-poster request-poster-placeholder">No poster</div>
                )}
                <div className="request-info">
                  <p className="request-title">{entryTitle(entry)}</p>
                  <p className="meta-text">
                    {entry.mediaType === 'movie' ? 'Movie' : 'Series'} · blocked {new Date(entry.createdAt).toLocaleDateString()}
                    {blockedBy && ` by ${displayName(blockedBy)}`}
                  </p>
                </div>
                <button className="btn btn-danger" onClick={() => unblock(entry)}>
                  Unblock
                </button>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
