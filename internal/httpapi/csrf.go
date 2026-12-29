package httpapi

import (
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// refuseCrossOrigin stops another site, or another application on the same
// host, from acting through a signed-in browser (#583). SameSite cookies alone
// ignore ports and subdomains. A request that changes something, or opens a
// WebSocket, must come from this site. A request with an API key is exempt: a
// page cannot add that header across origins.
func (s *Server) refuseCrossOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		if (safe && !strings.EqualFold(r.Header.Get("Upgrade"), "websocket")) || r.Header.Get("X-API-Key") != "" {
			next.ServeHTTP(w, r)
			return
		}
		signedIn := auth.SessionIDFromRequest(r) != ""
		from := r.Header.Get("Origin")
		if from == "" {
			from = r.Header.Get("Referer")
		}
		// Without a session, a client that names no origin is not a browser.
		if (from == "" && signedIn) || (from != "" && !s.fromThisSite(r, from)) {
			writeError(w, http.StatusForbidden, "Cross-origin request refused.")
			return
		}
		if signedIn && r.ContentLength != 0 {
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if media != "application/json" && media != "multipart/form-data" {
				writeError(w, http.StatusUnsupportedMediaType, "Send the request as application/json.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// fromThisSite accepts the address the request arrived at, and the Application
// URL, for a reverse proxy that does not pass the Host header on.
func (s *Server) fromThisSite(r *http.Request, from string) bool {
	u, err := url.Parse(from)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if s.DB == nil {
		return false
	}
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		return false
	}
	app, err := url.Parse(settings.ApplicationURL)
	return err == nil && app.Host != "" && strings.EqualFold(u.Host, app.Host)
}
