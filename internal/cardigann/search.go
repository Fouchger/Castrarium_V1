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
	"github.com/Fouchger/Castrarium/internal/indexerproxy"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/encoding/htmlindex"
)

// Query is a search request against a definition. Categories, the
// caller's selected Torznab category ids, do double duty: as of #442
// they're available to a search.inputs template as `.Categories`
// (Jackett's own convention for a multi-value filter built with
// `{{ range .Categories }}...{{ end }}`, see rawSearchInputKey), and as of
// #350 they also pick which of def.Search.Paths to use, via
// selectSearchPaths, so a definition with endpoints specific to a category
// no longer has to branch on .Categories inside one shared template just
// to reach the right one.
//
// SearchParams (#350) carries the embedded Mode/Season/Ep/IMDBID/TVDBID
// fields: Castrarium's own Torznab-facing API (internal/httpapi's feed
// handler, internal/grabber's Torznab proxy) now parses and forwards an
// external tvsearch/movie-style client's own query parameters this far, so
// a search.inputs template (or a future per-path template) can read them
// as `.Season`/`.Ep`/`.IMDBID`/`.TVDBID` -- see templateContext. A caller
// that has none (most do not) leaves SearchParams at its zero value.
type Query struct {
	Keywords   string
	Categories []int
	indexers.SearchParams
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

const DefaultTimeout = 20 * time.Second

// BuildSearchURL renders the first of the search paths selectSearchPaths
// picks for q's categories against q and resolves it against the
// definition's base link. Split out from Search so a caller that needs a
// non-default fetch path -- e.g. routing a Cloudflare-protected indexer's
// request through internal/cfsolver instead of a plain http.Client -- can
// fetch the URL itself and hand the response HTML to ParseResults.
//
// A query matching more than one path is Search's and SearchViaCfsolver's
// concern (searchAcrossPaths fans out across all of them, see #350's
// tracking comment); BuildSearchURL only ever renders one, same as before
// that existed -- callers that need every matching path's own URL use
// buildSearchURLForPath directly, one path at a time.
func BuildSearchURL(def *Definition, q Query, config map[string]string) (string, error) {
	return buildSearchURLForPath(def, selectSearchPath(def, q.Categories), q, config)
}

// buildSearchURLForPath is BuildSearchURL's single-path implementation,
// taking path explicitly instead of resolving it from q.Categories itself
// -- what searchAcrossPaths' fan-out needs: the same rendering logic, run
// once per matching path.
//
// config is available to path's own template as .Config (#531, e.g.
// TorrentLeech's Sort/Order settings living in the path itself), and
// renders path's own effective search.inputs (#434, #350), appended to the
// URL as query parameters -- unless path sets `method: post`, where Inputs
// instead becomes the request's body (see searchRequestBody) and plays no
// part in the URL at all.
func buildSearchURLForPath(def *Definition, path SearchPath, q Query, config map[string]string) (string, error) {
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
	// .Config is set here too (not just for renderSearchInputs' query
	// params) so a path whose sort/order live in the path itself, not a
	// query parameter -- TorrentLeech's own JSON endpoint, see its own
	// catalog YAML (#531) -- can still reference .Config.<name>.
	pathCtx := templateContextOf(q, keywords)
	pathCtx.Config = config
	rendered, err := renderTemplate(path.Path, pathCtx)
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
	inputs := effectiveSearchInputs(def, path)
	if len(inputs) > 0 && searchMethod(path) != "post" {
		values := full.Query()
		rendered, err := renderSearchInputs(inputs, q, config)
		if err != nil {
			return "", fmt.Errorf("cardigann: %s: %w", def.ID, err)
		}
		raw := rendered[rawSearchInputKey]
		delete(rendered, rawSearchInputKey)
		for name, v := range rendered {
			values.Set(name, v)
		}
		full.RawQuery = appendRawQuery(values.Encode(), raw)
	}
	return full.String(), nil
}

// effectiveSearchInputs resolves path's own search.inputs against the
// search-level SearchBlock.Inputs, following Jackett's own `inheritinputs`
// convention (#350, confirmed against
// https://github.com/Jackett/Jackett/wiki/Definition-format#search):
// default (path.InheritInputs nil, i.e. unset) is true, meaning the
// search-level Inputs are the base and path.Inputs is laid on top, adding
// new keys and overriding same-named ones; explicitly false drops the
// search-level Inputs entirely and uses path.Inputs alone. A path with no
// Inputs of its own is unaffected either way -- it's just the search-level
// map, same as every definition before #350.
func effectiveSearchInputs(def *Definition, path SearchPath) map[string]string {
	if len(path.Inputs) == 0 {
		return def.Search.Inputs
	}
	if path.InheritInputs != nil && !*path.InheritInputs {
		return path.Inputs
	}
	merged := make(map[string]string, len(def.Search.Inputs)+len(path.Inputs))
	for k, v := range def.Search.Inputs {
		merged[k] = v
	}
	for k, v := range path.Inputs {
		merged[k] = v
	}
	return merged
}

// selectSearchPath is selectSearchPaths' single-path counterpart, for a
// caller that only ever wants one (BuildSearchURL, and anywhere else that
// predates #350's multi-path fan-out) -- the first of selectSearchPaths'
// matches, same path it always picked before that existed.
func selectSearchPath(def *Definition, categories []int) SearchPath {
	return selectSearchPaths(def, categories)[0]
}

// selectSearchPaths picks every one of def.Search.Paths that matches the
// caller's requested categories -- see SearchPath's own doc comment for
// the `categories:`/negation convention this follows. Each path's own
// listed ids are resolved to the standard Torznab ids they map to (the
// same translation definitionCategoryIDs does for a result's own
// category, just run in the other direction) before being compared
// against categories with indexers.MatchesCategories, tried both ways
// round, so a caller asking for a parent category (e.g. TV) still matches
// a path scoped to one of its children, and vice versa.
//
// Every scoped path that matches is returned -- real Cardigann/Jackett's
// own mixed-category fan-out (#350): a query whose requested categories
// span more than one of the definition's paths runs against all of them
// (searchAcrossPaths merges the results). A path with no `categories:` at
// all is a catch-all, used only once no scoped path matched at all; with
// no requested categories, or none of them matching any scoped path, the
// first catch-all path is used alone, falling back to Paths[0] alone --
// today's only behavior, so a definition with a single, unscoped path
// (every one in the catalog as of #350) always gets exactly that one path
// back, unaffected either way.
func selectSearchPaths(def *Definition, categories []int) []SearchPath {
	var matched []SearchPath
	var fallback *SearchPath
	for i := range def.Search.Paths {
		path := &def.Search.Paths[i]
		ids, negate := searchPathCategoryIDs(def, *path)
		if len(ids) == 0 {
			if fallback == nil {
				fallback = path
			}
			continue
		}
		if len(categories) == 0 {
			continue
		}
		isMatch := indexers.MatchesCategories(ids, categories) || indexers.MatchesCategories(categories, ids)
		if isMatch != negate {
			matched = append(matched, *path)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	if fallback != nil {
		return []SearchPath{*fallback}
	}
	if len(def.Search.Paths) > 0 {
		return []SearchPath{def.Search.Paths[0]}
	}
	return []SearchPath{{}}
}

// searchPathCategoryIDs resolves one search path's own `categories:` list
// to the standard Torznab ids its entries map to, plus whether the list is
// negated (a leading "!" entry, per Cardigann's own convention). An id
// with no matching categorymappings entry is skipped -- there's nothing
// meaningful to compare it against.
func searchPathCategoryIDs(def *Definition, path SearchPath) (ids []int, negate bool) {
	cats := path.Categories
	if len(cats) > 0 && cats[0] == "!" {
		negate = true
		cats = cats[1:]
	}
	for _, c := range cats {
		if id := trackerCategoryStandardID(def, c); id != 0 {
			ids = append(ids, id)
		}
	}
	return ids, negate
}

// trackerCategoryStandardID is definitionCategoryIDs' (internal/httpapi)
// single-id counterpart: the standard Torznab id that one of the
// definition's own categorymappings entries (by its own `id`) maps to, or
// 0 if trackerID names none of them.
func trackerCategoryStandardID(def *Definition, trackerID string) int {
	for _, m := range def.Caps.CategoryMappings {
		if m.ID == trackerID {
			return indexers.CategoryID(m.Cat)
		}
	}
	return 0
}

// rawSearchInputKey is Jackett's own convention for a search.inputs entry
// whose rendered value is appended to the query string/POST body
// unescaped and as-is, rather than URL-encoded as one key=value pair --
// the only way to repeat a key, e.g. "fid[]=3&fid[]=18" for several
// selected categories at once (#442, opensharing.yml: `{{ range
// .Categories }}&fid[]={{.}}{{end}}`).
const rawSearchInputKey = "$raw"

// appendRawQuery joins an already-encoded query string with raw (already
// in "a=b&c=d" form, not re-escaped) -- either side may be empty.
func appendRawQuery(encoded, raw string) string {
	raw = strings.Trim(raw, "&")
	switch {
	case raw == "":
		return encoded
	case encoded == "":
		return raw
	default:
		return encoded + "&" + raw
	}
}

// searchMethod is path's declared HTTP method, defaulting to "get" when
// unset.
func searchMethod(path SearchPath) string {
	if path.Method == "" {
		return "get"
	}
	return path.Method
}

// templateContextOf builds the templateContext common to every search
// template (a path, or a search.inputs entry) from q and config --
// keywords is the already-placeholder-substituted (or, for an inputs
// entry, the real) keyword value to render with, since BuildSearchURL's
// path rendering and renderSearchInputs need different handling of it (a
// path needs the __KEYWORDS__ placeholder so it can be escaped per
// destination; an inputs entry just wants q.Keywords directly).
func templateContextOf(q Query, keywords string) templateContext {
	return templateContext{
		Keywords:   keywords,
		Categories: q.Categories,
		Mode:       q.Mode,
		Season:     q.Season,
		Ep:         q.Ep,
		IMDBID:     q.IMDBID,
		TVDBID:     q.TVDBID,
	}
}

// renderSearchInputs renders every entry of inputs (effectiveSearchInputs'
// result: a path's own search.inputs merged with/replacing the
// search-level ones, #350) against q and config -- shared by
// buildSearchURLForPath (GET: appended as query parameters) and
// searchRequestBody (POST: form-encoded as the request body) so both use
// the exact same values.
func renderSearchInputs(inputs map[string]string, q Query, config map[string]string) (map[string]string, error) {
	rendered := make(map[string]string, len(inputs))
	for name, tmplStr := range inputs {
		ctx := templateContextOf(q, q.Keywords)
		ctx.Config = config
		v, err := renderTemplate(tmplStr, ctx)
		if err != nil {
			return nil, fmt.Errorf("render search input %s: %w", name, err)
		}
		rendered[name] = v
	}
	return rendered, nil
}

// searchRequestBody renders path's effective search.inputs (#434, #350) as
// a form-encoded POST body -- a search whose method is "post" sends its
// parameters there instead of in the URL, Jackett's own mechanism for a
// tracker whose search endpoint expects POST, same as many of its login
// endpoints already do.
func searchRequestBody(def *Definition, path SearchPath, q Query, config map[string]string) (string, error) {
	rendered, err := renderSearchInputs(effectiveSearchInputs(def, path), q, config)
	if err != nil {
		return "", fmt.Errorf("cardigann: %s: %w", def.ID, err)
	}
	raw := rendered[rawSearchInputKey]
	delete(rendered, rawSearchInputKey)
	values := url.Values{}
	for name, v := range rendered {
		values.Set(name, v)
	}
	return appendRawQuery(values.Encode(), raw), nil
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
		client, err = NewSessionClient(nil)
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
	applyCertPins(client, def)
	if err := Login(ctx, def, client, config); err != nil {
		return nil, err
	}
	return Search(ctx, def, q, config, client)
}

// SearchWithLoginViaCfsolver is SearchWithLogin's counterpart for a
// private tracker that also sits behind Cloudflare (#438): the login POST
// itself needs to clear the challenge first, not just the later search
// request. It solves the challenge once against the site's base link,
// seeds an http.Client's cookie jar with the resulting cf_clearance
// cookies (plus the browser User-Agent cfsolver used to earn them --
// Cloudflare checks the two together), then runs the normal Login +
// Search over that same client, so the challenge-solve cookies and the
// login-set session cookie end up reused together, same as Jackett's own
// FlareSolverr-backed engine does.
func SearchWithLoginViaCfsolver(ctx context.Context, def *Definition, q Query, config map[string]string, proxy *indexerproxy.Config) ([]Result, error) {
	base, err := url.Parse(def.Links[0])
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: invalid base link %q: %w", def.ID, def.Links[0], err)
	}
	solved, err := cfsolver.Solve(ctx, base.String(), proxy, cfsolver.Options{Certificates: def.Certificates})
	if err != nil {
		// cfsolver.Solve's error already starts with "cfsolver:" -- don't add a second one.
		return nil, fmt.Errorf("cardigann: %s: %w", def.ID, err)
	}
	client, err := NewSessionClient(proxy)
	if err != nil {
		return nil, err
	}
	applyCertPins(client, def)
	client.Jar.SetCookies(base, solved.Cookies)
	if solved.UserAgent != "" {
		client.Transport = &headerTransport{base: client.Transport, headers: map[string]string{"User-Agent": solved.UserAgent}}
	}
	if err := Login(ctx, def, client, config); err != nil {
		return nil, err
	}
	return Search(ctx, def, q, config, client)
}

// Search fetches and parses every search path selectSearchPaths picks for
// q's categories over plain HTTP, merging their results when there's more
// than one (#350's fan-out, via searchAcrossPaths). Sites that block plain
// HTTP clients (most public torrent trackers sit behind Cloudflare) need
// BuildSearchURL + a cfsolver-backed fetch + ParseResults instead -- see
// catalog_manual_test.go for that path.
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
		client = &http.Client{Timeout: DefaultTimeout}
	}
	applyCertPins(client, def)
	if def.Login == nil {
		if err := applySearchHeaders(def, client, config); err != nil {
			return nil, err
		}
	}
	return searchAcrossPaths(def, q.Categories, func(path SearchPath) ([]Result, error) {
		return searchOnePath(ctx, def, path, q, config, client)
	})
}

// searchOnePath is Search's single-path fetch-and-parse step: build path's
// own URL/request, run it over client, and parse the response according
// to path's own declared method/response type. Shared by Search's fan-out
// (searchAcrossPaths calls this once per matching path) so a multi-path
// search and a single-path one go through the exact same request logic.
func searchOnePath(ctx context.Context, def *Definition, path SearchPath, q Query, config map[string]string, client *http.Client) ([]Result, error) {
	reqURL, err := buildSearchURLForPath(def, path, q, config)
	if err != nil {
		return nil, err
	}

	var req *http.Request
	if searchMethod(path) == "post" {
		body, err := searchRequestBody(def, path, q, config)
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
	body, err = decodeBody(def, body)
	if err != nil {
		return nil, err
	}
	switch responseType(path) {
	case "json":
		return ParseJSONResults(def, body, config)
	case "xml":
		return ParseXMLResults(def, body, config)
	default:
		return ParseResults(def, string(body), config)
	}
}

// searchAcrossPaths selects every search path matching categories and
// fetches each via fetchOne, merging their results -- Cardigann/Jackett's
// own mixed-category fan-out (#350): a query whose requested categories
// belong to more than one of the definition's search.paths entries is run
// against every one of them instead of just the first that matches,
// rather than silently dropping the rest the way a single-path-only
// engine would.
//
// A query that resolves to exactly one path (every definition in the
// catalog today, and any mixed-category one whose requested categories
// all happen to land on the same path) calls fetchOne once directly and
// returns its result/error unchanged -- no behavior change for the common
// case this fan-out didn't exist to handle.
//
// A multi-path fan-out tolerates one path's request failing (continues
// with the rest, Jackett's own behavior) and only reports an error if
// every path failed, in which case that's the last path's own error,
// since there'd otherwise be nothing a caller could act on from several
// unrelated failures at once. Successful paths' results are merged in
// path order and deduplicated by resultDedupeKey -- two paths covering
// overlapping categories (realistically: a scoped path alongside a
// catch-all, though selectSearchPaths never returns both together today)
// can otherwise list the exact same release twice.
func searchAcrossPaths(def *Definition, categories []int, fetchOne func(path SearchPath) ([]Result, error)) ([]Result, error) {
	paths := selectSearchPaths(def, categories)
	if len(paths) == 1 {
		return fetchOne(paths[0])
	}
	var merged []Result
	seen := make(map[string]bool)
	var lastErr error
	anyOK := false
	for _, path := range paths {
		results, err := fetchOne(path)
		if err != nil {
			lastErr = err
			continue
		}
		anyOK = true
		for _, r := range results {
			key := resultDedupeKey(r)
			if seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, r)
		}
	}
	if !anyOK {
		return nil, lastErr
	}
	return merged, nil
}

// resultDedupeKey identifies a Result for searchAcrossPaths' merge: its
// Details (info/details) URL when it has one -- the canonical identity a
// tracker gives one release -- else its Download URL, else its title and
// size together (the only fields left that distinguish one release from
// another with neither of the first two).
func resultDedupeKey(r Result) string {
	if r.Details != "" {
		return r.Details
	}
	if r.Download != "" {
		return r.Download
	}
	return r.Title + "\x00" + r.Size
}

// decodeBody transcodes body to UTF-8 using the definition's own
// `encoding:` field (#441) when it names anything other than UTF-8 --
// without this, a site like a Cyrillic windows-1251 tracker comes
// through as mojibake, since this engine's HTML/JSON parsing otherwise
// assumes UTF-8 throughout. htmlindex covers every charset name the
// WHATWG encoding standard (and so Jackett's own `encoding:` values)
// uses, not just the single-byte ones.
func decodeBody(def *Definition, body []byte) ([]byte, error) {
	enc := strings.TrimSpace(def.Encoding)
	if enc == "" || strings.EqualFold(enc, "utf-8") || strings.EqualFold(enc, "utf8") {
		return body, nil
	}
	e, err := htmlindex.Get(enc)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: unknown encoding %q: %w", def.ID, enc, err)
	}
	decoded, err := e.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("cardigann: %s: decode %s response: %w", def.ID, enc, err)
	}
	return decoded, nil
}

// applySearchHeaders renders def.Search.Headers against config and, if
// non-empty, wraps client.Transport (headerTransport, from login.go) so
// every request the client makes carries them -- the no-login counterpart
// to login.go's applyRequestHeaders, for a public tracker whose search
// needs a fixed header with no credentialed session at all.
func applySearchHeaders(def *Definition, client *http.Client, config map[string]string) error {
	rendered, err := renderSearchHeaders(def, config)
	if err != nil {
		return err
	}
	if len(rendered) == 0 {
		return nil
	}
	client.Transport = &headerTransport{base: client.Transport, headers: rendered}
	return nil
}

// renderSearchHeaders renders def.Search.Headers against config, the same
// way applySearchHeaders does for a plain http.Client's Transport, but as
// a plain map a non-http.Client caller (SearchViaCfsolver, whose request
// goes out through the cfsolver-py sidecar's browser instead) can send
// some other way.
func renderSearchHeaders(def *Definition, config map[string]string) (map[string]string, error) {
	if len(def.Search.Headers) == 0 {
		return nil, nil
	}
	rendered := make(map[string]string, len(def.Search.Headers))
	for name, vals := range def.Search.Headers {
		if len(vals) == 0 {
			continue
		}
		v, err := renderTemplate(vals[0], templateContext{Config: config})
		if err != nil {
			return nil, fmt.Errorf("cardigann: %s: render search header %s: %w", def.ID, name, err)
		}
		rendered[name] = v
	}
	return rendered, nil
}

// responseType is path's declared response format, defaulting to "html"
// (goquery/CSS selectors) when unset -- the only format every definition
// before #383 used. "json" (#383) and "xml" (#430) are the other two
// Jackett's own schema allows.
func responseType(path SearchPath) string {
	if path.Response == nil || path.Response.Type == "" {
		return "html"
	}
	return path.Response.Type
}

// SearchViaCfsolver is Search's counterpart for a site that blocks a plain
// HTTP client behind Cloudflare: it builds the same search URL this
// definition would otherwise fetch directly, routes that single request
// through internal/cfsolver's browser-driven solver instead, and parses
// the result the same way Search does. See cfsolver's own package doc for
// how/why, and catalog_manual_test.go's TestManualCatalog1337x for this
// package's one cataloged Cloudflare-protected site — and #211: that
// site's challenge variant is a Cloudflare IP-reputation block on
// Castrarium's own (datacenter) egress IP, not a browser-fingerprint
// check, so no amount of stealth in cfsolver's own browser clears it;
// proxy (nil by default, same as before #349) routes cfsolver's solving
// browser through a residential/mobile-reputation IP instead, which does.
func SearchViaCfsolver(ctx context.Context, def *Definition, q Query, config map[string]string, proxy *indexerproxy.Config) ([]Result, error) {
	headers, err := renderSearchHeaders(def, config)
	if err != nil {
		return nil, err
	}
	return searchAcrossPaths(def, q.Categories, func(path SearchPath) ([]Result, error) {
		reqURL, err := buildSearchURLForPath(def, path, q, config)
		if err != nil {
			return nil, err
		}
		solved, err := cfsolver.Solve(ctx, reqURL, proxy, cfsolver.Options{Certificates: def.Certificates, Headers: headers})
		if err != nil {
			// cfsolver.Solve's error already starts with "cfsolver:" -- don't add a second one.
			return nil, fmt.Errorf("cardigann: %s: %w", def.ID, err)
		}
		switch responseType(path) {
		case "json":
			return ParseJSONResults(def, []byte(solved.HTML), config)
		case "xml":
			return ParseXMLResults(def, []byte(solved.HTML), config)
		default:
			return ParseResults(def, solved.HTML, config)
		}
	})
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
	return resultsFromDocument(def, doc, config)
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
		if def.Search.Rows.Attribute == "" {
			values, err := extractJSONRow(obj, nil, def.Search.Fields, config)
			if err != nil {
				return nil, fmt.Errorf("cardigann: %s: row %d: %w", def.ID, i, err)
			}
			results = append(results, resultFromValues(values))
			continue
		}
		if def.Search.Rows.Multiple {
			items, ok := obj[def.Search.Rows.Attribute].([]any)
			if !ok {
				return nil, fmt.Errorf("cardigann: %s: row %d: rows.attribute %q is not an array", def.ID, i, def.Search.Rows.Attribute)
			}
			for j, item := range items {
				itemObj, ok := item.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("cardigann: %s: row %d item %d: not a JSON object", def.ID, i, j)
				}
				values, err := extractJSONRow(itemObj, obj, def.Search.Fields, config)
				if err != nil {
					return nil, fmt.Errorf("cardigann: %s: row %d item %d: %w", def.ID, i, j, err)
				}
				results = append(results, resultFromValues(values))
			}
			continue
		}
		inner, ok := obj[def.Search.Rows.Attribute].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("cardigann: %s: row %d: rows.attribute %q is not an object", def.ID, i, def.Search.Rows.Attribute)
		}
		values, err := extractJSONRow(inner, nil, def.Search.Fields, config)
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
//
// parent is non-nil only for a rows.multiple expansion (#442, yts.yml): a
// selector prefixed with ".." (Jackett's own parent-selector syntax) looks
// itself up in parent instead of row -- e.g. a torrent's own `hash` sits
// on row, but the movie `title` it belongs to only exists on parent.
func extractJSONRow(row, parent map[string]any, fields map[string]Field, config map[string]string) (map[string]string, error) {
	values := make(map[string]string, len(fields))

	for name, field := range fields {
		if field.Text != "" {
			continue
		}
		selector := field.Selector
		lookupIn := row
		if rest, ok := strings.CutPrefix(selector, ".."); ok {
			if parent == nil {
				return nil, fmt.Errorf("field %s: parent-selector %q used outside a rows.multiple expansion", name, field.Selector)
			}
			selector = rest
			lookupIn = parent
		}
		raw, found, err := jsonFieldValue(lookupIn, selector)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", name, err)
		}
		if !found {
			if !field.Optional {
				return nil, fmt.Errorf("field %s: no match for selector %q", name, field.Selector)
			}
			raw = field.Default
		}
		raw = applyCase(raw, field.Case)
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

// applyCase maps raw to cases[raw] when present, else to cases["*"] when
// that fallback is set, else leaves raw unchanged -- Jackett's own
// `case:` field (#442), in the one form this engine supports: a
// selector's resolved text used as the lookup key (yts.yml's `quality`
// string mapped to a Torznab category id). cases is usually nil/empty,
// the ordinary case, which is a no-op.
func applyCase(raw string, cases map[string]string) string {
	if len(cases) == 0 {
		return raw
	}
	if v, ok := cases[raw]; ok {
		return v
	}
	if v, ok := cases["*"]; ok {
		return v
	}
	return raw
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
		raw = applyCase(raw, field.Case)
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
	download := v["download"]
	if download == "" {
		if hash := strings.TrimSpace(v["infohash"]); hash != "" {
			download = magnetURIFromInfohash(hash, v["title"])
		}
	}
	return Result{
		Title:    v["title"],
		Details:  v["details"],
		Download: download,
		Size:     v["size"],
		Seeders:  seeders,
		Leechers: leechers,
		Date:     v["date"],
	}
}

// magnetURIFromInfohash synthesizes a magnet URI from a raw BitTorrent
// infohash and an optional display name -- Jackett's own fallback for a
// result whose row gives no direct download/magnet link at all, only an
// `infohash` field (#437): magnet:?xt=urn:btih:<hash>&dn=<name>. A
// tracker's own peers are enough to resolve a magnet with no trackers
// listed, same as Jackett's own synthesized link.
func magnetURIFromInfohash(hash, title string) string {
	magnet := "magnet:?xt=urn:btih:" + url.QueryEscape(hash)
	if title != "" {
		magnet += "&dn=" + url.QueryEscape(title)
	}
	return magnet
}

// FetchDownloadPage fetches detailsURL with a plain, unauthenticated
// client -- the public-tracker counterpart to login.go's
// FetchAuthenticated, for a two-step download (#433, def.Download) on a
// definition with no login at all. proxy (#211/#349) is the same indexer
// proxy the search request itself used, if any -- 1337x's own details
// page, fetched here, sits behind the exact same Cloudflare IP-reputation
// block as its search results do.
func FetchDownloadPage(ctx context.Context, def *Definition, detailsURL string, proxy *indexerproxy.Config) ([]byte, error) {
	transport, err := proxy.Transport()
	if err != nil {
		return nil, fmt.Errorf("cardigann: %w", err)
	}
	client := &http.Client{Timeout: DefaultTimeout, Transport: transport}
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
