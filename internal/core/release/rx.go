package release

// A thin layer over regexp2, the .NET engine's port, so that upstream's expressions run as written
// (docs/design/decision-engine.md, section 3).

import (
	"strings"
	"time"

	"github.com/dlclark/regexp2"
)

const (
	// matchTimeout bounds one match: these expressions can backtrack without limit.
	matchTimeout = time.Second
	// parseBudget bounds a whole parse, a path's several attempts included: the limit on one match alone lets a
	// hostile name spend a little on each of the many expressions.
	parseBudget = 2 * time.Second
	// maxNameLength is where a release name or path is cut before parsing.
	maxNameLength = 1000
)

// rx is a compiled expression. A match that runs past the timeout panics; every exported function recovers and
// reports that nothing was read, as upstream does for any exception.
type rx struct{ re *regexp2.Regexp }

func newRx(pattern string, opts regexp2.RegexOptions) *rx {
	re := regexp2.MustCompile(pattern, opts)
	re.MatchTimeout = matchTimeout
	return &rx{re}
}

// match is one match and the groups in it.
type match struct{ m *regexp2.Match }

func (r *rx) find(s string) (match, bool) {
	m, err := r.re.FindStringMatch(s)
	if err != nil {
		panic(err)
	}
	return match{m}, m != nil
}

func (r *rx) is(s string) bool {
	_, ok := r.find(s)
	return ok
}

func (r *rx) all(s string) []match {
	var out []match
	m, err := r.re.FindStringMatch(s)
	for ; err == nil && m != nil; m, err = r.re.FindNextMatch(m) {
		out = append(out, match{m})
	}
	if err != nil {
		panic(err)
	}
	return out
}

func (r *rx) last(s string) (match, bool) {
	all := r.all(s)
	if len(all) == 0 {
		return match{}, false
	}
	return all[len(all)-1], true
}

// replace substitutes every match, with .NET's $1 and ${name} in the replacement.
func (r *rx) replace(s, replacement string) string {
	out, err := r.re.Replace(s, replacement, -1, -1)
	if err != nil {
		panic(err)
	}
	return out
}

func (r *rx) replaceFunc(s string, f func(string) string) string {
	out, err := r.re.ReplaceFunc(s, func(m regexp2.Match) string { return f(m.String()) }, -1, -1)
	if err != nil {
		panic(err)
	}
	return out
}

// split cuts s around the matches.
func (r *rx) split(s string) []string {
	runes := []rune(s)
	var out []string
	start := 0
	for _, m := range r.all(s) {
		out = append(out, string(runes[start:m.m.Index]))
		start = m.m.Index + m.m.Length
	}
	return append(out, string(runes[start:]))
}

// captures returns every capture of a named group, in order.
func (m match) captures(name string) []regexp2.Capture {
	g := m.m.GroupByName(name)
	if g == nil {
		return nil
	}
	return g.Captures
}

func (m match) has(name string) bool { return len(m.captures(name)) > 0 }

// group is the value of a named group: its last capture, or "".
func (m match) group(name string) string {
	c := m.captures(name)
	if len(c) == 0 {
		return ""
	}
	return c[len(c)-1].String()
}

func (m match) values(name string) []string {
	var out []string
	for _, c := range m.captures(name) {
		out = append(out, c.String())
	}
	return out
}

// end is the rune position after the group's last capture, or 0.
func (m match) end(name string) int {
	c := m.captures(name)
	if len(c) == 0 {
		return 0
	}
	return c[len(c)-1].Index + c[len(c)-1].Length
}

// replacer is upstream's RegexReplace.
type replacer struct {
	rx          *rx
	replacement string
}

func newReplacer(pattern, replacement string, opts regexp2.RegexOptions) *replacer {
	return &replacer{newRx(pattern, opts), replacement}
}

func (r *replacer) replace(s string) string { return r.rx.replace(s, r.replacement) }

func (r *replacer) tryReplace(s *string) bool {
	ok := r.rx.is(*s)
	*s = r.replace(*s)
	return ok
}

// within panics once a parse has used its budget; the parser recovers and reports the name as not parsed.
func within(deadline time.Time) {
	if time.Now().After(deadline) {
		panic("parsing took too long")
	}
}

func deadline() time.Time { return time.Now().Add(parseBudget) }

// guard returns fallback when f panics.
func guard[T any](fallback T, f func() T) (out T) {
	defer func() {
		if recover() != nil {
			out = fallback
		}
	}()
	return f()
}

func cut(s string) string {
	if r := []rune(s); len(r) > maxNameLength {
		return string(r[:maxNameLength])
	}
	return s
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}
