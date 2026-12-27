package cardigann

import (
	"bytes"
	"fmt"
	"text/template"
)

// templateContext is what a Cardigann template string (a search path, a
// login input, or a field's `text`) is rendered against: .Keywords for the
// search term, .Result.<field> for composing one field out of others
// already extracted from the same row, and (since #383) .Config.<setting>
// for a private tracker's stored credentials/options.
//
// Real Cardigann definitions also reference .Query.<torznab param>
// (season, ep, imdbid, ...) and call a handful of custom template funcs
// (re, join, ...) that Jackett/Prowlarr provide -- none of that is
// implemented yet, so a definition that depends on it will fail to render
// and should be left out of the catalog for now rather than silently
// producing wrong results.
type templateContext struct {
	Keywords   string
	Result     map[string]string
	Config     map[string]string
	Categories []int
}

func renderTemplate(tmplStr string, ctx templateContext) (string, error) {
	tmpl, err := template.New("cardigann").Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parse template %q: %w", tmplStr, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("render template %q: %w", tmplStr, err)
	}
	return buf.String(), nil
}
