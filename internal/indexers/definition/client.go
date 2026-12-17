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

	body, err := c.doRequest(ctx, method, login.Path, inputs)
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
		testBody, err := c.doRequest(ctx, http.MethodGet, login.Test.Path, nil)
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
	var all []Result
	for _, path := range c.def.Search.Paths {
		inputs, err := renderInputs(path.Inputs, templateContext{Config: c.config, Query: q})
		if err != nil {
			return nil, fmt.Errorf("rendering search inputs: %w", err)
		}

		method := strings.ToUpper(path.Method)
		if method == "" {
			method = http.MethodGet
		}

		body, err := c.doRequest(ctx, method, path.Path, inputs)
		if err != nil {
			return nil, fmt.Errorf("search request to %q: %w", path.Path, err)
		}

		results, err := parseResults(body, c.def, c.baseURL, c.config, q)
		if err != nil {
			return nil, fmt.Errorf("parsing results from %q: %w", path.Path, err)
		}
		all = append(all, results...)
	}
	return all, nil
}

func (c *Client) doRequest(ctx context.Context, method, path string, params map[string]string) ([]byte, error) {
	reqURL := c.baseURL + "/" + strings.TrimPrefix(path, "/")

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

	return body, nil
}
