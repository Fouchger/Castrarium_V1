package definition

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"text/template"
	"time"
)

// Query is a single search request, independent of any one site's definition.
type Query struct {
	Keywords   string
	Categories []int
	Season     int
	Episode    int
	IMDbID     string
}

// templateContext is what a definition's Go templates are rendered against: ".Config.username",
// ".Query.Keywords", and so on. Result is only populated while evaluating a row's Text fields
// (see parseRow) -- it holds every field already extracted earlier in the same row, by name, so a
// later field can reference one (".Result.title_optional"). A missing map key renders as "" rather
// than erroring, which is exactly what an "{{ if .Result.foo }}" fallback check needs.
type templateContext struct {
	Config map[string]string
	Query  Query
	Result map[string]string
}

var templateFuncs = template.FuncMap{
	"urlencode": url.QueryEscape,
	"join": func(sep string, parts []string) string {
		return strings.Join(parts, sep)
	},
	"itoa": strconv.Itoa,
	// currentYear backs a definition's "search this year" fallback for an empty query (a few
	// upstream sites reject an outright-empty search and need some term) -- Jackett's own
	// equivalent is a ".Today.Year" context variable; a function fits Go's template model better
	// than replicating that exact shape.
	"currentYear": func() int { return time.Now().Year() },
}

// renderInputs evaluates every template in inputs against ctx, returning the resolved values.
// A field whose rendered value is empty is omitted, so an optional parameter (e.g. "season" on a
// plain keyword search) doesn't end up in the request as a literal "<no value>" or empty string.
func renderInputs(inputs map[string]string, ctx templateContext) (map[string]string, error) {
	out := make(map[string]string, len(inputs))
	for name, src := range inputs {
		val, err := renderTemplate(src, ctx)
		if err != nil {
			return nil, fmt.Errorf("rendering input %q: %w", name, err)
		}
		if val != "" {
			out[name] = val
		}
	}
	return out, nil
}

func renderTemplate(src string, ctx templateContext) (string, error) {
	tmpl, err := template.New("input").Funcs(templateFuncs).Parse(src)
	if err != nil {
		return "", fmt.Errorf("parsing template: %w", err)
	}
	var sb strings.Builder
	if err := tmpl.Execute(&sb, ctx); err != nil {
		return "", fmt.Errorf("executing template: %w", err)
	}
	return sb.String(), nil
}
