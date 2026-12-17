package definition

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// parseResults parses a search response body against def's row/field rules, resolving any
// relative URL fields (download/info links) against baseURL. config and q are threaded through
// to every field's Text template and filter chain (a field can reference .Config/.Query exactly
// like a request input can).
func parseResults(body []byte, def *Definition, baseURL string, config map[string]string, q Query) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parsing response HTML: %w", err)
	}

	rows := doc.Find(def.Search.Rows.Selector)
	requireKeywordMatch := hasFilter(def.Search.Rows.Filters, "andmatch")

	results := make([]Result, 0, rows.Length())

	var firstErr error
	rows.Each(func(i int, row *goquery.Selection) {
		if firstErr != nil {
			return
		}
		if requireKeywordMatch && !rowMatchesKeywords(row, q.Keywords) {
			return
		}
		result, ok, err := parseRow(row, def, baseURL, config, q)
		if err != nil {
			firstErr = fmt.Errorf("row %d: %w", i, err)
			return
		}
		if !ok {
			return
		}
		results = append(results, result)
	})
	if firstErr != nil {
		return nil, firstErr
	}

	return results, nil
}

func hasFilter(filters []Filter, name string) bool {
	for _, f := range filters {
		if f.Name == name {
			return true
		}
	}
	return false
}

// rowMatchesKeywords implements the "andmatch" row filter: every whitespace-separated keyword
// must appear (case-insensitively) somewhere in the row's visible text. Used by a site whose
// search endpoint returns an unfiltered listing rather than actually searching server-side.
func rowMatchesKeywords(row *goquery.Selection, keywords string) bool {
	if keywords == "" {
		return true
	}
	text := strings.ToLower(row.Text())
	for _, kw := range strings.Fields(keywords) {
		if !strings.Contains(text, strings.ToLower(kw)) {
			return false
		}
	}
	return true
}

// parseRow evaluates every field in def.Search.Fields, in declaration order, into a raw string
// accumulator (raw) -- so a field's Text template can reference an earlier field via
// ".Result.<name>" (see templateContext). ok is false for a row this definition doesn't actually
// want a result from (an optional field that's genuinely absent is just omitted from raw, not a
// reason to drop the row; a missing, non-optional "title" is).
func parseRow(row *goquery.Selection, def *Definition, baseURL string, config map[string]string, q Query) (Result, bool, error) {
	raw := make(map[string]string, len(def.Search.Fields))

	for _, nf := range def.Search.Fields {
		name, f := nf.Name, nf.Field
		value, extracted, err := extractFieldRaw(row, f, raw, config, q)
		if err != nil {
			return Result{}, false, fmt.Errorf("field %s: %w", name, err)
		}
		if !extracted {
			continue
		}

		value, err = applyFilters(value, f.Filters, templateContext{Config: config, Query: q, Result: raw})
		if err != nil {
			return Result{}, false, fmt.Errorf("field %s: %w", name, err)
		}
		raw[name] = value
	}

	title := raw["title"]
	if title == "" {
		return Result{}, false, nil
	}

	result := Result{Title: title}
	if v, ok := firstNonEmpty(raw, "download"); ok {
		result.DownloadURL = resolveURL(baseURL, v)
	}
	if v, ok := firstNonEmpty(raw, "info", "details"); ok {
		result.InfoURL = resolveURL(baseURL, v)
	}
	if v, ok := raw["size"]; ok {
		result.SizeBytes = parseSize(v)
	}
	if v, ok := raw["seeders"]; ok {
		result.Seeders = parseInt(v)
	}
	if v, ok := raw["leechers"]; ok {
		result.Leechers = parseInt(v)
	}
	if v, ok := raw["date"]; ok {
		result.PublishDate = parseDate(v)
	}
	if v, ok := raw["category"]; ok {
		result.Categories = mapCategory(v, def.Caps.CategoryMappings)
	}

	return result, true, nil
}

// firstNonEmpty returns the first of names present and non-empty in raw -- "info"/"details" are
// accepted as aliases of each other, since upstream definitions use either name for the same
// thing.
func firstNonEmpty(raw map[string]string, names ...string) (string, bool) {
	for _, name := range names {
		if v, ok := raw[name]; ok && v != "" {
			return v, true
		}
	}
	return "", false
}

// extractFieldRaw gets a field's raw value before its filter chain runs: either Text rendered as
// a template (with access to every field extracted so far via resultSoFar), or Selector-based
// extraction from the row's HTML. extracted is false when an Optional field genuinely has
// nothing to contribute (no selector match, template render error) -- the caller should skip it,
// not treat it as a row-ending error.
func extractFieldRaw(row *goquery.Selection, f Field, resultSoFar map[string]string, config map[string]string, q Query) (string, bool, error) {
	if f.Text != "" {
		val, err := renderTemplate(f.Text, templateContext{Config: config, Query: q, Result: resultSoFar})
		if err != nil {
			if f.Optional {
				return "", false, nil
			}
			return "", false, err
		}
		return val, true, nil
	}

	sel := row
	if f.Selector != "" {
		sel = row.Find(f.Selector)
	}
	if sel.Length() == 0 {
		if f.Default != "" {
			return f.Default, true, nil
		}
		if f.Optional {
			return "", false, nil
		}
		return "", false, fmt.Errorf("selector %q matched nothing", f.Selector)
	}

	if f.Attribute != "" {
		val, exists := sel.First().Attr(f.Attribute)
		if !exists {
			if f.Default != "" {
				return f.Default, true, nil
			}
			if f.Optional {
				return "", false, nil
			}
			return "", false, fmt.Errorf("attribute %q not present on selector %q", f.Attribute, f.Selector)
		}
		return val, true, nil
	}

	return strings.TrimSpace(sel.First().Text()), true, nil
}

func resolveURL(baseURL, raw string) string {
	if raw == "" {
		return ""
	}
	parsedRaw, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if parsedRaw.IsAbs() {
		return raw
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return raw
	}
	return base.ResolveReference(parsedRaw).String()
}

var sizeUnitPattern = regexp.MustCompile(`(?i)^\s*([\d.,]+)\s*([KMGT]?i?B)\s*$`)

var sizeUnits = map[string]float64{
	"B":  1,
	"KB": 1 << 10, "KIB": 1 << 10,
	"MB": 1 << 20, "MIB": 1 << 20,
	"GB": 1 << 30, "GIB": 1 << 30,
	"TB": 1 << 40, "TIB": 1 << 40,
}

// parseSize converts a human-readable size ("1.5 GB", "750 MiB") into bytes. An unparseable
// value returns 0 rather than erroring -- a missing size shouldn't fail an otherwise-good result.
func parseSize(raw string) int64 {
	m := sizeUnitPattern.FindStringSubmatch(raw)
	if m == nil {
		return 0
	}
	numStr := strings.ReplaceAll(m[1], ",", "")
	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0
	}
	unit := strings.ToUpper(m[2])
	mult, ok := sizeUnits[unit]
	if !ok {
		return 0
	}
	return int64(num * mult)
}

var nonDigit = regexp.MustCompile(`[^\d]`)

// parseInt extracts the first run of digits from raw (e.g. "12 seeders" -> 12). An unparseable
// value returns 0.
func parseInt(raw string) int {
	digits := nonDigit.ReplaceAllString(raw, "")
	if digits == "" {
		return 0
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return n
}

// dateLayouts are tried in order; the full list a real batch of definitions needs is expected to
// grow as each site's actual date format is discovered during translation -- this set covers the
// common RSS/HTML formats seen across public trackers.
var dateLayouts = []string{
	time.RFC1123Z,
	time.RFC1123,
	"2006-01-02 15:04:05",
	"2006-01-02",
	"01/02/2006",
	"Jan 2, 2006",
	"2 Jan 2006",
}

// parseDate tries each of dateLayouts in turn. An unparseable value returns the zero time
// rather than erroring, for the same reason parseSize/parseInt do.
func parseDate(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

// mapCategory resolves a site's own category value to the standard Torznab category IDs it maps
// onto, per def's caps.categorymappings. An unmapped category is simply omitted, not an error --
// a site adding a new category upstream shouldn't break every other result.
func mapCategory(raw string, mappings []CategoryMapping) []int {
	var cats []int
	for _, m := range mappings {
		if m.SiteCategoryID == raw {
			cats = append(cats, m.TorznabCatID)
		}
	}
	return cats
}
