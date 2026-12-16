import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Castrarium's frontend decision (#40): Vite + React + TypeScript, served two ways --
//   - dev: `npm run dev` runs Vite's own dev server (fast refresh); every real API path below
//     is proxied to the Go backend (`go run ./cmd/castrarium`, default :6949) so the browser
//     only ever talks to one origin and auth cookies work normally.
//   - production: `npm run build` emits static assets to dist/, which the Go binary serves
//     directly via go:embed (internal/webui) -- see docs/frontend.md for the full decision and
//     internal/webui's own doc comment for how the embed + SPA-fallback routing works.
// Every entry here is a real backend route prefix this frontend calls; add to this list (and to
// internal/webui's own exclusion list) whenever a later slice adds a new one.
//
// Each key is an anchored regex (Vite/http-proxy-middleware treats a string starting with "^"
// as one), not a bare prefix -- a plain string key matches by simple prefix, which silently also
// catches a same-prefixed *frontend* route (e.g. "/movie" matching "/movies/:id" too, or
// "/request" matching "/requests"), sending a hard refresh/direct link to that page straight to
// the backend instead of this dev server -- the backend has no matching route, so its own
// SPA-fallback (internal/webui) kicks in and serves dist/'s placeholder index.html instead of
// the real app. `(/|$)` requires a path separator or end-of-string right after the prefix, so
// "/movie" only matches "/movie" and "/movie/123", never "/movies...". Confirmed as a real,
// reproducible bug this way (not a style preference) while verifying #124 live.
const apiPaths = ['/auth', '/search', '/movie', '/tv', '/media', '/issue', '/watchlist', '/request', '/settings', '/blocklist', '/user', '/healthz']

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      ...Object.fromEntries(apiPaths.map((path) => [`^${path}(/|$)`, { target: 'http://localhost:6949', changeOrigin: true }])),
      // /discover genuinely has several real sub-paths (/discover/movies, /discover/trending,
      // etc.) that do need prefix-style matching -- but /discover/watchlist is a *frontend*
      // route (WatchlistPage, #92), not one of them (the real backend endpoint it calls is
      // GET /watchlist, already covered above), so it needs excluding explicitly rather than
      // just anchoring like the single-segment paths above.
      '^/discover(?!/watchlist(/|$))(/|$)': { target: 'http://localhost:6949', changeOrigin: true },
    },
  },
})
