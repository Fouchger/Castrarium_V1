// Package cfsolver is an HTTP client for this project's own cfsolver-py
// sidecar (see cfsolver-py/ and issue #201): a small Playwright/Firefox-
// driven stealth solver, run as its own container rather than in-
// process. Given a URL behind Cloudflare's JS challenge, the sidecar
// drives a real headless Firefox through the challenge and hands back
// the cookies and HTML a plain HTTP client can then reuse.
//
// This package previously drove an in-process headless Chromium directly
// via chromedp. That was dropped in favor of the sidecar for two reasons
// (see #201's discussion): Cloudflare's heuristics are heavily tuned
// against Chromium/CDP specifically, so driving Firefox instead is
// itself worth trying; and Byparr's own real bypass power turned out to
// depend on a non-GPL-compatible, no-license Firefox fork we have no
// right to port -- an original, from-scratch solver was the only option
// left, and a separate Python process (Playwright's native habitat) is
// the natural home for it.
package cfsolver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/indexerproxy"
)

// Result is what a caller needs to retry its own plain HTTP request as if
// it came from the browser that solved the challenge.
type Result struct {
	UserAgent string
	Cookies   []*http.Cookie
	HTML      string
}

const (
	// defaultSolverURL is the cfsolver-py service's address on the
	// compose network; CFSOLVER_URL overrides it, e.g. for local,
	// non-compose development.
	defaultSolverURL = "http://cfsolver:8191"
	// maxTimeout covers the sidecar's full escalation chain (see issue
	// #217): a curl_cffi fast path, then a stealth Firefox attempt, then
	// a Camoucat fallback if that's still challenged -- 30s was enough
	// for a single browser attempt alone, not all three in sequence.
	maxTimeout = 45 * time.Second
	// requestBudget gives the HTTP call itself a little more room than
	// maxTimeout, the solve budget passed to the sidecar, so a slow but
	// successful solve isn't cut off by the client's own deadline first.
	requestBudget = maxTimeout + 10*time.Second
)

// v1Request/v1Response mirror the FlareSolverr/Byparr "/v1" contract, so
// the sidecar stays swappable for any other FlareSolverr-compatible
// solver if that's ever wanted later.
type v1Request struct {
	Cmd        string                       `json:"cmd"`
	URL        string                       `json:"url"`
	MaxTimeout int64                        `json:"maxTimeout"`
	Proxy      *indexerproxy.PlaywrightProxy `json:"proxy,omitempty"`
	// Certificates (#468) lists SHA-1 fingerprints of TLS certificates
	// the sidecar's browser should accept for this request even if they
	// don't otherwise validate -- see cardigann.Definition.Certificates.
	Certificates []string `json:"certificates,omitempty"`
	// Headers (#465) are extra request headers the sidecar's browser
	// context should send on this navigation -- a definition's own
	// search.headers, rendered the same way the plain-HTTP path's
	// headerTransport applies them.
	Headers map[string]string `json:"headers,omitempty"`
}

// Options are Solve's optional extras: a definition using the sidecar
// has no stake in most searches ever needing more than the plain (ctx,
// url, proxy) call, so these stay opt-in rather than growing Solve's own
// parameter list.
type Options struct {
	// Certificates (#468) are SHA-1 fingerprints of certificates to
	// accept for targetURL's host even if they don't otherwise validate.
	Certificates []string
	// Headers (#465) are extra request headers to send on the navigation.
	Headers map[string]string
}

type v1Cookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
	Path   string `json:"path"`
}

type v1Solution struct {
	URL       string     `json:"url"`
	Status    int        `json:"status"`
	Response  string     `json:"response"`
	Cookies   []v1Cookie `json:"cookies"`
	UserAgent string     `json:"userAgent"`
}

type v1Response struct {
	Status   string      `json:"status"`
	Message  string      `json:"message"`
	Solution *v1Solution `json:"solution"`
}

func solverURL() string {
	if u := os.Getenv("CFSOLVER_URL"); u != "" {
		return u
	}
	return defaultSolverURL
}

// Solve asks the cfsolver-py sidecar to load targetURL in a stealth
// headless Firefox, wait out a Cloudflare challenge if one appears, and
// returns the resulting cookies (notably cf_clearance), the user agent
// the browser presented, and the final page HTML.
//
// proxy (#211/#349), when non-nil, routes the solving browser itself
// through that proxy -- not just the plain-HTTP follow-up request a
// caller makes with the result -- since Cloudflare's cf_clearance cookie
// is bound to the IP that earned it: solving through a different egress
// than the real request defeats the point. nil means "no proxy", the
// same direct connection as before #349.
func Solve(ctx context.Context, targetURL string, proxy *indexerproxy.Config, opts ...Options) (*Result, error) {
	var pwProxy *indexerproxy.PlaywrightProxy
	if proxy != nil {
		p := proxy.PlaywrightProxy()
		pwProxy = &p
	}
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	body, err := json.Marshal(v1Request{
		Cmd:          "request.get",
		URL:          targetURL,
		MaxTimeout:   maxTimeout.Milliseconds(),
		Proxy:        pwProxy,
		Certificates: opt.Certificates,
		Headers:      opt.Headers,
	})
	if err != nil {
		return nil, fmt.Errorf("cfsolver: marshal request: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, requestBudget)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, solverURL()+"/v1", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("cfsolver: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("cfsolver: calling sidecar: %w", err)
	}
	defer resp.Body.Close()

	var v1resp v1Response
	if err := json.NewDecoder(resp.Body).Decode(&v1resp); err != nil {
		return nil, fmt.Errorf("cfsolver: decode sidecar response: %w", err)
	}
	if v1resp.Status != "ok" || v1resp.Solution == nil {
		return nil, fmt.Errorf("cfsolver: solve %s: %s", targetURL, v1resp.Message)
	}

	result := &Result{
		UserAgent: v1resp.Solution.UserAgent,
		HTML:      v1resp.Solution.Response,
	}
	for _, c := range v1resp.Solution.Cookies {
		result.Cookies = append(result.Cookies, &http.Cookie{
			Name:   c.Name,
			Value:  c.Value,
			Domain: c.Domain,
			Path:   c.Path,
		})
	}

	applog.Infof("CF Solver", "solved %s (%d cookies)", targetURL, len(result.Cookies))
	return result, nil
}
