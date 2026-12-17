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
// relative URL fields (download/info links) against baseURL.
func parseResults(body []byte, def *Definition, baseURL string) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parsing response HTML: %w", err)
	}

	rows := doc.Find(def.Search.Rows.Selector)
	results := make([]Result, 0, rows.Length())

	var firstErr error
	rows.Each(func(i int, row *goquery.Selection) {
		if firstErr != nil {
			return
		}
		result, err := parseRow(row, def, baseURL)
		if err != nil {
			firstErr = fmt.Errorf("row %d: %w", i, err)
			return
		}
		results = append(results, result)
	})
	if firstErr != nil {
		return nil, firstErr
	}

	return results, nil
}

func parseRow(row *goquery.Selection, def *Definition, baseURL string) (Result, error) {
	var result Result

	title, err := extractField(row, def.Search.Fields, "title")
	if err != nil {
		return Result{}, err
	}
	result.Title = title

	if download, ok := def.Search.Fields["download"]; ok {
		raw, err := extractFieldValue(row, download)
		if err != nil && !download.Optional {
			return Result{}, fmt.Errorf("field download: %w", err)
		}
		result.DownloadURL = resolveURL(baseURL, raw)
	}
	if info, ok := def.Search.Fields["info"]; ok {
		raw, err := extractFieldValue(row, info)
		if err != nil && !info.Optional {
			return Result{}, fmt.Errorf("field info: %w", err)
		}
		result.InfoURL = resolveURL(baseURL, raw)
	}
	if size, ok := def.Search.Fields["size"]; ok {
		raw, err := extractFieldValue(row, size)
		if err == nil {
			result.SizeBytes = parseSize(raw)
		} else if !size.Optional {
			return Result{}, fmt.Errorf("field size: %w", err)
		}
	}
	if seeders, ok := def.Search.Fields["seeders"]; ok {
		raw, err := extractFieldValue(row, seeders)
		if err == nil {
			result.Seeders = parseInt(raw)
		} else if !seeders.Optional {
			return Result{}, fmt.Errorf("field seeders: %w", err)
		}
	}
	if leechers, ok := def.Search.Fields["leechers"]; ok {
		raw, err := extractFieldValue(row, leechers)
		if err == nil {
			result.Leechers = parseInt(raw)
		} else if !leechers.Optional {
			return Result{}, fmt.Errorf("field leechers: %w", err)
		}
	}
	if date, ok := def.Search.Fields["date"]; ok {
		raw, err := extractFieldValue(row, date)
		if err == nil {
			result.PublishDate = parseDate(raw)
		} else if !date.Optional {
			return Result{}, fmt.Errorf("field date: %w", err)
		}
	}
	if category, ok := def.Search.Fields["category"]; ok {
		raw, err := extractFieldValue(row, category)
		if err == nil {
			result.Categories = mapCategory(raw, def.Caps.CategoryMappings)
		} else if !category.Optional {
			return Result{}, fmt.Errorf("field category: %w", err)
		}
	}

	return result, nil
}

func extractField(row *goquery.Selection, fields map[string]Field, name string) (string, error) {
	f, ok := fields[name]
	if !ok {
		return "", fmt.Errorf("field %q is not defined", name)
	}
	return extractFieldValue(row, f)
}

func extractFieldValue(row *goquery.Selection, f Field) (string, error) {
	sel := row
	if f.Selector != "" {
		sel = row.Find(f.Selector)
	}
	if sel.Length() == 0 {
		if f.Default != "" {
			return f.Default, nil
		}
		return "", fmt.Errorf("selector %q matched nothing", f.Selector)
	}

	var raw string
	if f.Attribute != "" {
		val, exists := sel.First().Attr(f.Attribute)
		if !exists {
			if f.Default != "" {
				return f.Default, nil
			}
			return "", fmt.Errorf("attribute %q not present on selector %q", f.Attribute, f.Selector)
		}
		raw = val
	} else {
		raw = strings.TrimSpace(sel.First().Text())
	}

	if f.Regex != nil {
		re, err := regexp.Compile(f.Regex.Pattern)
		if err != nil {
			return "", fmt.Errorf("compiling regex %q: %w", f.Regex.Pattern, err)
		}
		raw = re.ReplaceAllString(raw, f.Regex.Replace)
	}

	return raw, nil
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
