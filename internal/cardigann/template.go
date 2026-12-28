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
// Season, Ep, IMDBID and TVDBID (#350) are the per-mode query parameters a
// Torznab tvsearch/movie request carries -- "" when the caller didn't
// supply one (see indexers.SearchParams, which Query embeds). Real
// Cardigann definitions reference these nested under .Query (.Query.Season,
// .Query.Ep, ...); this engine keeps them flat at the top level instead,
// the same deliberate simplification .Keywords and .Categories already are
// (neither is nested under .Query here either) -- so a ported definition's
// template needs `.Season` not `.Query.Season`. Real Cardigann's custom
// template funcs (re, join, ...) remain unimplemented; a definition that
// depends on one of those still fails to render rather than silently
// producing wrong results.
type templateContext struct {
	Keywords   string
	Result     map[string]string
	Config     map[string]string
	Categories []int
	Mode       string
	Season     string
	Ep         string
	IMDBID     string
	TVDBID     string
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
