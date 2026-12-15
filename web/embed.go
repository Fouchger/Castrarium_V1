// Package web embeds the frontend's built static assets (dist/, produced by `npm run build` --
// see docs/frontend.md for the full scaffold/serving decision, #40) so the Go binary can serve
// them without web/ needing to be present at runtime. A placeholder dist/index.html is
// committed so this package always compiles even before the real frontend build has run; `npm
// run build` simply overwrites it with the real app.
package web

import "embed"

// DistFS is the built frontend's dist/ directory. internal/webui.Handler serves it, with
// client-side-route fallback to index.html.
//
//go:embed all:dist
var DistFS embed.FS
