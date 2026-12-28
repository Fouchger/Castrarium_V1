// Package cardigann interprets the Cardigann indexer definition format --
// the same per-site YAML schema Jackett and Prowlarr use -- so Castrarium
// can search a real torrent/usenet indexer by loading a definition file
// instead of hand-writing a scraper for each site.
//
// v1 scope was public trackers only (no login/session flow), HTML
// responses only (no JSON/XML), and a subset of Jackett's filter pipeline.
// #383 added a login block (form POST + cookie session, for a private
// tracker's username/password) and a JSON response mode, both still
// narrower than Jackett's own: no 2FA/CAPTCHA handling, and a JSON field
// selector is a flat/dot-path key lookup rather than a full JSONPath.
// #431 added login.method: cookie (a user-pasted raw session-cookie
// string, for a tracker with no credentialed login request at all). #430
// added the third and last of Jackett's own `response.type` values, xml
// (an RSS/Torznab-shaped document, selected the same CSS-selector way as
// the html type). See issue #193 for the original phased plan.
package cardigann

import "fmt"

// Definition is one site's Cardigann definition.
type Definition struct {
	ID          string      `yaml:"id"`
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Language    string      `yaml:"language"`
	Type        string      `yaml:"type"`
	// Encoding names the response body's charset (e.g. "windows-1251")
	// when it's not already UTF-8 (#441) -- a search/login response is
	// transcoded to UTF-8 before parsing when this is set to anything
	// other than "UTF-8"/"" (case-insensitive).
	Encoding string      `yaml:"encoding,omitempty"`
	Links    []string    `yaml:"links"`
	Caps        Caps        `yaml:"caps"`
	Login       *LoginBlock `yaml:"login,omitempty"`
	// Settings lists this definition's user-configurable values, referenced
	// as .Config.<name> in Login/search templates -- a private tracker's
	// username/password above all. Only what handleCreateIndexer's
	// validation needs is tracked (#383); Required is our own addition,
	// since (unlike Field's `optional: true`) Jackett/Prowlarr's own
	// `settings` schema has no equivalent flag for us to port.
	Settings []SettingField `yaml:"settings,omitempty"`
	Search   SearchBlock    `yaml:"search"`
	// Download resolves the real download link on a tracker whose search
	// results page only ever links to a details page, never a direct
	// magnet/torrent link (#433) -- a second fetch of that details page,
	// then a second selector pass over it. Nil for every other definition,
	// which gets its download link directly from search.fields.download as
	// it always has.
	Download *DownloadBlock `yaml:"download,omitempty"`
	// Certificates (#468) lists SHA-1 fingerprints (40 lowercase hex
	// digits, no separators) of TLS certificates to accept for this
	// definition's own hosts even when they don't otherwise validate --
	// Jackett/Prowlarr's own `certificates:` block, for a site that
	// knowingly serves a certificate issued to a different name (ebb.la
	// serving its sister site audiobookbay.lu's cert, see ebookbay.yml).
	// Every other host's certificate is still checked normally.
	Certificates []string `yaml:"certificates,omitempty"`
}

// DownloadBlock is a definition's top-level `download:` block, Jackett's
// own "two-step download" mechanism (#433): Selectors is tried in order
// against the row's own details-page document (not the search results
// page) until one produces a non-empty value, which becomes the result's
// real download link.
type DownloadBlock struct {
	Selectors []DownloadSelector `yaml:"selectors"`
}

// DownloadSelector is one entry in a DownloadBlock's `selectors:` list --
// the same selector/attribute/filters shape a search field uses, just run
// against the details page instead of a search-results row.
type DownloadSelector struct {
	Selector  string   `yaml:"selector"`
	Attribute string   `yaml:"attribute,omitempty"`
	Filters   []Filter `yaml:"filters,omitempty"`
}

// SettingField is one entry in a definition's `settings:` block. Type is
// typically "text" or "password" (#383); #531 adds "checkbox" (a plain
// true/false, rendered as .Config.<name> == "true") and "select" (one of
// Options' own Value strings), for a definition that has its own
// Sort/Order-from-the-site settings upstream, matching Prowlarr's add/edit
// dialog for it.
type SettingField struct {
	Name     string `yaml:"name" json:"name"`
	Type     string `yaml:"type" json:"type"`
	Label    string `yaml:"label" json:"label"`
	Required bool   `yaml:"required,omitempty" json:"required,omitempty"`
	// Help is the field's help text, shown under it the same way
	// Prowlarr's own add/edit dialog does for a setting like this.
	Help string `yaml:"help,omitempty" json:"help,omitempty"`
	// Default pre-fills a new indexer's config, and is also what a saved
	// indexer with no value of its own for this field falls back to (e.g.
	// one saved before this field existed) -- see DefaultedConfig.
	Default string `yaml:"default,omitempty" json:"default,omitempty"`
	// Options is this field's own choices, for type "select".
	Options []SettingOption `yaml:"options,omitempty" json:"options,omitempty"`
}

// SettingOption is one choice of a "select"-type SettingField.
type SettingOption struct {
	Value string `yaml:"value" json:"value"`
	Label string `yaml:"label" json:"label"`
}

// DefaultedConfig returns config with every one of def's Settings that has
// a Default and no value of its own in config filled in -- so a template
// referencing .Config.<name> never renders empty just because the admin
// never touched that field (#531). config itself is never modified.
func DefaultedConfig(def *Definition, config map[string]string) map[string]string {
	out := make(map[string]string, len(config)+len(def.Settings))
	for k, v := range config {
		out[k] = v
	}
	for _, f := range def.Settings {
		if f.Default == "" {
			continue
		}
		if v, ok := out[f.Name]; ok && v != "" {
			continue
		}
		out[f.Name] = f.Default
	}
	return out
}

// LoginBlock describes a private tracker's sign-in flow: a form POST whose
// inputs are rendered from the user's stored credentials (.Config.<name>),
// followed by a check that the resulting session is actually authenticated.
// A definition with no Form (an API-key tracker, typically UNIT3D-based --
// see aither-api.yml, #352 batch 8) instead does a plain GET at Path, with
// Headers (an API key, usually) attached -- there's no credentials POST and
// no session cookie, just a header sent on every request. Method "cookie"
// (#431) is a third case: Inputs are rendered and parsed as a raw Cookie
// header the user pastes from their own browser session, with no login
// request made at all -- see loginViaCookie. Any 2FA/CAPTCHA step is still
// out of scope.
type LoginBlock struct {
	Path   string            `yaml:"path"`
	Method string            `yaml:"method"`
	Form   string            `yaml:"form"`
	Inputs map[string]string `yaml:"inputs"`
	// SubmitPath, if set, is where the credentials POST actually goes
	// instead of the form's own `action` attribute (or the login page
	// itself) -- an AJAX-submitted login form (bitturk.yml, #352 batch 10)
	// that has no real `action` for a plain POST to follow.
	SubmitPath string `yaml:"submitpath,omitempty"`
	// SelectorInputs are additional form fields whose value is scraped off
	// the login page itself (a CSRF-style hidden token, typically) rather
	// than rendered from config -- see booktracker.yml for the first use.
	SelectorInputs map[string]LoginSelectorInput `yaml:"selectorinputs,omitempty"`
	// Headers are rendered against config and attached to every request made
	// over the session's client from then on (both the login GET itself and
	// every later search/download request) -- an API-key tracker's
	// Authorization header, typically. Only the first value of each entry is
	// used; Cardigann's own YAML always writes a one-element list here.
	Headers map[string][]string `yaml:"headers,omitempty"`
	// Cookies are literal "name=value" pairs set on the session's cookie jar
	// before the login page is even fetched -- a tracker's own pre-flight
	// anti-bot check (coastalcrew.yml's "JAVA=OK", #352 batch 11) that a real
	// browser's JS would set, and that would otherwise redirect the login
	// GET away from the form entirely.
	Cookies []string     `yaml:"cookies,omitempty"`
	Error   []LoginError `yaml:"error,omitempty"`
	Test    *LoginTest   `yaml:"test,omitempty"`
	// Selectors (#436) changes what each Inputs key means: instead of the
	// literal form field name to submit, it's a CSS selector run against
	// the login form, whose matched element's own `name` attribute is the
	// real field name -- a site that randomizes/obfuscates its form field
	// names per request, so they can't be hardcoded in the definition.
	Selectors bool `yaml:"selectors,omitempty"`
}

// LoginSelectorInput names one value to read off the login page's own HTML
// -- Attribute's value if set, else the matched element's text -- and send
// back as that form field when the login is POSTed.
type LoginSelectorInput struct {
	Selector  string `yaml:"selector"`
	Attribute string `yaml:"attribute,omitempty"`
	// Filters post-processes the scraped value the same way a search Field's
	// Filters do -- e.g. regexp-extracting a token out of a <script>
	// element's text (bitturk.yml, #352 batch 10).
	Filters []Filter `yaml:"filters,omitempty"`
}

// LoginError is one check run against the login response: if Selector
// matches, the login failed. Message is the error surfaced to the user; if
// empty, the matched element's own text is used instead.
type LoginError struct {
	Selector string `yaml:"selector"`
	Message  struct {
		Text string `yaml:"text"`
	} `yaml:"message,omitempty"`
}

// LoginTest confirms a session is actually signed in by fetching Path and
// checking Selector matches -- used after login, and would be used to
// validate a reused session once this package caches one (see #383).
type LoginTest struct {
	Path     string `yaml:"path"`
	Selector string `yaml:"selector"`
}

// Caps describes what the indexer supports: its category mappings and
// which torznab-style search modes it offers.
type Caps struct {
	CategoryMappings []CategoryMapping   `yaml:"categorymappings"`
	Modes            map[string][]string `yaml:"modes"`
}

// CategoryMapping maps one of the site's own category ids to a standard
// Newznab/Torznab category name.
type CategoryMapping struct {
	ID      string `yaml:"id"`
	Cat     string `yaml:"cat"`
	Desc    string `yaml:"desc"`
	Default bool   `yaml:"default"`
}

// SearchBlock describes how to build a search request and parse its
// response into results.
type SearchBlock struct {
	Paths []SearchPath `yaml:"paths"`
	// Headers are rendered against config and attached to every request made
	// over the session's client, same as LoginBlock.Headers (some
	// definitions declare the API key header here instead of, or as well
	// as, under login -- both are honored).
	Headers map[string][]string `yaml:"headers,omitempty"`
	// Inputs (#434) are extra request parameters, each rendered against
	// .Keywords/.Config, sent alongside the first path's own templated
	// query string: as query parameters for a plain GET, or (when that
	// path sets `method: post`) as a form-encoded POST body instead of a
	// query string at all. Jackett's own mechanism for a search that
	// needs more than one parameter, or a parameter that only makes sense
	// as a separate field (a sort/order/category toggle) rather than
	// spliced into the path template by hand.
	Inputs map[string]string `yaml:"inputs,omitempty"`
	Rows   RowsBlock         `yaml:"rows"`
	Fields map[string]Field  `yaml:"fields"`
}

// SearchPath is one candidate request path, as a Go template rendered
// against the search query (see templateContext). Categories (#350)
// scopes this path to a set of the definition's own tracker category ids
// (one of caps.categorymappings' own `id` values each, not a standard
// Torznab id) -- see selectSearchPath for how a query's requested
// categories pick among several paths, Cardigann's own convention
// (https://github.com/Jackett/Jackett/wiki/Definition-format#search): a
// leading "!" entry negates the list, e.g. `["!", 901, 902]` meaning "use
// this path unless only those categories were requested". A path with no
// Categories at all is a catch-all.
type SearchPath struct {
	Path       string         `yaml:"path"`
	Categories []string       `yaml:"categories,omitempty"`
	Response   *ResponseBlock `yaml:"response,omitempty"`
	// Method is "post" to send SearchBlock.Inputs as a form-encoded POST
	// body (#434) instead of the default: appended to Path as a GET query
	// string.
	Method string `yaml:"method,omitempty"`
	// Inputs (#350) are this path's own extra/override request parameters,
	// on top of (or, with InheritInputs false, instead of) the search-level
	// SearchBlock.Inputs -- Jackett's own per-path convention
	// (https://github.com/Jackett/Jackett/wiki/Definition-format#search):
	// "list of (extra) arguments which should be added for this path."
	// Rendered the same way SearchBlock.Inputs is, via effectiveSearchInputs.
	Inputs map[string]string `yaml:"inputs,omitempty"`
	// InheritInputs (#350) is Jackett's own "boolean option to disable input
	// inheritance from the search level inputs list" -- default true
	// (unset/nil) when the search-level Inputs are used as this path's base
	// and its own Inputs are added/overridden on top; false uses this
	// path's Inputs alone, ignoring the search-level list entirely. A
	// pointer so "unset" (true) and "explicitly false" are distinguishable.
	InheritInputs *bool `yaml:"inheritinputs,omitempty"`
}

// ResponseBlock names the response body's format. An empty/missing block
// means "html" (goquery/CSS selectors), matching every definition before
// #383. "json" switches row/field selectors to the dot-path JSON key
// lookup ParseJSONResults implements -- see that function's doc comment.
// "xml" (#430) parses an RSS/Torznab-shaped document and runs the same
// CSS-selector row/field pipeline the html type uses -- see
// ParseXMLResults and newXMLDocument's doc comments.
type ResponseBlock struct {
	Type string `yaml:"type"`
}

// RowsBlock selects the repeated element each result comes from (e.g. one
// <tr> per torrent row).
type RowsBlock struct {
	Selector string `yaml:"selector"`
	// Attribute, JSON responses only, unwraps each matched row to one of its
	// own keys before field selectors run against it -- a JSON:API-style
	// `{type, id, attributes: {...}}` row (UNIT3D's "-api" definitions, e.g.
	// aither-api.yml, #352 batch 8) sets this to "attributes".
	Attribute string `yaml:"attribute,omitempty"`
	// Multiple means Attribute names an array nested inside each matched
	// row, rather than a single nested object -- JSON responses only
	// (#442, yts.yml): one Result comes from each array element, each
	// still able to reach a field on the outer (parent) row via a
	// `..`-prefixed selector (jsonFieldValue), Jackett's own parent-
	// selector syntax. "multiple" because a single search result (e.g. a
	// movie) fans out into several releases (one per available quality).
	Multiple bool `yaml:"multiple,omitempty"`
}

// Field extracts one named value from a result row: either a CSS selector
// (optionally reading an attribute instead of text content) or a Go
// template (text) built from other already-extracted fields via
// .Result.<name> -- Cardigann's own two-pass pattern for composing one
// field out of others.
type Field struct {
	Selector  string   `yaml:"selector,omitempty"`
	Attribute string   `yaml:"attribute,omitempty"`
	Text      string   `yaml:"text,omitempty"`
	Optional  bool     `yaml:"optional,omitempty"`
	// Default is used, before Filters run, in place of a missing Optional
	// field's selector match -- Jackett's own `default:` key.
	Default string   `yaml:"default,omitempty"`
	Filters []Filter `yaml:"filters,omitempty"`
	// Case maps the selector's matched (or Default) text to a replacement
	// value before Filters run -- Jackett's own `case:` field (#442,
	// yts.yml: quality "720p"/"1080p"/... mapped to a Torznab category
	// id). "*" is the fallback used when no other key matches; with no
	// "*" and no match, the original text passes through unchanged.
	Case map[string]string `yaml:"case,omitempty"`
}

// Filter is one step in a field's post-processing pipeline, e.g.
// `{name: replace, args: [",", ""]}`. args may be a bare scalar or a list
// in the source YAML; UnmarshalYAML normalizes both to a string slice.
type Filter struct {
	Name string
	Args []string
}

func (f *Filter) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var raw struct {
		Name string `yaml:"name"`
		Args any    `yaml:"args"`
	}
	if err := unmarshal(&raw); err != nil {
		return err
	}
	f.Name = raw.Name
	switch v := raw.Args.(type) {
	case nil:
		f.Args = nil
	case []any:
		f.Args = make([]string, 0, len(v))
		for _, item := range v {
			f.Args = append(f.Args, toString(item))
		}
	default:
		f.Args = []string{toString(v)}
	}
	return nil
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}
