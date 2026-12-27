package cardigann

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/cfsolver"
	"github.com/PuerkitoBio/goquery"
)

// Query is a search request against a definition. v1 only supports a
// free-text keyword search; per-mode params (season/ep/imdbid, ...) and
// category-based path selection are a later phase.
type Query struct {
	Keywords string
}

// Result is one row of a search response, normalized to the handful of
// fields the UI needs regardless of which site produced it.
type Result struct {
	Title    string
	Details  string
	Download string
	Size     string
	Seeders  int
	Leechers int
	Date     string
}

const defaultTimeout = 20 * time.Second

// BuildSearchURL renders the definition's first search path against q and
// resolves it against the definition's base link. Split out from Search
// so a caller that needs a non-default fetch path -- e.g. routing a
// Cloudflare-protected indexer's request through internal/cfsolver instead
// of a plain http.Client -- can fetch the URL itself and hand the response
// HTML to ParseResults.
//
// config renders def.Search.Inputs (#434), appended to the URL as query
// parameters -- unless the first path sets `method: post`, where Inputs
// instead becomes the request's body (see searchRequestBody) and plays no
// part in the URL at all.
func BuildSearchURL(def *Definition, q Query, config map[string]string) (string, error) {
	base, err := url.Parse(def.Links[0])
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: invalid base link %q: %w", def.ID, def.Links[0], err)
	}
	// Render with a placeholder so the term can be escaped to suit wherever
	// the template puts it: a path segment or the query string.
	const placeholder = "__KEYWORDS__"
	keywords := ""
	if q.Keywords != "" {
		keywords = placeholder
	}
	rendered, err := renderTemplate(def.Search.Paths[0].Path, templateContext{Keywords: keywords})
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: render search path: %w", def.ID, err)
	}
	relPath, query, hasQuery := strings.Cut(rendered, "?")
	relPath = strings.ReplaceAll(relPath, placeholder, url.PathEscape(q.Keywords))
	if hasQuery {
		relPath += "?" + strings.ReplaceAll(query, placeholder, url.QueryEscape(q.Keywords))
	}
	rel, err := url.Parse(relPath)
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: invalid rendered path %q: %w", def.ID, relPath, err)
	}
	full := base.ResolveReference(rel)
	if len(def.Search.Inputs) > 0 && searchMethod(def) != "post" {
		values := full.Query()
		rendered, err := renderSearchInputs(def, q, config)
		if err != nil {
			return "", err
		}
		for name, v := range rendered {
			values.Set(name, v)
		}
		full.RawQuery = values.Encode()
	}
	return full.String(), nil
}

// searchMethod is the first search path's declared HTTP method, defaulting
// to "get" when unset.
func searchMethod(def *Definition) string {
	if len(def.Search.Paths) == 0 || def.Search.Paths[0].Method == "" {
		return "get"
	}
	return def.Search.Paths[0].Method
}

// renderSearchInputs renders every def.Search.Inputs entry against q and
// config -- shared by BuildSearchURL (GET: appended as query parameters)
// and searchRequestBody (POST: form-encoded as the request body) so both
// use the exact same values.
func renderSearchInputs(def *Definition, q Query, config map[string]string) (map[string]string, error) {
	rendered := make(map[string]string, len(def.Search.Inputs))
	for name, tmplStr := range def.Search.Inputs {
		v, err := renderTemplate(tmplStr, templateContext{Keywords: q.Keywords, Config: config})
		if err != nil {
			return nil, fmt.Errorf("cardigann: %s: render search input %s: %w", def.ID, name, err)
		}
		rendered[name] = v
	}
	return rendered, nil
}

// searchRequestBody renders def.Search.Inputs as a form-encoded POST body
// (#434) -- a search whose method is "post" sends its parameters there
// instead of in the URL, Jackett's own mechanism for a tracker whose
// search endpoint expects POST, same as many of its login endpoints
// already do.
func searchRequestBody(def *Definition, q Query, config map[string]string) (string, error) {
	rendered, err := renderSearchInputs(def, q, config)
	if err != nil {
		return "", err
	}
	values := url.Values{}
	for name, v := range rendered {
		values.Set(name, v)
	}
	return values.Encode(), nil
}

// SearchWithLogin is Search's counterpart for a private tracker (a
// definition with a `login:` block): it signs in first using config (the
// stored credentials, keyed by each of the definition's `settings` entries
// -- typically "username"/"password"), then performs the same
// fetch-and-parse Search does over the now-authenticated client.
//
// v1 logs in fresh on every call rather than caching and reusing a session
// -- simpler and more robust than guessing a session's remaining lifetime,
// at the cost of one extra request per search. See #383.
func SearchWithLogin(ctx context.Context, def *Definition, q Query, config map[string]string, client *http.Client) ([]Result, error) {
	if client == nil {
		var err error
		client, err = NewSessionClient()
		if err != nil {
			return nil, err
		}
	} else if client.Jar == nil {
		jar, err := cookiejar.New(nil)
		if err != nil {
			return nil, fmt.Errorf("cardigann: new cookie jar: %w", err)
		}
		client.Jar = jar
	}
	if err := Login(ctx, def, client, config); err != nil {
		return nil, err
	}
	return Search(ctx, def, q, config, client)
}

// Search renders the definition's first search path, fetches it over
// plain HTTP, and parses the response into Results. Sites that block
// plain HTTP clients (most public torrent trackers sit behind Cloudflare)
// need BuildSearchURL + a cfsolver-backed fetch + ParseResults instead --
// see catalog_manual_test.go for that path.
//
// config is only used to render def.Search.Headers (#435) -- a public
// tracker that needs a static header (a Referer/X-Requested-With an
// anti-scraping check wants, typically) but has no login.Config to render
// anything from. A def.Login != nil call reaches here through
// SearchWithLogin, whose own call to Login already applied Login.Headers
// and Search.Headers together (see applyRequestHeaders in login.go) --
// applying Search.Headers again here would just double-wrap client's
// Transport harmlessly, so it's skipped in that case.
func Search(ctx context.Context, def *Definition, q Query, config map[string]string, client *http.Client) ([]Result, error) {
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	if def.Login == nil {
		if err := applySearchHeaders(def, client, config); err != nil {
			return nil, err
		}
	}

	reqURL, err := BuildSearchURL(def, q, config)
	if err != nil {
		return nil, err
	}

	var req *http.Request
	if searchMethod(def) == "post" {
		body, err := searchRequestBody(def, q, config)
		if err != nil {
			return nil, err
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, reqURL, strings.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("cardigann: %s: build request: %w", def.ID, err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, fmt.Errorf("cardigann: %s: build request: %w", def.ID, err)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: fetch %s: %w", def.ID, reqURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cardigann: %s: %s returned %s", def.ID, reqURL, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: read response: %w", def.ID, err)
	}
	if responseType(def) == "json" {
		return ParseJSONResults(def, body, config)
	}
	return ParseResults(def, string(body), config)
}

// applySearchHeaders renders def.Search.Headers against config and, if
// non-empty, wraps client.Transport (headerTransport, from login.go) so
// every request the client makes carries them -- the no-login counterpart
// to login.go's applyRequestHeaders, for a public tracker whose search
// needs a fixed header with no credentialed session at all.
func applySearchHeaders(def *Definition, client *http.Client, config map[string]string) error {
	if len(def.Search.Headers) == 0 {
		return nil
	}
	rendered := make(map[string]string, len(def.Search.Headers))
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

// responseType is the first search path's declared response format,
// defaulting to "html" (goquery/CSS selectors) when unset -- the only
// format every definition before #383 used.
func responseType(def *Definition) string {
	if len(def.Search.Paths) == 0 || def.Search.Paths[0].Response == nil || def.Search.Paths[0].Response.Type == "" {
		return "html"
	}
	return def.Search.Paths[0].Response.Type
}

// SearchViaCfsolver is Search's counterpart for a site that blocks a plain
// HTTP client behind Cloudflare: it builds the same search URL this
// definition would otherwise fetch directly, routes that single request
// through internal/cfsolver's browser-driven solver instead, and parses
// the result the same way Search does. See cfsolver's own package doc for
// how/why, and catalog_manual_test.go's TestManualCatalog1337x for this
// package's one cataloged Cloudflare-protected site — and the known,
// separately-tracked limitation where cfsolver doesn't clear its specific
// challenge variant, which this function inherits rather than works
// around (that's a cfsolver fix, not a cardigann one).
func SearchViaCfsolver(ctx context.Context, def *Definition, q Query, config map[string]string) ([]Result, error) {
	reqURL, err := BuildSearchURL(def, q, config)
	if err != nil {
		return nil, err
	}
	solved, err := cfsolver.Solve(ctx, reqURL)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: cfsolver: %w", def.ID, err)
	}
	return ParseResults(def, solved.HTML, config)
}

// ParseResults parses already-fetched response HTML into Results using the
// definition's row selector and field extraction rules. config (#432) is
// made available to a field's own text: template as .Config, alongside
// .Result -- a tracker whose download link embeds the user's own passkey
// or API key directly (e.g. 1ptbar-api.yml: "download: text:
// \"/download.php/{{ .Result.id }}/{{ .Config.passkey }}\"") needs it
// there, not just in the search path's own template.
func ParseResults(def *Definition, html string, config map[string]string) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: parse response: %w", def.ID, err)
	}

	var results []Result
	var rowErr error
	doc.Find(def.Search.Rows.Selector).EachWithBreak(func(_ int, row *goquery.Selection) bool {
		values, err := extractRow(row, def.Search.Fields, config)
		if err != nil {
			rowErr = fmt.Errorf("cardigann: %s: row %d: %w", def.ID, len(results), err)
			return false
		}
		results = append(results, resultFromValues(values))
		return true
	})
	if rowErr != nil {
		return nil, rowErr
	}
	return results, nil
}

// ParseJSONResults parses an already-fetched JSON response body into
// Results. def.Search.Rows.Selector is a dot-path to the array of result
// objects within the top-level JSON value (e.g. "torrentList", or
// "data.results" for a nested one); each field's selector is then a
// dot-path to a key within one of those objects (TorrentLeech's own
// response is flat, so none of its fields need more than one segment, but
// nesting is supported for whatever the next JSON-based site needs). This
// is deliberately simpler than a real JSONPath implementation -- no
// wildcards, filters, or array indexing beyond "the whole array" -- which
// is all v1's one JSON-based definition (TorrentLeech, #383) needs.
func ParseJSONResults(def *Definition, body []byte, config map[string]string) ([]Result, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("cardigann: %s: parse JSON response: %w", def.ID, err)
	}
	rowsValue, err := jsonPathLookup(root, def.Search.Rows.Selector)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: rows selector %q: %w", def.ID, def.Search.Rows.Selector, err)
	}
	rows, ok := rowsValue.([]any)
	if !ok {
		return nil, fmt.Errorf("cardigann: %s: rows selector %q did not select an array", def.ID, def.Search.Rows.Selector)
	}

	results := make([]Result, 0, len(rows))
	for i, row := range rows {
		obj, ok := row.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("cardigann: %s: row %d: not a JSON object", def.ID, i)
		}
		if def.Search.Rows.Attribute != "" {
			inner, ok := obj[def.Search.Rows.Attribute].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("cardigann: %s: row %d: rows.attribute %q is not an object", def.ID, i, def.Search.Rows.Attribute)
			}
			obj = inner
		}
		values, err := extractJSONRow(obj, def.Search.Fields, config)
		if err != nil {
			return nil, fmt.Errorf("cardigann: %s: row %d: %w", def.ID, i, err)
		}
		results = append(results, resultFromValues(values))
	}
	return results, nil
}

// extractJSONRow is extractRow's JSON-response counterpart: selector
// fields look up a dot-path key in the row object instead of running a CSS
// selector, text (template) fields work exactly as they do for HTML.
func extractJSONRow(row map[string]any, fields map[string]Field, config map[string]string) (map[string]string, error) {
	values := make(map[string]string, len(fields))

	for name, field := range fields {
		if field.Text != "" {
			continue
		}
		raw, found, err := jsonFieldValue(row, field.Selector)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		if !found {
			if !field.Optional {
				return nil, fmt.Errorf("field %s: no match for selector %q", name, field.Selector)
			}
			raw = field.Default
		}
		val, err := applyFilters(raw, field.Filters)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		values[name] = val
	}

	for name, field := range fields {
		if field.Text == "" {
			continue
		}
		raw, err := renderTemplate(field.Text, templateContext{Result: values, Config: config})
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		val, err := applyFilters(raw, field.Filters)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		values[name] = val
	}

	return values, nil
}

// jsonFieldValue looks up selector (a dot-path) within row and stringifies
// whatever it finds (a JSON string is used as-is; a number or bool is
// formatted; null or a missing key reports not-found).
func jsonFieldValue(row map[string]any, selector string) (value string, found bool, err error) {
	v, err := jsonPathLookup(row, selector)
	if err != nil {
		return "", false, nil
	}
	if v == nil {
		return "", false, nil
	}
	switch t := v.(type) {
	case string:
		return t, true, nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), true, nil
	case bool:
		return strconv.FormatBool(t), true, nil
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return "", false, err
		}
		return string(b), true, nil
	}
}

// jsonPathLookup walks a dot-separated path of object keys from root,
// erroring only on a structural mismatch (a path segment indexing into
// something other than a JSON object) -- a simply-missing key is left to
// the caller to treat as "not found" rather than an error. "$" (Jackett's
// own convention, e.g. zamundalife.yml) means the root value itself, for
// an API whose response body is a bare array rather than an object.
func jsonPathLookup(root any, path string) (any, error) {
	cur := root
	if path == "" || path == "$" {
		return cur, nil
	}
	for _, segment := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%q is not an object", segment)
		}
		cur = obj[segment]
	}
	return cur, nil
}

// extractRow resolves every field for one row. Selector/attribute fields
// are resolved first; text (template) fields are resolved second so they
// can reference the first pass's values via .Result.<name> -- Cardigann's
// own two-pass composition pattern. A field with no match and no
// `optional: true` fails the row; an optional one is left empty.
func extractRow(row *goquery.Selection, fields map[string]Field, config map[string]string) (map[string]string, error) {
	values := make(map[string]string, len(fields))

	for name, field := range fields {
		if field.Text != "" {
			continue
		}
		raw, found := extractSelectorField(row, field)
		if !found {
			if !field.Optional {
				return nil, fmt.Errorf("field %s: no match for selector %q", name, field.Selector)
			}
			raw = field.Default
		}
		val, err := applyFilters(raw, field.Filters)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		values[name] = val
	}

	for name, field := range fields {
		if field.Text == "" {
			continue
		}
		raw, err := renderTemplate(field.Text, templateContext{Result: values, Config: config})
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		val, err := applyFilters(raw, field.Filters)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		values[name] = val
	}

	return values, nil
}

func extractSelectorField(row *goquery.Selection, field Field) (value string, found bool) {
	sel := row
	if field.Selector != "" {
		sel = row.Find(field.Selector)
		if sel.Length() == 0 {
			return "", false
		}
	}
	if field.Attribute != "" {
		return sel.Attr(field.Attribute)
	}
	return strings.TrimSpace(sel.Text()), true
}

func resultFromValues(v map[string]string) Result {
	seeders, _ := strconv.Atoi(strings.TrimSpace(v["seeders"]))
	leechers, _ := strconv.Atoi(strings.TrimSpace(v["leechers"]))
	return Result{
		Title:    v["title"],
		Details:  v["details"],
		Download: v["download"],
		Size:     v["size"],
		Seeders:  seeders,
		Leechers: leechers,
		Date:     v["date"],
	}
}

// FetchDownloadPage fetches detailsURL with a plain, unauthenticated
// client -- the public-tracker counterpart to login.go's
// FetchAuthenticated, for a two-step download (#433, def.Download) on a
// definition with no login at all.
func FetchDownloadPage(ctx context.Context, def *Definition, detailsURL string) ([]byte, error) {
	client := &http.Client{Timeout: defaultTimeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, detailsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: build details request: %w", def.ID, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: fetch %s: %w", def.ID, detailsURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cardigann: %s: %s returned %s", def.ID, detailsURL, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: read details response: %w", def.ID, err)
	}
	return body, nil
}

// ResolveDownload extracts the real download link (a magnet URI or a
// direct .torrent URL) from an already-fetched details-page document,
// trying each of def.Download.Selectors in order until one produces a
// non-empty value -- Jackett's own "two-step download" mechanism (#433):
// a details-page link stands in for a direct one on the search results
// page, and a second selector pass over that details page finds the real
// link.
func ResolveDownload(def *Definition, html string) (string, error) {
	if def.Download == nil || len(def.Download.Selectors) == 0 {
		return "", fmt.Errorf("cardigann: %s: no download selectors defined", def.ID)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: parse details page: %w", def.ID, err)
	}
	for _, sel := range def.Download.Selectors {
		node := doc.Find(sel.Selector).First()
		if node.Length() == 0 {
			continue
		}
		raw := strings.TrimSpace(node.Text())
		if sel.Attribute != "" {
			attr, ok := node.Attr(sel.Attribute)
			if !ok {
				continue
			}
			raw = attr
		}
		val, err := applyFilters(raw, sel.Filters)
		if err != nil {
			return "", fmt.Errorf("cardigann: %s: download selector: %w", def.ID, err)
		}
		if val != "" {
			return val, nil
		}
	}
	return "", fmt.Errorf("cardigann: %s: no download selector matched the details page", def.ID)
}
