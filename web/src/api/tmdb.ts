// TMDB's own public image CDN -- no API key needed for image delivery, just the configured base
// URL + size (w342 is a reasonable poster size for a card or thumbnail). Posters are served
// directly from TMDB's CDN, never proxied or re-hosted by Castrarium.
export const TMDB_POSTER_BASE = 'https://image.tmdb.org/t/p/w342'
