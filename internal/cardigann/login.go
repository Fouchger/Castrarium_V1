package cardigann

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// NewSessionClient returns an http.Client with an empty cookie jar --
// Login's session cookie is useless without one, so Search(WithLogin)
// always passes a client with a Jar through to Login.
func NewSessionClient() (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("cardigann: new cookie jar: %w", err)
	}
	return &http.Client{Timeout: defaultTimeout, Jar: jar}, nil
}

// FetchAuthenticated signs in to def's private tracker (as SearchWithLogin
// does) and then fetches downloadURL over that same session, returning the
// response body's raw bytes. This is the download-proxy's own building
// block (#384): a release's download link from a login-gated indexer needs
// the site's session to actually fetch, which the download client (and so
// a plain AddTorrent-by-URL) doesn't have.
func FetchAuthenticated(ctx context.Context, def *Definition, config map[string]string, downloadURL string) ([]byte, error) {
	client, err := NewSessionClient()
	if err != nil {
		return nil, err
	}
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
// It fetches login.path, locates login.form (a CSS selector for the sign-in
// <form>) to find the real POST target, submits login.inputs rendered
// against config, then checks the response -- and login.test, if set --
// against login.error's failure selectors before declaring success.
func Login(ctx context.Context, def *Definition, client *http.Client, config map[string]string) error {
	if def.Login == nil {
		return nil
	}
	if client.Jar == nil {
		return fmt.Errorf("cardigann: %s: login requires a client with a cookie jar", def.ID)
	}
	base, err := url.Parse(def.Links[0])
	if err != nil {
		return fmt.Errorf("cardigann: %s: invalid base link %q: %w", def.ID, def.Links[0], err)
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
	if action, ok := form.Attr("action"); ok && action != "" {
		postURL, err = resolveRelative(loginPageURL, action)
		if err != nil {
			return fmt.Errorf("cardigann: %s: invalid login form action %q: %w", def.ID, action, err)
		}
	}

	values := url.Values{}
	for name, tmplStr := range def.Login.Inputs {
		rendered, err := renderTemplate(tmplStr, templateContext{Config: config})
		if err != nil {
			return fmt.Errorf("cardigann: %s: render login input %s: %w", def.ID, name, err)
		}
		values.Set(name, rendered)
	}
	for name, si := range def.Login.SelectorInputs {
		sel := doc.Find(si.Selector).First()
		if sel.Length() == 0 {
			return fmt.Errorf("cardigann: %s: login selectorinput %s: selector %q not found on %s", def.ID, name, si.Selector, loginPageURL)
		}
		if si.Attribute != "" {
			v, _ := sel.Attr(si.Attribute)
			values.Set(name, v)
		} else {
			values.Set(name, strings.TrimSpace(sel.Text()))
		}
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
