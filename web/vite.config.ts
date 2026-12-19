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
// the real app. `(/|$|\?)` requires a path separator, literal end-of-string, or a query string
// right after the prefix, so "/movie" matches "/movie", "/movie/123", and "/movie?x=1", but
// never "/movies...". Confirmed as a real, reproducible bug this way (not a style preference)
// while verifying #124 live. The `|\?` half was added later (#161, alongside #212's identical
// fix for the /search entry below) after GET /request started taking query params of its own
// (`/request?sortBy=...`) and silently stopped proxying at all -- a bare "(/|$)" never matches
// when a query string is the very next character, since neither alternative allows for one.
const apiPaths = ['/auth', '/movie', '/tv', '/media', '/issue', '/watchlist', '/request', '/settings', '/blocklist', '/user', '/healthz', '/firstrun', '/backdrops']

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      ...Object.fromEntries(apiPaths.map((path) => [`^${path}(/|$|\\?)`, { target: 'http://localhost:6949', changeOrigin: true }])),
      // /discover genuinely has several real sub-paths (/discover/movies, /discover/trending,
      // etc.) that do need prefix-style matching -- but /discover/watchlist is a *frontend*
      // route (WatchlistPage, #92), not one of them (the real backend endpoint it calls is
      // GET /watchlist, already covered above), so it needs excluding explicitly rather than
      // just anchoring like the single-segment paths above.
      '^/discover(?!/watchlist(/|$|\\?))(/|$|\\?)': { target: 'http://localhost:6949', changeOrigin: true },
      // /search can't be fixed by anchoring like the entries above -- SearchPage.tsx's own page
      // route and the real backend search endpoint (GET /search?q=...) are the exact same path,
      // not merely same-prefixed, so there's no sub-path distinction to anchor on. A hard
      // navigation to plain /search (no query) proxied straight to the backend, which answered
      // with a raw {"error":"query is required"} 400 instead of the React page -- confirmed
      // live while verifying #125. Returning bypass's own req.url unchanged (as a *string*, not
      // `false` -- that instead makes Vite's proxy middleware answer 404 itself, confirmed by
      // reading node_modules/vite's own proxy middleware) tells it "don't proxy this one," which
      // lets the request continue on to Vite's own history-fallback and serve the real app. This
      // fires only for requests whose Accept header leads with text/html, which is how a real
      // browser navigation identifies itself -- this app's own fetch-based API client
      // (api/client.ts) never sends that, so every genuine API call still proxies normally.
      //
      // #212: the match regex itself was also broken -- `(/|$)` requires either a path
      // separator or literal end-of-string right after "/search", but the real API call is
      // always `/search?query=...`, where the next character is `?`, matching neither
      // alternative. So the proxy entry never matched a real search call at all (confirmed via
      // `/^\/search(\/|$)/.test('/search?query=Dune')` -> false in a plain Node REPL), and every
      // search silently fell through to Vite's own history-fallback regardless of the bypass
      // logic below -- that logic was never reached. Added `|\?` so a query string also counts
      // as a valid terminator.
      '^/search(/|$|\\?)': {
        target: 'http://localhost:6949',
        changeOrigin: true,
        bypass: (req) => (req.headers.accept?.startsWith('text/html') ? req.url : undefined),
      },
    },
  },
})
