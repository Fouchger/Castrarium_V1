// Package indexerproxy builds an http.RoundTripper that routes an
// indexer's own HTTP traffic -- and, via PlaywrightProxy, the cfsolver-py
// sidecar's challenge-solving browser -- through a user-supplied proxy.
// This is the same mechanism Prowlarr (Settings > Indexers > Proxies,
// tag-scoped) and Jackett (a single global proxy) use to work around a
// Cloudflare IP-reputation block that no amount of browser-fingerprint
// stealth can fix (#211): Cloudflare scores a datacenter ASN range
// independently of the browser talking over it, so three different
// browser-automation stacks (chromedp/Chromium, patchright/Chromium, and
// cfsolver-py's own stealth Playwright/Firefox) all hit the identical
// non-interactive "Performing security verification..." 403 against
// 1337x, with no interactive challenge ever offered. Only a residential
// or mobile-carrier-reputation egress IP gets past that -- which
// Castrarium doesn't supply any more than Prowlarr or Jackett do; this
// package is just the plumbing that lets a user point one indexer at
// their own such proxy.
package indexerproxy

import (
	"fmt"
	"net/http"
	"net/url"

	"golang.org/x/net/proxy"
)

// Type is one of the two proxy kinds this package supports. Prowlarr also
// offers Socks4; it's left out here as legacy among today's residential/
// mobile proxy providers, who overwhelmingly offer HTTP or Socks5.
type Type string

const (
	TypeHTTP   Type = "http"
	TypeSocks5 Type = "socks5"
)

// Config is one proxy's connection details, as stored in
// db.IndexerProxy.
type Config struct {
	Type     Type
	Host     string
	Port     int
	Username string
	Password string
}

func (cfg *Config) hostPort() string {
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

// Transport returns an http.RoundTripper that dials every connection
// through cfg, or nil (meaning "use http.DefaultTransport") if cfg is
// nil -- so a caller can always write `client.Transport, err =
// cfg.Transport()` whether or not an indexer actually has a proxy
// configured.
func (cfg *Config) Transport() (http.RoundTripper, error) {
	if cfg == nil {
		return nil, nil
	}
	switch cfg.Type {
	case TypeHTTP:
		proxyURL := &url.URL{Scheme: "http", Host: cfg.hostPort()}
		if cfg.Username != "" {
			proxyURL.User = url.UserPassword(cfg.Username, cfg.Password)
		}
		return &http.Transport{Proxy: http.ProxyURL(proxyURL)}, nil
	case TypeSocks5:
		var auth *proxy.Auth
		if cfg.Username != "" {
			auth = &proxy.Auth{User: cfg.Username, Password: cfg.Password}
		}
		dialer, err := proxy.SOCKS5("tcp", cfg.hostPort(), auth, proxy.Direct)
		if err != nil {
			return nil, fmt.Errorf("indexerproxy: socks5 dialer: %w", err)
		}
		transport := &http.Transport{}
		if ctxDialer, ok := dialer.(proxy.ContextDialer); ok {
			transport.DialContext = ctxDialer.DialContext
		} else {
			transport.Dial = dialer.Dial
		}
		return transport, nil
	default:
		return nil, fmt.Errorf("indexerproxy: unknown proxy type %q", cfg.Type)
	}
}

// PlaywrightProxy is cfg rendered as the {Server, Username, Password}
// shape Playwright's own launch(proxy=...)/new_context(proxy=...) option
// takes -- cfsolver-py's /v1 and /interactive/start requests carry this
// so the sidecar's challenge-solving browser shares the exact egress IP
// the follow-up plain-HTTP request will use (Cloudflare's cf_clearance
// cookie is bound to the IP that earned it, so solving through a
// different egress than the real request defeats the point). Returns the
// zero value (an empty Server) for a nil cfg, which cfsolver.Solve and
// friends treat as "no proxy."
type PlaywrightProxy struct {
	Server   string `json:"server,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (cfg *Config) PlaywrightProxy() PlaywrightProxy {
	if cfg == nil {
		return PlaywrightProxy{}
	}
	return PlaywrightProxy{
		Server:   fmt.Sprintf("%s://%s", cfg.Type, cfg.hostPort()),
		Username: cfg.Username,
		Password: cfg.Password,
	}
}
