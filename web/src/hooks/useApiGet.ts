import { useEffect, useState } from 'react'
import { ApiError, apiGet } from '../api/client'

export type LoadState<T> = { loading: boolean; error: string | null; data: T | null }

// path === null skips the fetch entirely (e.g. no genre picked yet) -- stays in the idle
// {loading: false, data: null} shape rather than firing a request against an empty path.
export function useApiGet<T>(path: string | null): LoadState<T> {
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
