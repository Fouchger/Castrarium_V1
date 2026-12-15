import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Castrarium's frontend decision (#40): Vite + React + TypeScript, served two ways --
//   - dev: `npm run dev` runs Vite's own dev server (fast refresh); every real API path below
//     is proxied to the Go backend (`go run ./cmd/castrarium`, default :8080) so the browser
//     only ever talks to one origin and auth cookies work normally.
//   - production: `npm run build` emits static assets to dist/, which the Go binary serves
//     directly via go:embed (internal/webui) -- see docs/frontend.md for the full decision and
//     internal/webui's own doc comment for how the embed + SPA-fallback routing works.
// Every entry here is a real backend route prefix this frontend calls; add to this list (and to
// internal/webui's own exclusion list) whenever a later slice adds a new one.
const apiPaths = [
  '/auth',
  '/search',
  '/discover',
  '/movie',
  '/tv',
  '/media',
  '/issue',
  '/watchlist',
  '/request',
  '/settings',
  '/blocklist',
  '/user',
  '/healthz',
]

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: Object.fromEntries(
      apiPaths.map((path) => [path, { target: 'http://localhost:8080', changeOrigin: true }]),
    ),
  },
})
