import { useEffect, useState, type FormEvent } from 'react'
import { apiDelete, apiGet, apiPost, ApiError } from '../api/client'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import type { BlocklistEntry, SearchResponse, SearchResult } from '../api/types'
import { useApiGet } from '../hooks/useApiGet'

function entryTitle(entry: BlocklistEntry): string {
  return entry.title || `TMDB #${entry.tmdbId}`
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
  const [entries, setEntries] = useState<BlocklistEntry[]>([])
  const [query, setQuery] = useState('')
  const [searchResults, setSearchResults] = useState<SearchResult[]>([])
  const [searching, setSearching] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)

  useEffect(() => {
    setEntries(data ?? [])
  }, [data])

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
          {entries.map((entry) => (
            <div className="request-row" key={entry.id}>
              <div className="request-info">
                <p className="request-title">{entryTitle(entry)}</p>
                <p className="meta-text">
                  {entry.mediaType === 'movie' ? 'Movie' : 'Series'} · blocked {new Date(entry.createdAt).toLocaleDateString()}
                </p>
              </div>
              <button className="btn btn-danger" onClick={() => unblock(entry)}>
                Unblock
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
