// Package category defines the standard Torznab/Newznab category ID ranges, as published in the
// open Torznab specification (schemas/torznab.xsd in this repo) -- an open protocol vocabulary,
// not any one project's copyrightable expression, so there is nothing to port or attribute here.
// internal/indexers/definition maps each site's own category scheme onto these IDs; every other
// indexer domain consumes results already expressed in these terms.
package category

// Standard Torznab top-level category IDs. Each covers its own ID..ID+99 range for
// site/protocol-specific subcategories (e.g. 2040 is "Movies/HD" under the 2000 "Movies" range).
const (
	Console = 1000
	Movies  = 2000
	Audio   = 3000
	PC      = 4000
	TV      = 5000
	XXX     = 6000
	Books   = 7000
	Other   = 8000
)

// Name returns the standard label for a top-level category ID, or "" if it isn't one of the
// IDs above (a subcategory ID still belongs to its range's name, e.g. 2040 -> "Movies").
func Name(id int) string {
	switch (id / 1000) * 1000 {
	case Console:
		return "Console"
	case Movies:
		return "Movies"
	case Audio:
		return "Audio"
	case PC:
		return "PC"
	case TV:
		return "TV"
	case XXX:
		return "XXX"
	case Books:
		return "Books"
	case Other:
		return "Other"
	default:
		return ""
	}
}
