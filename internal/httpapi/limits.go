package httpapi

import (
	"crypto/sha256"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/ratelimit"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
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

// accountKey identifies one account tried from one address, at a fixed size
// whatever was submitted.
func accountKey(ip, email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(email)))
	return ip + "|" + string(sum[:])
}

// clientIP is the client's address: the connecting one, or the one a trusted
// proxy reported (see trustForwardedFor).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// parseNetworks reads Settings > General > Trusted Networks: addresses or CIDR
// ranges separated by commas or spaces.
func parseNetworks(list string) ([]netip.Prefix, error) {
	var networks []netip.Prefix
	for _, entry := range strings.FieldsFunc(list, func(c rune) bool { return c == ',' || c == ' ' || c == '\n' }) {
		if addr, err := netip.ParseAddr(entry); err == nil {
			networks = append(networks, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, err
		}
		networks = append(networks, prefix.Masked())
	}
	return networks, nil
}

// forwardedClient returns the client address behind trusted proxies: the last
// entry of X-Forwarded-For that is not itself trusted. It returns "" when the
// peer is not trusted, since any client can send the header.
func forwardedClient(peer string, forwarded []string, trusted []netip.Prefix) string {
	isTrusted := func(address string) bool {
		addr, err := netip.ParseAddr(address)
		if err != nil {
			return false
		}
		addr = addr.Unmap()
		for _, network := range trusted {
			if network.Contains(addr) {
				return true
			}
		}
		return false
	}
	if !isTrusted(peer) {
		return ""
	}
	chain := strings.Split(strings.Join(forwarded, ","), ",")
	client := ""
	for i := len(chain) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil {
			break
		}
		client = addr.Unmap().String()
		if !isTrusted(client) {
			break
		}
	}
	return client
}

// trustForwardedFor makes a request from a trusted proxy look as if it came
// from the client the proxy names, so limits and logs are per client.
func (s *Server) trustForwardedFor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if forwarded := r.Header.Values("X-Forwarded-For"); len(forwarded) > 0 {
			if settings, err := settingsapi.Get(r.Context(), s.DB); err == nil {
				trusted, err := parseNetworks(settings.TrustedNetworks)
				if err == nil {
					if client := forwardedClient(clientIP(r), forwarded, trusted); client != "" {
						r.RemoteAddr = net.JoinHostPort(client, "0")
					}
				}
			}
		}
		next.ServeHTTP(w, r)
	})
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
