package definition

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/Fouchger/Castrarium/internal/indexers/challengesolver"
)

// defaultTimeout bounds every request this client makes -- an indexer site that hangs must never
// hang the caller indefinitely (AGENTS.md: set timeouts on every external call).
const defaultTimeout = 30 * time.Second

// ErrLoginFailed is returned by Login when the definition's own error/test rules detect a failed
// login (wrong credentials, site-side lockout, etc.), as opposed to a transport-level failure.
type ErrLoginFailed struct {
	Reason string
}

func (e *ErrLoginFailed) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("login failed: %s", e.Reason)
	}
	return "login failed"
}

// Client executes a single Definition against its real site: an optional one-time Login, then
// any number of Search calls reusing the same session (cookie jar).
type Client struct {
	def        *Definition
	config     map[string]string
	httpClient *http.Client
	baseURL    string
	solver     *challengesolver.Client
}

// ErrChallengeSolverRequired is returned when a definition is flagged CloudflareBypass but no
// challenge solver was configured via SetChallengeSolver -- a clear, specific error instead of
// letting every request simply fail against the site's own Cloudflare challenge page with a
// confusing raw HTTP/parse error.
type ErrChallengeSolverRequired struct {
	DefinitionID string
}

func (e *ErrChallengeSolverRequired) Error() string {
	return fmt.Sprintf("indexer %q requires a Cloudflare challenge solver (FlareSolverr/ByParr) "+
		"but none is configured", e.DefinitionID)
}

// SetChallengeSolver configures the FlareSolverr/ByParr instance this Client routes through for
// any definition flagged Definition.CloudflareBypass. Safe to call with nil to clear it.
func (c *Client) SetChallengeSolver(solver *challengesolver.Client) {
	c.solver = solver
}

// NewClient builds a Client for def. config supplies whatever Login/SearchPath templates
// reference (e.g. "username", "password", "apikey") -- the caller's own indexer configuration,
// not anything this package persists. baseURL overrides def.Links[0] (a user-supplied working
// mirror, since public-tracker links rotate).
func NewClient(def *Definition, config map[string]string, baseURL string) (*Client, error) {
	if baseURL == "" {
		if len(def.Links) == 0 {
			return nil, fmt.Errorf("definition %q has no links and no base URL override", def.ID)
		}
		baseURL = def.Links[0]
	}
	baseURL = strings.TrimSuffix(baseURL, "/")

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("creating cookie jar: %w", err)
	}

	// "sitelink" is a reserved config key: several upstream definitions reference
	// "{{ .Config.sitelink }}" (e.g. in a Referer header, or a login error message) to mean "this
	// indexer's own base URL" -- auto-populated here rather than requiring every caller to supply
	// it, and never overriding an explicit value a caller did provide.
	if config == nil {
		config = map[string]string{}
	}
	if _, ok := config["sitelink"]; !ok {
		config["sitelink"] = baseURL
	}

	return &Client{
		def:    def,
		config: config,
		httpClient: &http.Client{
			Jar:     jar,
			Timeout: defaultTimeout,
		},
		baseURL: baseURL,
	}, nil
}

// Login performs the definition's login step, if it has one. Calling it on a definition with no
// Login is a no-op. Safe to call more than once; each call re-authenticates.
func (c *Client) Login(ctx context.Context) error {
	if c.def.Login == nil {
		return nil
	}
	login := c.def.Login

	inputs, err := renderInputs(login.Inputs, templateContext{Config: c.config})
	if err != nil {
		return fmt.Errorf("rendering login inputs: %w", err)
	}

	method := strings.ToUpper(login.Method)
	if method == "" {
		method = http.MethodPost
	}

	body, err := c.doRequest(ctx, method, login.Path, inputs, nil)
	if err != nil {
		return fmt.Errorf("login request: %w", err)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("parsing login response: %w", err)
	}
	for _, errSel := range login.Error {
		if doc.Find(errSel.Selector).Length() > 0 {
			reason := ""
			if login.ErrorMessage != nil {
				reason = strings.TrimSpace(doc.Find(login.ErrorMessage.Selector).First().Text())
			}
			return &ErrLoginFailed{Reason: reason}
		}
	}

	if login.Test != nil {
		testBody, err := c.doRequest(ctx, http.MethodGet, login.Test.Path, nil, nil)
		if err != nil {
			return fmt.Errorf("login test request: %w", err)
		}
		testDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(testBody))
		if err != nil {
			return fmt.Errorf("parsing login test response: %w", err)
		}
		if testDoc.Find(login.Test.Selector).Length() == 0 {
			return &ErrLoginFailed{Reason: "post-login test selector did not match"}
		}
	}

	return nil
}

// Search runs q against every SearchPath the definition declares and returns the combined,
// parsed results.
func (c *Client) Search(ctx context.Context, q Query) ([]Result, error) {
	if len(c.def.Search.KeywordsFilters) > 0 {
		filtered, err := applyFilters(q.Keywords, c.def.Search.KeywordsFilters, templateContext{Config: c.config, Query: q})
		if err != nil {
			return nil, fmt.Errorf("applying keywordsfilters: %w", err)
		}
		q.Keywords = filtered
	}

	var all []Result
	for _, path := range c.def.Search.Paths {
		ctx2 := templateContext{Config: c.config, Query: q}

		// path.Path can itself be a template (e.g. a conditional "{{ if .Query.Keywords }}search
		// {{ else }}browse{{ end }}"), not just its inputs -- rendering it unconditionally is a
		// no-op for the common case of a plain literal path.
		renderedPath, err := renderTemplate(path.Path, ctx2)
		if err != nil {
			return nil, fmt.Errorf("rendering search path: %w", err)
		}

		inputs, err := renderInputs(path.Inputs, ctx2)
		if err != nil {
			return nil, fmt.Errorf("rendering search inputs: %w", err)
		}

		headers, err := renderInputs(path.Headers, ctx2)
		if err != nil {
			return nil, fmt.Errorf("rendering search headers: %w", err)
		}

		method := strings.ToUpper(path.Method)
		if method == "" {
			method = http.MethodGet
		}

		body, err := c.doRequest(ctx, method, renderedPath, inputs, headers)
		if err != nil {
			return nil, fmt.Errorf("search request to %q: %w", renderedPath, err)
		}

		results, err := parseResults(body, c.def, c.baseURL, c.config, q)
		if err != nil {
			return nil, fmt.Errorf("parsing results from %q: %w", renderedPath, err)
		}
		all = append(all, results...)
	}
	return all, nil
}

func (c *Client) doRequest(ctx context.Context, method, path string, params, headers map[string]string) ([]byte, error) {
	reqURL := c.baseURL + "/" + strings.TrimPrefix(path, "/")

	if c.def.CloudflareBypass {
		return c.doRequestViaSolver(ctx, method, reqURL, params)
	}

	var req *http.Request
	var err error
	if method == http.MethodGet {
		if len(params) > 0 {
			q := url.Values{}
			for k, v := range params {
				q.Set(k, v)
			}
			reqURL += "?" + q.Encode()
		}
		req, err = http.NewRequestWithContext(ctx, method, reqURL, nil)
	} else {
		form := url.Values{}
		for k, v := range params {
			form.Set(k, v)
		}
		req, err = http.NewRequestWithContext(ctx, method, reqURL, strings.NewReader(form.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	// A handful of sites reject Go's own default User-Agent outright (confirmed live against
	// btetree.org and damag.net while translating #239's batch -- both returned a plain 403 to
	// "Go-http-client/1.1"). A browser-identifying UA is standard practice for every indexer
	// client (Jackett/Prowlarr/Sonarr/Radarr all set one); set before the definition's own headers
	// so a definition can still override it if it ever needs to.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("performing request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body, err = decodeBody(body, c.def.Encoding)
	if err != nil {
		return nil, err
	}

	return body, nil
}

// doRequestViaSolver executes one request through the configured FlareSolverr/ByParr instance
// instead of this package's own http.Client, for a definition flagged Definition.CloudflareBypass
// (its site's plain response is a JS challenge page, not real content). Custom per-request headers
// (SearchPath.Headers) are not supported here: FlareSolverr/ByParr's own "/v1" API has no field
// for injecting arbitrary request headers -- it drives a real headless browser instead of making
// a raw HTTP call, so a hand-set Referer etc. can't be passed through, a real, disclosed
// limitation of the upstream API itself, not something this client works around. In practice this
// is a minor loss: the solver's genuine browser engine already presents far more convincing
// headers than any Referer this engine could fake.
func (c *Client) doRequestViaSolver(ctx context.Context, method, reqURL string, params map[string]string) ([]byte, error) {
	if c.solver == nil {
		return nil, &ErrChallengeSolverRequired{DefinitionID: c.def.ID}
	}

	var sol *challengesolver.Solution
	var err error
	if method == http.MethodGet {
		if len(params) > 0 {
			q := url.Values{}
			for k, v := range params {
				q.Set(k, v)
			}
			reqURL += "?" + q.Encode()
		}
		sol, err = c.solver.Get(ctx, reqURL)
	} else {
		form := url.Values{}
		for k, v := range params {
			form.Set(k, v)
		}
		sol, err = c.solver.Post(ctx, reqURL, form.Encode())
	}
	if err != nil {
		return nil, fmt.Errorf("solving challenge for %q: %w", reqURL, err)
	}
	if sol.Status >= 400 {
		return nil, fmt.Errorf("unexpected status %d from solved page", sol.Status)
	}

	// The solved cookies (e.g. cf_clearance) let later, non-bypass requests on this same site --
	// if any -- ride along without going back through the solver every time.
	if len(sol.Cookies) > 0 {
		if parsedURL, perr := url.Parse(reqURL); perr == nil {
			cookies := make([]*http.Cookie, 0, len(sol.Cookies))
			for _, ck := range sol.Cookies {
				cookies = append(cookies, &http.Cookie{Name: ck.Name, Value: ck.Value})
			}
			c.httpClient.Jar.SetCookies(parsedURL, cookies)
		}
	}

	return []byte(sol.Response), nil
}

// decodeBody transcodes body from encodingName to UTF-8 (so goquery, which assumes UTF-8, parses
// it correctly) -- most definitions declare "UTF-8" and this is a no-op, but a site that actually
// serves e.g. windows-1251 needs this or every non-ASCII character in its response comes out
// garbled. encodingName is looked up via the standard WHATWG/HTML encoding names (the same ones
// browsers recognize, e.g. "windows-1251", "iso-8859-1") rather than any Jackett-specific list.
func decodeBody(body []byte, encodingName string) ([]byte, error) {
	if encodingName == "" || strings.EqualFold(encodingName, "UTF-8") {
		return body, nil
	}
	enc, err := htmlindex.Get(encodingName)
	if err != nil {
		return nil, fmt.Errorf("unknown response encoding %q: %w", encodingName, err)
	}
	decoded, err := enc.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("decoding response as %q: %w", encodingName, err)
	}
	return decoded, nil
}
