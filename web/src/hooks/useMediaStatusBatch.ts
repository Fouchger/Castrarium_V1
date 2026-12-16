import { useMemo } from 'react'
import type { MediaStatusBatchResponse, SearchResult } from '../api/types'
import { useApiGet } from './useApiGet'

/** Bulk-fetches the tracked status of every movie/tv id in results in a single request, so a
 * whole page of poster cards (#89) can show an availability badge without one request per card.
 * Person results are never included -- they have no Media record to look up. */
export function useMediaStatusBatch(results: SearchResult[]) {
  const path = useMemo(() => {
    const movieIDs = uniqueIDs(results, 'movie')
    const tvIDs = uniqueIDs(results, 'tv')
    if (movieIDs.length === 0 && tvIDs.length === 0) {
      return null
    }
    const params = new URLSearchParams()
    if (movieIDs.length > 0) {
      params.set('movie', movieIDs.join(','))
    }
    if (tvIDs.length > 0) {
      params.set('tv', tvIDs.join(','))
    }
    return `/media/status?${params.toString()}`
  }, [results])

  return useApiGet<MediaStatusBatchResponse>(path)
}

function uniqueIDs(results: SearchResult[], mediaType: 'movie' | 'tv'): number[] {
  return [...new Set(results.filter((r) => r.mediaType === mediaType).map((r) => r.id))]
}
