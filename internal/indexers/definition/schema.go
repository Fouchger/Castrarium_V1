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

// CategoryMapping maps one of the site's own category IDs onto one or more standard
// Torznab/Newznab category IDs (an open protocol vocabulary, not copyrightable -- see
// internal/indexers/category).
type CategoryMapping struct {
	SiteCategoryID string `yaml:"id"`
	TorznabCatID   int    `yaml:"cat"`
	Description    string `yaml:"desc"`
	Default        bool   `yaml:"default,omitempty"`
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
	Paths  []SearchPath     `yaml:"paths"`
	Rows   RowSelector      `yaml:"rows"`
	Fields map[string]Field `yaml:"fields"`
}

// SearchPath is one request Castrarium issues per search (most definitions have exactly one;
// a handful of upstream sites split by category group into more than one path).
type SearchPath struct {
	Path   string            `yaml:"path"`
	Method string            `yaml:"method"` // "get" or "post"; defaults to "get"
	Inputs map[string]string `yaml:"inputs"` // query/form field name -> Go template source
}

// RowSelector finds each individual result's container element in the response HTML.
type RowSelector struct {
	Selector string `yaml:"selector"`
}

// Field extracts one value (title, size, seeders, ...) from a row via a CSS selector, an
// optional source attribute (text content if empty), and an optional regex transform.
type Field struct {
	Selector  string `yaml:"selector"`
	Attribute string `yaml:"attribute,omitempty"`
	Regex     *Regex `yaml:"regex,omitempty"`
	Default   string `yaml:"default,omitempty"`
	Optional  bool   `yaml:"optional,omitempty"`
}

// Selector is a bare CSS selector match, used for Login.Error.
type Selector struct {
	Selector string `yaml:"selector"`
}

// Regex replaces the first match of Pattern in an extracted field's raw value with Replace
// (Go's regexp.ReplaceAllString semantics, so Replace may reference capture groups as $1 etc.).
type Regex struct {
	Pattern string `yaml:"pattern"`
	Replace string `yaml:"replace"`
}
