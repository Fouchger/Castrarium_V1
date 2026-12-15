// Package webui serves the frontend's built static assets (web/dist/, embedded by web.DistFS)
// over HTTP, with client-side-route fallback: a request whose path doesn't match a real file
// under dist/ gets dist/index.html instead, so a hard refresh or direct link to a client route
// (e.g. /login) works, not just in-app navigation. Register Handler's result as the lowest-
// priority "GET /" route in internal/app -- every more specific API route (GET /search,
// POST /auth/local, etc.) takes precedence under Go's http.ServeMux routing. See
// docs/adr/0001-frontend-stack-and-serving.md for the full decision record this implements.
package webui

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/Fouchger/Castrarium/web"
)

// Handler builds the frontend-serving handler described above.
func Handler() (http.Handler, error) {
	sub, err := fs.Sub(web.DistFS, "dist")
	if err != nil {
		return nil, fmt.Errorf("opening embedded frontend assets: %w", err)
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean(r.URL.Path)
		if clean != "/" {
			if _, err := fs.Stat(sub, strings.TrimPrefix(clean, "/")); err != nil {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
		}
		fileServer.ServeHTTP(w, r)
	}), nil
}
