package cardigann

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"

	"github.com/Fouchger/Castrarium/internal/indexerproxy"
	"github.com/PuerkitoBio/goquery"
)

// NewSessionClient returns an http.Client with an empty cookie jar --
// Login's session cookie is useless without one, so Search(WithLogin)
// always passes a client with a Jar through to Login. proxy (#349), when
// non-nil, routes every request this client makes through it; nil keeps
// the direct connection Search(WithLogin) always used before #349.
func NewSessionClient(proxy *indexerproxy.Config) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("cardigann: new cookie jar: %w", err)
	}
	transport, err := proxy.Transport()
	if err != nil {
		return nil, fmt.Errorf("cardigann: %w", err)
	}
	return &http.Client{Timeout: DefaultTimeout, Jar: jar, Transport: transport}, nil
}

// FetchAuthenticated signs in to def's private tracker (as SearchWithLogin
// does) and then fetches downloadURL over that same session, returning the
// response body's raw bytes. This is the download-proxy's own building
// block (#384): a release's download link from a login-gated indexer needs
// the site's session to actually fetch, which the download client (and so
// a plain AddTorrent-by-URL) doesn't have. proxy (#211/#349) is the same
// indexer proxy the search request itself used, if any -- a tracker
// blocked at the IP-reputation level blocks this grab-time fetch just as
// much as the search that found it.
func FetchAuthenticated(ctx context.Context, def *Definition, config map[string]string, downloadURL string, proxy *indexerproxy.Config) ([]byte, error) {
	client, err := NewSessionClient(proxy)
	if err != nil {
		return nil, err
	}
	applyCertPins(client, def)
	if err := Login(ctx, def, client, config); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: build download request: %w", def.ID, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: fetch %s: %w", def.ID, downloadURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cardigann: %s: %s returned %s", def.ID, downloadURL, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: read download response: %w", def.ID, err)
	}
	return body, nil
}

// Login signs in to def's private tracker (def.Login must be non-nil) using
// credentials from config, keyed by each of the definition's `settings`
// entries (typically "username"/"password"). The resulting session cookies
// land in client.Jar, which must not be nil -- see NewSessionClient.
//
// If login.headers or search.headers are set (an API-key tracker, usually
// UNIT3D-based -- see aither-api.yml, #352 batch 8), they're rendered
// against config and attached to every request client makes from here on,
// via its Transport -- login included, since an API-key site's own login
// probe needs the same header to succeed.
//
// With a login.form, it fetches login.path, locates the form (a CSS
// selector for the sign-in <form>) to find the real POST target, submits
// login.inputs rendered against config, then checks the response -- and
// login.test, if set -- against login.error's failure selectors before
// declaring success. Without a form (the API-key case), it does a plain GET
// at login.path instead and runs the same error/test checks against that.
func Login(ctx context.Context, def *Definition, client *http.Client, config map[string]string) error {
	if def.Login == nil {
		return nil
	}
	if client.Jar == nil {
		return fmt.Errorf("cardigann: %s: login requires a client with a cookie jar", def.ID)
	}
	if err := applyRequestHeaders(def, client, config); err != nil {
		return err
	}
	base, err := url.Parse(def.Links[0])
	if err != nil {
		return fmt.Errorf("cardigann: %s: invalid base link %q: %w", def.ID, def.Links[0], err)
	}
	if len(def.Login.Cookies) > 0 {
		cookies := make([]*http.Cookie, 0, len(def.Login.Cookies))
		for _, raw := range def.Login.Cookies {
			name, value, ok := strings.Cut(raw, "=")
			if !ok {
				return fmt.Errorf("cardigann: %s: invalid login cookie %q, want name=value", def.ID, raw)
			}
			cookies = append(cookies, &http.Cookie{Name: name, Value: value})
		}
		client.Jar.SetCookies(base, cookies)
	}
	if def.Login.Form == "" {
		switch def.Login.Method {
		case "post":
			return loginViaPost(ctx, def, client, base, config)
		case "cookie":
			return loginViaCookie(ctx, def, client, base, config)
		default:
			return loginViaGet(ctx, def, client, base, config)
		}
	}

	loginPageURL, err := resolveRelative(base, def.Login.Path)
	if err != nil {
		return fmt.Errorf("cardigann: %s: invalid login path %q: %w", def.ID, def.Login.Path, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginPageURL.String(), nil)
	if err != nil {
		return fmt.Errorf("cardigann: %s: build login page request: %w", def.ID, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cardigann: %s: fetch login page: %w", def.ID, err)
	}
	defer resp.Body.Close()
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return fmt.Errorf("cardigann: %s: parse login page: %w", def.ID, err)
	}

	form := doc.Find(def.Login.Form).First()
	if form.Length() == 0 {
		return fmt.Errorf("cardigann: %s: login form %q not found on %s", def.ID, def.Login.Form, loginPageURL)
	}
	postURL := loginPageURL
	if def.Login.SubmitPath != "" {
		postURL, err = resolveRelative(loginPageURL, def.Login.SubmitPath)
		if err != nil {
			return fmt.Errorf("cardigann: %s: invalid login submitpath %q: %w", def.ID, def.Login.SubmitPath, err)
		}
	} else if action, ok := form.Attr("action"); ok && action != "" {
		postURL, err = resolveRelative(loginPageURL, action)
		if err != nil {
			return fmt.Errorf("cardigann: %s: invalid login form action %q: %w", def.ID, action, err)
		}
	}

	values := url.Values{}
	for key, tmplStr := range def.Login.Inputs {
		rendered, err := renderTemplate(tmplStr, templateContext{Config: config})
		if err != nil {
			return fmt.Errorf("cardigann: %s: render login input %s: %w", def.ID, key, err)
		}
		name := key
		if def.Login.Selectors {
			name, err = resolveLoginInputName(form, key)
			if err != nil {
				return fmt.Errorf("cardigann: %s: %w", def.ID, err)
			}
		}
		values.Set(name, rendered)
	}
	for name, si := range def.Login.SelectorInputs {
		sel := doc.Find(si.Selector).First()
		if sel.Length() == 0 {
			return fmt.Errorf("cardigann: %s: login selectorinput %s: selector %q not found on %s", def.ID, name, si.Selector, loginPageURL)
		}
		var raw string
		if si.Attribute != "" {
			raw, _ = sel.Attr(si.Attribute)
		} else {
			raw = strings.TrimSpace(sel.Text())
		}
		v, err := applyFilters(raw, si.Filters)
		if err != nil {
			return fmt.Errorf("cardigann: %s: login selectorinput %s: %w", def.ID, name, err)
		}
		values.Set(name, v)
	}

	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL.String(), strings.NewReader(values.Encode()))
	if err != nil {
		return fmt.Errorf("cardigann: %s: build login request: %w", def.ID, err)
	}
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	postResp, err := client.Do(postReq)
	if err != nil {
		return fmt.Errorf("cardigann: %s: submit login: %w", def.ID, err)
	}
	defer postResp.Body.Close()
	body, err := io.ReadAll(postResp.Body)
	if err != nil {
		return fmt.Errorf("cardigann: %s: read login response: %w", def.ID, err)
	}

	if err := checkLoginErrors(def, string(body)); err != nil {
		return err
	}
	if def.Login.Test != nil {
		if err := verifyLoginSession(ctx, def, client, base); err != nil {
			return err
		}
	}
	return nil
}

// loginViaGet is Login's counterpart for an API-key tracker (no
// login.form): it fetches login.path -- with the session's header already
// attached by applyRequestHeaders, and login.inputs (if any) rendered
// against config as query parameters, for a tracker whose API key travels
// in the URL instead (czteam-api.yml's `passkey`, #352 batch 12) -- and
// runs the same login.error/login.test checks a form login does. There's
// no session cookie to set: client.Jar stays empty, and every later
// request authenticates the same way.
func loginViaGet(ctx context.Context, def *Definition, client *http.Client, base *url.URL, config map[string]string) error {
	loginURL, err := resolveRelative(base, def.Login.Path)
	if err != nil {
		return fmt.Errorf("cardigann: %s: invalid login path %q: %w", def.ID, def.Login.Path, err)
	}
	if len(def.Login.Inputs) > 0 {
		q := loginURL.Query()
		for name, tmplStr := range def.Login.Inputs {
			rendered, err := renderTemplate(tmplStr, templateContext{Config: config})
			if err != nil {
				return fmt.Errorf("cardigann: %s: render login input %s: %w", def.ID, name, err)
			}
			q.Set(name, rendered)
		}
		loginURL.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginURL.String(), nil)
	if err != nil {
		return fmt.Errorf("cardigann: %s: build login request: %w", def.ID, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cardigann: %s: fetch login %s: %w", def.ID, loginURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("cardigann: %s: read login response: %w", def.ID, err)
	}
	if err := checkLoginErrors(def, string(body)); err != nil {
		return err
	}
	if def.Login.Test != nil {
		if err := verifyLoginSession(ctx, def, client, base); err != nil {
			return err
		}
	}
	return nil
}

// loginViaCookie is Login's counterpart for a tracker whose session is a raw
// cookie string the user captures from their own browser and pastes into a
// settings field (e.g. 1ptbar.yml: "using cookie method because site does a
// JS call to API/Challenge via JQuery to load response parm required for
// takelogin.php") -- no login request is ever made; login.inputs (rendered
// against config, normally a single `cookie` entry) are parsed as a raw
// "name1=value1; name2=value2" Cookie header and set directly on the
// session's jar, the same way login.Cookies presets a literal cookie before
// the login page is fetched (see the Cookies handling above Login's own
// form/method dispatch). login.test, if set, still runs to confirm the
// pasted cookie actually works.
func loginViaCookie(ctx context.Context, def *Definition, client *http.Client, base *url.URL, config map[string]string) error {
	for name, tmplStr := range def.Login.Inputs {
		rendered, err := renderTemplate(tmplStr, templateContext{Config: config})
		if err != nil {
			return fmt.Errorf("cardigann: %s: render login input %s: %w", def.ID, name, err)
		}
		cookies, err := parseCookieHeader(rendered)
		if err != nil {
			return fmt.Errorf("cardigann: %s: login input %s: %w", def.ID, name, err)
		}
		client.Jar.SetCookies(base, cookies)
	}
	if def.Login.Test != nil {
		if err := verifyLoginSession(ctx, def, client, base); err != nil {
			return err
		}
	}
	return nil
}

// parseCookieHeader splits a raw "name1=value1; name2=value2" Cookie header
// value into individual cookies, reusing net/http's own Cookie-header
// parser (http.Request.Cookies) instead of hand-rolling split-on-semicolon.
func parseCookieHeader(raw string) ([]*http.Cookie, error) {
	req := &http.Request{Header: http.Header{"Cookie": {raw}}}
	cookies := req.Cookies()
	if len(cookies) == 0 && strings.TrimSpace(raw) != "" {
		return nil, fmt.Errorf("no valid cookie pairs found in %q", raw)
	}
	return cookies, nil
}

// loginViaPost is Login's counterpart for a definition with no login.form:
// rather than fetching login.path first to locate a sign-in form, it POSTs
// login.inputs (rendered against config) straight to login.path -- for
// sites simple enough to need no page-scraped value (a CSRF token, say)
// before the credentials POST.
func loginViaPost(ctx context.Context, def *Definition, client *http.Client, base *url.URL, config map[string]string) error {
	postURL, err := resolveRelative(base, def.Login.Path)
	if err != nil {
		return fmt.Errorf("cardigann: %s: invalid login path %q: %w", def.ID, def.Login.Path, err)
	}
	values := url.Values{}
	for name, tmplStr := range def.Login.Inputs {
		rendered, err := renderTemplate(tmplStr, templateContext{Config: config})
		if err != nil {
			return fmt.Errorf("cardigann: %s: render login input %s: %w", def.ID, name, err)
		}
		values.Set(name, rendered)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL.String(), strings.NewReader(values.Encode()))
	if err != nil {
		return fmt.Errorf("cardigann: %s: build login request: %w", def.ID, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cardigann: %s: submit login: %w", def.ID, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("cardigann: %s: read login response: %w", def.ID, err)
	}
	if err := checkLoginErrors(def, string(body)); err != nil {
		return err
	}
	if def.Login.Test != nil {
		if err := verifyLoginSession(ctx, def, client, base); err != nil {
			return err
		}
	}
	return nil
}

// applyRequestHeaders renders def.Login.Headers and def.Search.Headers
// against config (Search's taking precedence on a name both set) and, if
// either is non-empty, wraps client.Transport so every request the client
// makes from here on -- login, search, and an authenticated download fetch
// alike -- carries them.
func applyRequestHeaders(def *Definition, client *http.Client, config map[string]string) error {
	if len(def.Login.Headers) == 0 && len(def.Search.Headers) == 0 {
		return nil
	}
	rendered := make(map[string]string, len(def.Login.Headers)+len(def.Search.Headers))
	for name, vals := range def.Login.Headers {
		if len(vals) == 0 {
			continue
		}
		v, err := renderTemplate(vals[0], templateContext{Config: config})
		if err != nil {
			return fmt.Errorf("cardigann: %s: render login header %s: %w", def.ID, name, err)
		}
		rendered[name] = v
	}
	for name, vals := range def.Search.Headers {
		if len(vals) == 0 {
			continue
		}
		v, err := renderTemplate(vals[0], templateContext{Config: config})
		if err != nil {
			return fmt.Errorf("cardigann: %s: render search header %s: %w", def.ID, name, err)
		}
		rendered[name] = v
	}
	client.Transport = &headerTransport{base: client.Transport, headers: rendered}
	return nil
}

// headerTransport sets a fixed set of headers on every request before
// delegating to the wrapped RoundTripper (http.DefaultTransport if nil).
type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for name, value := range t.headers {
		req.Header.Set(name, value)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

// resolveLoginInputName finds, within form, the element selector selects
// and returns its own `name` attribute -- the real POST field name to
// submit under, for a definition whose login.selectors: true means its
// Inputs keys are CSS selectors rather than literal field names (#436),
// used when a site randomizes/obfuscates its login form's field names.
func resolveLoginInputName(form *goquery.Selection, selector string) (string, error) {
	el := form.Find(selector).First()
	if el.Length() == 0 {
		return "", fmt.Errorf("login input selector %q not found in the login form", selector)
	}
	name, ok := el.Attr("name")
	if !ok || name == "" {
		return "", fmt.Errorf("login input selector %q matched an element with no name attribute", selector)
	}
	return name, nil
}

// checkLoginErrors reports the first login.error entry whose selector
// matches the login response as a failure, using its fixed message if set
// or the matched element's own text otherwise.
func checkLoginErrors(def *Definition, html string) error {
	if len(def.Login.Error) == 0 {
		return nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	for _, le := range def.Login.Error {
		sel := doc.Find(le.Selector)
		if sel.Length() == 0 {
			continue
		}
		msg := le.Message.Text
		if msg == "" {
			msg = strings.TrimSpace(sel.First().Text())
		}
		return fmt.Errorf("cardigann: %s: login failed: %s", def.ID, msg)
	}
	return nil
}

// verifyLoginSession confirms the session client now carries is actually
// signed in, by fetching login.test.path and checking login.test.selector
// is present.
func verifyLoginSession(ctx context.Context, def *Definition, client *http.Client, base *url.URL) error {
	testURL, err := resolveRelative(base, def.Login.Test.Path)
	if err != nil {
		return fmt.Errorf("cardigann: %s: invalid login test path %q: %w", def.ID, def.Login.Test.Path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, testURL.String(), nil)
	if err != nil {
		return fmt.Errorf("cardigann: %s: build login test request: %w", def.ID, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cardigann: %s: fetch login test page: %w", def.ID, err)
	}
	defer resp.Body.Close()
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return fmt.Errorf("cardigann: %s: parse login test page: %w", def.ID, err)
	}
	if doc.Find(def.Login.Test.Selector).Length() == 0 {
		return fmt.Errorf("cardigann: %s: login did not take effect (session check failed)", def.ID)
	}
	return nil
}

func resolveRelative(base *url.URL, ref string) (*url.URL, error) {
	rel, err := url.Parse(ref)
	if err != nil {
		return nil, err
	}
	return base.ResolveReference(rel), nil
}
