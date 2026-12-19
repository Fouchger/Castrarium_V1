import { useLocale } from '../i18n/localeCtx'
import { LOCALES } from '../i18n/locales'

// Matches Seerr's own placement of this control (top-right corner of the login page), per #312.
// Only English exists today -- see i18n/locales.ts's own comment on why this isn't hidden just
// because there's one option yet: it's real, working infrastructure, not a stub.
export function LanguagePicker() {
  const { locale, setLocale } = useLocale()

  return (
    <select
      className="language-picker"
      value={locale}
      onChange={(e) => setLocale(e.target.value)}
      aria-label="Language"
    >
      {LOCALES.map((l) => (
        <option key={l.code} value={l.code}>
          {l.label}
        </option>
      ))}
    </select>
  )
}
