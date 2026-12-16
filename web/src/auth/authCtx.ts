import { createContext, useContext } from 'react'
import type { User } from '../api/types'

export interface AuthState {
  user: User | null
  // loading is true only during the initial GET /auth/me bootstrap -- after that, each
  // login/logout call manages its own pending state locally in the page that calls it.
  loading: boolean
  loginLocal: (email: string, password: string) => Promise<void>
  registerFirstAdmin: (email: string, password: string) => Promise<void>
  loginPlex: (authToken: string) => Promise<void>
  loginJellyfin: (username: string, password: string, email?: string) => Promise<void>
  logout: () => Promise<void>
  // setUser (#96): lets a page that just updated the signed-in user's own record (e.g. ProfilePage
  // after PUT /user/{id}) reflect that everywhere this context is read (the top-bar username),
  // without a full GET /auth/me round trip.
  setUser: (user: User) => void
}

export const AuthContext = createContext<AuthState | null>(null)

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth() called outside an AuthProvider')
  }
  return ctx
}
