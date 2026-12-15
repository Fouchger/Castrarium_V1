# web

Castrarium's frontend: a single unified SPA covering every domain (requests, discover, admin,
settings, issues, watchlist, notifications, blocklist) -- one UI, matching the "single binary,
one UI" framing in the top-level [`AGENTS.md`](../AGENTS.md).

Stack and serving decision (#40): Vite + React + TypeScript. See
[`docs/adr/0001-frontend-stack-and-serving.md`](../docs/adr/0001-frontend-stack-and-serving.md)
for the full decision record (why this stack, and how it's served by the Go binary in
production vs. dev).

## Development

```powershell
npm install
npm run dev
```

Starts Vite's dev server (default `http://localhost:5173`) with hot reload. Every real backend
API path (see `vite.config.ts`'s `apiPaths` list) is proxied to the Go backend, which must be
running separately:

```powershell
go run ./cmd/castrarium
```

## Building

```powershell
npm run build
```

Emits static assets to `dist/`, which `go:embed` (`web/embed.go`) bakes into the Go binary --
see `internal/webui` for how it's served, with client-side-route fallback.
