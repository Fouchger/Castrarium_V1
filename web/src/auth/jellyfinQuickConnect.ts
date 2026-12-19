import { useCallback, useEffect, useRef, useState } from 'react'
import { apiGet, apiPost } from '../api/client'
import type { User } from '../api/types'

interface InitiateResponse {
  secret: string
  code: string
}

interface CheckResponse {
  authenticated: boolean
}

// Polls Jellyfin Quick Connect until the user approves it in their Jellyfin app, or the dialog
// is cancelled (#306). Matches the general idea of Seerr's own usePlexLogin-style polling hooks,
// not any specific upstream code -- the three endpoints this calls
// (POST .../initiate, GET .../check, POST .../authenticate) are Castrarium's own, already
// shipped in #27.
export function useJellyfinQuickConnect(onAuthenticated: (user: User) => void) {
  const [code, setCode] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const secretRef = useRef<string | null>(null)
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null)

  const stop = useCallback(() => {
    if (pollRef.current) {
      clearInterval(pollRef.current)
      pollRef.current = null
    }
    secretRef.current = null
    setCode(null)
  }, [])

  useEffect(() => stop, [stop])

  const start = useCallback(
    async (email?: string) => {
      setError(null)
      try {
        const { secret, code } = await apiPost<InitiateResponse>('/auth/jellyfin/quickconnect/initiate')
        secretRef.current = secret
        setCode(code)

        pollRef.current = setInterval(async () => {
          try {
            const { authenticated } = await apiGet<CheckResponse>(
              `/auth/jellyfin/quickconnect/check?secret=${encodeURIComponent(secret)}`,
            )
            if (!authenticated) {
              return
            }
            if (pollRef.current) {
              clearInterval(pollRef.current)
              pollRef.current = null
            }
            const user = await apiPost<User>('/auth/jellyfin/quickconnect/authenticate', { secret, email })
            stop()
            onAuthenticated(user)
          } catch (err) {
            stop()
            setError(err instanceof Error ? err.message : 'quick connect failed')
          }
        }, 2000)
      } catch (err) {
        setError(err instanceof Error ? err.message : 'quick connect failed to start')
      }
    },
    [onAuthenticated, stop],
  )

  return { code, error, start, cancel: stop }
}
