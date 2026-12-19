import { createContext, useContext } from 'react'

export interface LocaleState {
  locale: string
  setLocale: (locale: string) => void
}

export const LocaleStateContext = createContext<LocaleState | null>(null)

export function useLocale(): LocaleState {
  const ctx = useContext(LocaleStateContext)
  if (!ctx) {
    throw new Error('useLocale() called outside a LocaleProvider')
  }
  return ctx
}
