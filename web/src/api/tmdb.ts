// TMDB's own public image CDN -- no API key needed for image delivery, just the configured base
// URL + size (w342 is a reasonable poster size for a card or thumbnail). Posters are served
// directly from TMDB's CDN, never proxied or re-hosted by Castrarium.
export const TMDB_POSTER_BASE = 'https://image.tmdb.org/t/p/w342'

// A detail page's hero backdrop (#90) wants a wider image than a poster card does.
export const TMDB_BACKDROP_BASE = 'https://image.tmdb.org/t/p/w1280'

// A cast member's profile photo on a detail page -- smaller than a poster, no need for w342.
export const TMDB_PROFILE_BASE = 'https://image.tmdb.org/t/p/w185'

// #124's "Currently Streaming On" row: watch-provider logos are small square icons, w45 is
// TMDB's own smallest documented logo size and plenty for an inline list of them.
export const TMDB_LOGO_BASE = 'https://image.tmdb.org/t/p/w45'
