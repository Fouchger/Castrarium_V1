// Package definition is Castrarium's own, originally-authored engine for interpreting a
// declarative per-site indexer definition: building a login/search request from a template,
// executing it over HTTP, and parsing the HTML response into search results via CSS-selector and
// regex extraction rules. It is conceptually similar to Jackett's own Cardigann engine (any such
// definition-driven scraper engine converges on roughly this shape -- login, build request, select
// rows, extract fields, map categories, since that is the shape of the problem, not anyone's
// expression of it), but the schema, templating mechanism, and Go implementation here are
// Castrarium's own design, not a translation of Cardigann's engine code. Only the *data* a later
// batch issue translates (see #236, #239) comes from Jackett; this package does not.
//
// See /THIRD_PARTY_LICENSES/jackett/NOTICE.md for the attribution regime that governs the
// translated definitions this engine will execute, and /docs/adr/0003-jackett-definitions-ported-under-gpl2-section9.md
// for why that's permitted.
package definition

// Definition is a single site's indexer definition: everything needed to log in (if required),
// build a search request, and parse the results out of the response.
type Definition struct {
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Language    string   `yaml:"language"`
	Type        SiteType `yaml:"type"`
	Encoding    string   `yaml:"encoding"`
	Links       []string `yaml:"links"`

	Caps   Caps   `yaml:"caps"`
	Login  *Login `yaml:"login,omitempty"`
	Search Search `yaml:"search"`

	// CloudflareBypass marks a definition whose site puts every request behind a Cloudflare
	// (or similar) JS challenge a plain HTTP client can never pass -- it must be routed through a
	// FlareSolverr/ByParr instance (see internal/indexers/challengesolver) instead of this
	// package's own http.Client, or every request simply fails. Set during translation from
	// Jackett's own "info_flaresolverr" settings marker (#238) -- that marker is advisory-only in
	// Jackett's own engine (a UI hint, not a structural flag its engine enforces), so this is a
	// deliberate strengthening into a real structural flag, not a literal 1:1 translation.
	CloudflareBypass bool `yaml:"cloudflareBypass,omitempty"`
}

// SiteType mirrors the open Torznab/Newznab convention for how a site is accessed, not any
// upstream project's own vocabulary.
type SiteType string

const (
	SitePublic      SiteType = "public"
	SitePrivate     SiteType = "private"
	SiteSemiPrivate SiteType = "semi-private"
)

// Caps declares what the site supports: its own category scheme mapped onto the open
// Torznab/Newznab category IDs (see internal/indexers/category), and which search modes it
// accepts.
type Caps struct {
	CategoryMappings []CategoryMapping   `yaml:"categorymappings"`
	Modes            map[string][]string `yaml:"modes"`
}

// CategoryMapping maps one of the site's own category IDs onto a standard Torznab/Newznab
// category, named the same way Jackett's own definitions spell it (e.g. "Movies/HD") -- an open,
// published convention (see internal/indexers/category), not copyrightable, so there is nothing
// to port by reusing these names. CatName is resolved to the numeric TorznabCatID at Load time
// (see load.go) via category.IDByName; an unresolvable name fails to load rather than silently
// mapping to nothing.
type CategoryMapping struct {
	SiteCategoryID string `yaml:"id"`
	CatName        string `yaml:"cat"`
	Description    string `yaml:"desc"`
	Default        bool   `yaml:"default,omitempty"`

	TorznabCatID int `yaml:"-"`
}

// Login describes an optional login step, run once per Client and reused across searches via the
// Client's cookie jar.
type Login struct {
	Path   string            `yaml:"path"`
	Method string            `yaml:"method"` // "get" or "post"; defaults to "post"
	Inputs map[string]string `yaml:"inputs"` // form field name -> Go template source

	// Error selectors: if any matches the login response, login is considered to have failed.
	// ErrorMessage, if set, is itself a selector used to extract the failure reason for the error.
	Error        []Selector `yaml:"error,omitempty"`
	ErrorMessage *Selector  `yaml:"errorMessage,omitempty"`

	// Test confirms a login actually took (not just that the request didn't error) by requesting
	// Test.Path and requiring Test.Selector to match.
	Test *LoginTest `yaml:"test,omitempty"`
}

// LoginTest is the post-login check described on Login.
type LoginTest struct {
	Path     string `yaml:"path"`
	Selector string `yaml:"selector"`
}

// Search describes how to build a search request and where to find each result's fields in the
// response.
type Search struct {
	Paths  []SearchPath `yaml:"paths"`
	Rows   RowSelector  `yaml:"rows"`
	Fields FieldList    `yaml:"fields"`
	// KeywordsFilters transforms Query.Keywords once, before it's used in any path/input
	// template -- e.g. a site whose search is broken by certain characters strips them here,
	// rather than in every individual input template that happens to use the keywords.
	KeywordsFilters []Filter `yaml:"keywordsfilters,omitempty"`
}

// SearchPath is one request Castrarium issues per search (most definitions have exactly one;
// a handful of upstream sites split by category group into more than one path).
type SearchPath struct {
	Path    string            `yaml:"path"`
	Method  string            `yaml:"method"`            // "get" or "post"; defaults to "get"
	Inputs  map[string]string `yaml:"inputs"`            // query/form field name -> Go template source
	Headers map[string]string `yaml:"headers,omitempty"` // extra request header -> Go template source
}

// RowSelector finds each individual result's container element in the response HTML. Filters
// applies at the row level rather than to one field's value -- today only "andmatch" is
// meaningful here (see filter.go), for a site whose search endpoint doesn't actually filter by
// keywords server-side.
type RowSelector struct {
	Selector string   `yaml:"selector"`
	Filters  []Filter `yaml:"filters,omitempty"`
	// After skips the first N elements the selector matches -- for a page whose row selector
	// also matches a leading header/non-result element there's no clean CSS way to exclude.
	After int `yaml:"after,omitempty"`
}

// FieldList is Search.Fields: a YAML mapping, but one whose declaration order must survive
// parsing, since a Field's Text template can reference another field extracted earlier in the
// same row (see Client.parseRow) -- an ordinary Go map loses that order. UnmarshalYAML (field.go)
// reads it directly off the YAML node to preserve it.
type FieldList []NamedField

// NamedField is one entry of a FieldList: the field's name (the YAML mapping key) paired with
// its definition.
type NamedField struct {
	Name  string
	Field Field
}

// Get returns the field named name and whether it was present. Linear scan is fine -- a
// definition has at most a few dozen fields.
func (fl FieldList) Get(name string) (Field, bool) {
	for _, nf := range fl {
		if nf.Name == name {
			return nf.Field, true
		}
	}
	return Field{}, false
}

// Field extracts or computes one value (title, size, seeders, a site-specific helper value only
// other fields reference, ...) for a row. Exactly one of Selector or Text is normally set:
// Selector pulls from the row's HTML (Attribute's value, or the element's text if Attribute is
// empty); Text instead renders a Go template that may reference .Result.<name> for any field
// already extracted earlier in the same row (see FieldList), plus .Config and .Query -- this is
// how a value is built from more than one other field, or from site config, rather than scraped
// directly. Filters then runs as an ordered chain over whichever raw value resulted (see
// filter.go for the supported filter names).
type Field struct {
	Selector  string `yaml:"selector,omitempty"`
	Attribute string `yaml:"attribute,omitempty"`
	// Remove is a selector (relative to Selector's match) whose matching elements are stripped
	// before reading the remaining text content -- e.g. a badge/span inside a title link whose
	// own text shouldn't be part of the extracted title. Only meaningful when Attribute is empty;
	// an attribute's value has no child elements to strip.
	Remove   string   `yaml:"remove,omitempty"`
	Text     string   `yaml:"text,omitempty"`
	Filters  []Filter `yaml:"filters,omitempty"`
	Default  string   `yaml:"default,omitempty"`
	Optional bool     `yaml:"optional,omitempty"`
}

// Selector is a bare CSS selector match, used for Login.Error.
type Selector struct {
	Selector string `yaml:"selector"`
}

// Filter is one named, ordered transform applied to a field's (or a row's) raw value -- see
// filter.go for the full list of supported names and what each one's Args mean. UnmarshalYAML
// (filter.go) accepts Args as a bare scalar, a sequence, or absent, since upstream definitions use
// all three depending on the filter.
type Filter struct {
	Name string
	Args []string
}
