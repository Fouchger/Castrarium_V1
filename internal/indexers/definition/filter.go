package definition

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// applyFilters runs value through filters in order, rendering any templated argument (append,
// prepend) against ctx first. An unknown filter name is an error -- a translated definition that
// names a filter this engine doesn't implement should fail loudly, not silently pass the value
// through unfiltered.
func applyFilters(value string, filters []Filter, ctx templateContext) (string, error) {
	for _, f := range filters {
		var err error
		value, err = applyFilter(value, f, ctx)
		if err != nil {
			return "", fmt.Errorf("filter %q: %w", f.Name, err)
		}
	}
	return value, nil
}

func applyFilter(value string, f Filter, ctx templateContext) (string, error) {
	switch f.Name {
	case "re_replace":
		if len(f.Args) != 2 {
			return "", fmt.Errorf("needs 2 args (pattern, replacement), got %d", len(f.Args))
		}
		re, err := regexp.Compile(f.Args[0])
		if err != nil {
			return "", fmt.Errorf("compiling pattern %q: %w", f.Args[0], err)
		}
		// The replacement can itself be a Go template (e.g. an "{{ if .Config.x }}...{{ end }}"
		// conditional around a literal $1 capture-group reference) -- render it first. Go's
		// template syntax ("{{ ... }}") and regexp.ReplaceAllString's own "$1"-style capture
		// references don't overlap, so rendering the template first leaves any $N references
		// intact for ReplaceAllString to then substitute.
		replacement, err := renderTemplate(f.Args[1], ctx)
		if err != nil {
			return "", fmt.Errorf("rendering replacement: %w", err)
		}
		return re.ReplaceAllString(value, replacement), nil

	case "replace":
		if len(f.Args) != 2 {
			return "", fmt.Errorf("needs 2 args (old, new), got %d", len(f.Args))
		}
		replacement, err := renderTemplate(f.Args[1], ctx)
		if err != nil {
			return "", fmt.Errorf("rendering replacement: %w", err)
		}
		return strings.ReplaceAll(value, f.Args[0], replacement), nil

	case "regexp":
		if len(f.Args) != 1 {
			return "", fmt.Errorf("needs 1 arg (pattern), got %d", len(f.Args))
		}
		re, err := regexp.Compile(f.Args[0])
		if err != nil {
			return "", fmt.Errorf("compiling pattern %q: %w", f.Args[0], err)
		}
		m := re.FindStringSubmatch(value)
		if m == nil {
			return "", nil
		}
		if len(m) > 1 {
			return m[1], nil
		}
		return m[0], nil

	case "trim":
		if len(f.Args) == 0 {
			return strings.TrimSpace(value), nil
		}
		return strings.Trim(value, f.Args[0]), nil

	case "tolower":
		return strings.ToLower(value), nil

	case "append":
		if len(f.Args) != 1 {
			return "", fmt.Errorf("needs 1 arg, got %d", len(f.Args))
		}
		suffix, err := renderTemplate(f.Args[0], ctx)
		if err != nil {
			return "", err
		}
		return value + suffix, nil

	case "prepend":
		if len(f.Args) != 1 {
			return "", fmt.Errorf("needs 1 arg, got %d", len(f.Args))
		}
		prefix, err := renderTemplate(f.Args[0], ctx)
		if err != nil {
			return "", err
		}
		return prefix + value, nil

	case "split":
		if len(f.Args) != 2 {
			return "", fmt.Errorf("needs 2 args (delimiter, index), got %d", len(f.Args))
		}
		idx, err := strconv.Atoi(f.Args[1])
		if err != nil {
			return "", fmt.Errorf("index %q is not an integer: %w", f.Args[1], err)
		}
		parts := strings.Split(value, f.Args[0])
		// A negative index counts from the end (-1 is the last part), the same convention
		// Python/Jackett's own split filter uses.
		if idx < 0 {
			idx += len(parts)
		}
		if idx < 0 || idx >= len(parts) {
			return "", fmt.Errorf("index %d out of range (%d parts after splitting on %q)", idx, len(parts), f.Args[0])
		}
		return parts[idx], nil

	case "urldecode":
		decoded, err := url.QueryUnescape(value)
		if err != nil {
			return value, nil // best-effort: an unparseable value passes through rather than failing the row
		}
		return decoded, nil

	case "base64decode":
		decoded, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			return value, nil
		}
		return string(decoded), nil

	case "validfilename":
		return invalidFilenameChars.ReplaceAllString(value, "_"), nil

	case "querystring":
		if len(f.Args) != 1 {
			return "", fmt.Errorf("needs 1 arg (parameter name), got %d", len(f.Args))
		}
		u, err := url.Parse(value)
		if err != nil {
			return "", nil
		}
		return u.Query().Get(f.Args[0]), nil

	case "dateparse":
		if len(f.Args) != 1 {
			return "", fmt.Errorf("needs 1 arg (layout), got %d", len(f.Args))
		}
		return applyDateParse(value, f.Args[0]), nil

	case "timeago":
		return applyTimeAgo(value), nil

	case "fuzzytime":
		return applyFuzzyTime(value), nil

	case "andmatch":
		// Row-level only (see RowSelector.Filters / parseResults) -- meaningless on a field's own
		// value, so treat it as a no-op there rather than an error if a translated definition ever
		// lists it on a field by mistake.
		return value, nil

	default:
		return "", fmt.Errorf("unknown filter")
	}
}

var invalidFilenameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// applyDateParse parses value using a .NET/Jackett-style layout (translated to Go's reference-time
// layout by dotNetToGoLayout) and reformats it as RFC3339, so parseDate (parse.go) can always
// re-parse the result later regardless of which original layout produced it. An unparseable value
// passes through unchanged, same fail-soft behavior as every other best-effort filter here.
// No leading \b: "am"/"pm" is almost always immediately preceded by a digit ("6:25am"), and \b
// never matches between two word characters (a digit and a letter both count as one) -- found via
// a real failing test, not assumed.
var amPmPattern = regexp.MustCompile(`(?i)(am|pm)\b`)

func applyDateParse(value, dotNetLayout string) string {
	goLayout := dotNetToGoLayout(dotNetLayout)
	trimmed := strings.TrimSpace(value)
	if strings.Contains(goLayout, "PM") {
		// Go's "PM" reference token only matches literal uppercase "AM"/"PM" -- many real sites
		// write lowercase "am"/"pm" (and the "tt" .NET token this layout came from doesn't imply
		// a case either way), so normalize before parsing rather than fail on a value this really
		// should be able to parse.
		trimmed = amPmPattern.ReplaceAllStringFunc(trimmed, strings.ToUpper)
	}
	t, err := time.Parse(goLayout, trimmed)
	if err != nil {
		return value
	}
	return t.Format(time.RFC3339)
}

// dotNetTokens must stay ordered longest-token-first within each family (yyyy before yy, MMMM
// before MMM before MM, etc.) -- dotNetToGoLayout replaces them in this order, and a short token
// replaced first could corrupt a longer one it's a prefix of.
var dotNetTokens = []struct{ token, goLayout string }{
	{"yyyy", "2006"},
	{"yy", "06"},
	{"MMMM", "January"},
	{"MMM", "Jan"},
	{"MM", "01"},
	{"dd", "02"},
	{"d", "2"},
	{"HH", "15"},
	{"hh", "03"},
	{"h", "3"},
	{"mm", "04"},
	{"ss", "05"},
	{"tt", "PM"},
	{"zzz", "-07:00"},
	{"zz", "-07"},
}

// dotNetToGoLayout does a best-effort, token-by-token translation of a .NET/Jackett-style date
// format string (the only format translated definitions carry, since that's what Jackett's own
// dateparse filter takes) into Go's reference-time layout. Not a complete implementation of
// .NET's format mini-language (e.g. escaped literal tokens via \ or '...' aren't unescaped) --
// covers every layout this batch's own definitions actually use; a future batch finding a layout
// this doesn't handle should extend the table, not work around it per-definition.
func dotNetToGoLayout(layout string) string {
	for _, t := range dotNetTokens {
		layout = strings.ReplaceAll(layout, t.token, t.goLayout)
	}
	return layout
}

var relativeTimePattern = regexp.MustCompile(`(?i)(\d+)\s*(second|minute|min|hour|day|week|month|year)s?\s*ago`)

// applyTimeAgo parses a handful of common relative-time phrasings ("2 hours ago", "Yesterday",
// "Today") into an absolute RFC3339 timestamp, anchored to time.Now(). An unrecognized phrasing
// passes through unchanged.
func applyTimeAgo(value string) string {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "today":
		return time.Now().Format(time.RFC3339)
	case "yesterday":
		return time.Now().AddDate(0, 0, -1).Format(time.RFC3339)
	}

	m := relativeTimePattern.FindStringSubmatch(value)
	if m == nil {
		return value
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return value
	}
	var unit time.Duration
	switch strings.ToLower(m[2]) {
	case "second":
		unit = time.Second
	case "minute", "min":
		unit = time.Minute
	case "hour":
		unit = time.Hour
	case "day":
		unit = 24 * time.Hour
	case "week":
		unit = 7 * 24 * time.Hour
	case "month":
		unit = 30 * 24 * time.Hour
	case "year":
		unit = 365 * 24 * time.Hour
	default:
		return value
	}
	return time.Now().Add(-time.Duration(n) * unit).Format(time.RFC3339)
}

var fuzzyTimeLayouts = []string{"3:04pm", "3:04 pm", "15:04"}

// applyFuzzyTime parses a bare clock time (e.g. "12:25am", no date) as that time today, anchored
// to time.Now()'s date. An unrecognized value passes through unchanged.
func applyFuzzyTime(value string) string {
	value = strings.TrimSpace(value)
	for _, layout := range fuzzyTimeLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			now := time.Now()
			combined := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
			return combined.Format(time.RFC3339)
		}
	}
	return value
}
