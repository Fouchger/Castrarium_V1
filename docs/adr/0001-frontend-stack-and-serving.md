# ADR 0001: Frontend stack and serving model

**Status:** Accepted
**Date:** 2026-12-16
**Issue:** #40 (Frontend: Web UI)

## Context

Castrarium had no frontend at all (`web/` was an empty placeholder). #40's acceptance criteria
requires a "real decision to make and document, not assumed" on two questions: what framework/
build tooling the frontend uses, and how it's served -- by the Go binary itself, or a separate
container.

## Decision

**Stack:** Vite + React + TypeScript, scaffolded via `npm create vite@latest -- --template
react-ts`. React Router for client-side routing, plain CSS (no component library) for styling,
the Context API (not Redux or similar) for the one piece of global state this slice needs (the
current user). No SSR/Next.js, unlike upstream seerr-team/seerr's own frontend -- Castrarium's UI
is a pure SPA talking to Castrarium's own REST API; there's no SEO or first-paint requirement
that would justify SSR's added complexity for a self-hosted, login-gated app.

**Serving model: served by the Go binary itself**, not a separate container:

- `npm run build` emits static assets to `web/dist/`.
- `web/embed.go` (`package web`, the only Go file directly under `web/`) embeds `dist/` via
  `go:embed`, producing `web.DistFS`.
- `internal/webui.Handler()` serves that embedded filesystem over HTTP, with client-side-route
  fallback: a request path that doesn't match a real file under `dist/` gets `dist/index.html`
  instead, so a hard refresh or direct link to a client route (e.g. `/login`) works.
- `internal/app` registers that handler as the lowest-priority `GET /` route -- every more
  specific API route (`GET /search`, `POST /auth/local`, etc.) is registered first and wins
  under Go's `http.ServeMux`, which routes to the most specific matching pattern regardless of
  registration order.

This keeps Castrarium's own "one binary" framing (see the top-level `AGENTS.md`) literally true:
the production artifact is a single Go binary with the frontend baked in, no second container,
no separate static-file host to configure or keep in sync with the backend's own version.

**Dev-mode workflow** (kept genuinely separate from production, since embedding doesn't help
hot-reload): `npm run dev` runs Vite's own dev server with React Fast Refresh; `vite.config.ts`
proxies every real backend API path prefix (see its own `apiPaths` list) to the Go backend
(`go run ./cmd/castrarium`, default `:8080`), so the browser only ever talks to one origin and
the session cookie behaves normally. A placeholder `web/dist/index.html` is committed so
`go build ./...` always compiles even before anyone has run `npm run build` -- the real build
simply overwrites it.

## Consequences

- A committed placeholder `dist/` means `go build` never depends on Node/npm being installed,
  but the **real** frontend only appears in a build that ran `npm run build` first -- #41
  (production Docker image) must sequence this: build the frontend in an earlier Docker stage,
  copy its `dist/` output into the Go build stage, *then* `go build`, so the embedded assets in a
  shipped image are never the placeholder.
- Every new backend API path prefix a later frontend slice calls must be added to
  `vite.config.ts`'s `apiPaths` proxy list, or dev-mode requests to it will 404 against Vite's
  own dev server instead of reaching the Go backend.
- `internal/webui`'s SPA fallback means any GET path not matched by a real file or a more
  specific backend route always returns 200 with `index.html` -- client-side routing handles an
  actually-unknown route by rendering its own "not found" UI, not the Go server returning 404
  for it. No frontend route does that yet in this slice; a later slice should add one once there
  are enough routes for a wrong one to be a real possibility.
