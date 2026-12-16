import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { ApiError, apiGet, apiPost } from '../api/client'
import type { User } from '../api/types'
import { AuthContext } from './authCtx'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    apiGet<User>('/auth/me')
      .then(setUser)
      .catch((err) => {
        // A fresh browser with no session cookie yet gets 401 here -- expected, not an error
        // worth surfacing; anything else is still just "not logged in" for this purpose.
        if (!(err instanceof ApiError) || err.status !== 401) {
          console.error('checking existing session', err)
        }
      })
      .finally(() => setLoading(false))
  }, [])

  const loginLocal = useCallback(async (email: string, password: string) => {
    setUser(await apiPost<User>('/auth/local', { email, password }))
  }, [])

  const registerFirstAdmin = useCallback(async (email: string, password: string) => {
    setUser(await apiPost<User>('/auth/register', { email, password }))
  }, [])

  const loginPlex = useCallback(async (authToken: string) => {
    setUser(await apiPost<User>('/auth/plex', { authToken }))
  }, [])

  const loginJellyfin = useCallback(async (username: string, password: string, email?: string) => {
    setUser(await apiPost<User>('/auth/jellyfin', { username, password, email }))
  }, [])

  const logout = useCallback(async () => {
    await apiPost('/auth/logout')
    setUser(null)
  }, [])

  return (
    <AuthContext.Provider
      value={{ user, loading, loginLocal, registerFirstAdmin, loginPlex, loginJellyfin, logout, setUser }}
    >
      {children}
    </AuthContext.Provider>
  )
}
