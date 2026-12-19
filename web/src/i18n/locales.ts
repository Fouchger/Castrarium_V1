// #312: the i18n *framework* decision, not a translation effort. Only English ships today --
// add a locale here (plus its own message catalog once one exists) when a real translation is
// ready, and it appears in LanguagePicker automatically.
export interface Locale {
  code: string
  label: string
}

export const LOCALES: Locale[] = [{ code: 'en', label: 'English' }]

export const DEFAULT_LOCALE = 'en'
