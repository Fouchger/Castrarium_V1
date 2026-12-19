import { useState, type ReactNode } from 'react'
import { IntlProvider } from 'react-intl'
import { DEFAULT_LOCALE, LOCALES } from './locales'
import { LocaleStateContext } from './localeCtx'

const STORAGE_KEY = 'castrarium-locale'

function readStoredLocale(): string {
  const stored = typeof window !== 'undefined' ? window.localStorage.getItem(STORAGE_KEY) : null
  return stored && LOCALES.some((l) => l.code === stored) ? stored : DEFAULT_LOCALE
}

// Wraps react-intl's own IntlProvider -- no `messages` catalog is passed, since react-intl
// doesn't warn about a missing translation when `locale === defaultLocale` (it just uses each
// message's own `defaultMessage`). Adding a second locale later means adding its own messages
// entry here and to LOCALES above, not touching every call site that uses `useIntl()`.
export function LocaleProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState(readStoredLocale)

  function setLocale(next: string) {
    setLocaleState(next)
    window.localStorage.setItem(STORAGE_KEY, next)
  }

  return (
    <LocaleStateContext.Provider value={{ locale, setLocale }}>
      <IntlProvider locale={locale} defaultLocale={DEFAULT_LOCALE}>
        {children}
      </IntlProvider>
    </LocaleStateContext.Provider>
  )
}
