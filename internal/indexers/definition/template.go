package definition

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"text/template"
)

// Query is a single search request, independent of any one site's definition.
type Query struct {
	Keywords   string
	Categories []int
	Season     int
	Episode    int
	IMDbID     string
}

// templateContext is what a definition's Go templates (in Login.Inputs / SearchPath.Inputs) are
// rendered against: ".Config.username", ".Query.Keywords", and so on.
type templateContext struct {
	Config map[string]string
	Query  Query
}

var templateFuncs = template.FuncMap{
	"urlencode": url.QueryEscape,
	"join": func(sep string, parts []string) string {
		return strings.Join(parts, sep)
	},
	"itoa": strconv.Itoa,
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
