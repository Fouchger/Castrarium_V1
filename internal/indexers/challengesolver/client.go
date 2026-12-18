// Package challengesolver talks to a Cloudflare-challenge-solving proxy over its HTTP API. Two
// upstream projects implement the same API: FlareSolverr (FlareSolverr/FlareSolverr, MIT) and its
// newer, actively-maintained alternative ByParr (ThePhaseless/Byparr, GPL-3.0) -- ByParr is
// explicitly a drop-in replacement for FlareSolverr's own "/v1" endpoint (even defaulting to its
// port, 8191). Since both speak the identical request/response shape, this package is one client,
// not two: it works unmodified against whichever one the user runs. Castrarium never copies,
// vendors, or embeds either project's code -- users run the official, unmodified Docker image of
// whichever one they prefer, reached only through this documented API, same pattern as
// internal/vpn/gluetun and internal/downloadclients/qbittorrent.
package challengesolver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DefaultTimeout bounds how long a single solve request may run before this client gives up --
// solving a real Cloudflare challenge can legitimately take several seconds, well above a normal
// HTTP call, but must still never hang the caller indefinitely (AGENTS.md: set timeouts on every
// external call).
const DefaultTimeout = 60 * time.Second

// Client talks to a single FlareSolverr/ByParr instance's "/v1" API.
type Client struct {
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration
}

// NewClient builds a Client against baseURL (e.g. "http://localhost:8191"). httpClient may be
// nil, in which case a default one is used.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Client{
		baseURL:    strings.TrimSuffix(baseURL, "/"),
		httpClient: httpClient,
		timeout:    DefaultTimeout,
	}
}

// Cookie is one cookie the solved browser session held, as FlareSolverr/ByParr report it.
type Cookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
}

// Solution is a successfully solved request: the real page content and the cookies/headers the
// solving browser ended up with, which the caller can replay against the same site directly on
// later requests without going back through the solver every time.
type Solution struct {
	URL       string
	Status    int
	Response  string
	Cookies   []Cookie
	UserAgent string
}

// solveRequest/solveResponse mirror FlareSolverr's "/v1" JSON shape exactly (ByParr implements
// the identical shape by design, per its own stated goal of being a drop-in replacement).
type solveRequest struct {
	Cmd        string `json:"cmd"`
	URL        string `json:"url,omitempty"`
	MaxTimeout int    `json:"maxTimeout"`
	PostData   string `json:"postData,omitempty"`
}

type solveResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Solution *struct {
		URL       string   `json:"url"`
		Status    int      `json:"status"`
		Cookies   []Cookie `json:"cookies"`
		UserAgent string   `json:"userAgent"`
		Response  string   `json:"response"`
	} `json:"solution"`
}

// ErrSolveFailed is returned when the solver itself responded but reported failure (as opposed to
// a transport-level error reaching the solver at all).
type ErrSolveFailed struct {
	Message string
}

func (e *ErrSolveFailed) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("challenge solve failed: %s", e.Message)
	}
	return "challenge solve failed"
}

// Get solves targetURL as a GET request and returns the resulting page. ctx's deadline, if any,
// still applies; otherwise Get bounds the call at DefaultTimeout.
func (c *Client) Get(ctx context.Context, targetURL string) (*Solution, error) {
	return c.solve(ctx, solveRequest{Cmd: "request.get", URL: targetURL})
}

// Post solves targetURL as a POST request with the given (already form-urlencoded) body.
func (c *Client) Post(ctx context.Context, targetURL, formEncodedBody string) (*Solution, error) {
	return c.solve(ctx, solveRequest{Cmd: "request.post", URL: targetURL, PostData: formEncodedBody})
}

func (c *Client) solve(ctx context.Context, req solveRequest) (*Solution, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	req.MaxTimeout = int(c.timeout / time.Millisecond)

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encoding solve request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building solve request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("calling challenge solver at %q: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	var out solveResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decoding solver response: %w", err)
	}

	if out.Status != "ok" || out.Solution == nil {
		return nil, &ErrSolveFailed{Message: out.Message}
	}

	return &Solution{
		URL:       out.Solution.URL,
		Status:    out.Solution.Status,
		Response:  out.Solution.Response,
		Cookies:   out.Solution.Cookies,
		UserAgent: out.Solution.UserAgent,
	}, nil
}
