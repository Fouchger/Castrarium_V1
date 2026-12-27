package httpapi

import (
	"net"
	"net/http"
	"time"

	"github.com/Fouchger/Castrarium/internal/ratelimit"
)

// maxBodyBytes bounds API request bodies. The largest real one is a library
// import listing many files, far below this.
const maxBodyBytes = 5 << 20

const authWindow = 15 * time.Minute

// authLimits throttles the routes that accept credentials without a session.
type authLimits struct {
	login, loginIP, plex, mediaServer, resetRequest, resetConfirm *ratelimit.Limiter
}

func newAuthLimits() authLimits {
	return authLimits{
		login:        ratelimit.New(10, authWindow),
		loginIP:      ratelimit.New(50, authWindow),
		plex:         ratelimit.New(20, authWindow),
		mediaServer:  ratelimit.New(20, authWindow),
		resetRequest: ratelimit.New(5, authWindow),
		resetConfirm: ratelimit.New(10, authWindow),
	}
}

// clientIP is the connecting address. X-Forwarded-For is deliberately ignored:
// any client can set it, which would defeat the limits.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeTooManyAttempts(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "900")
	writeError(w, http.StatusTooManyRequests, "Too many attempts. Please try again later.")
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}
