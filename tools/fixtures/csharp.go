package main

// A reader for the small part of C# that upstream's NUnit fixtures use: attributes, methods, literals and
// object[] case sources. It is not a C# parser.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type kind int

const (
	tString kind = iota
	tNumber
	tIdent
	tPunct
)

type token struct {
	kind kind
	text string // for tString, the decoded value
}

func (t token) is(p string) bool { return t.kind != tString && t.text == p }

func lex(src string) ([]token, error) {
	r := []rune(strings.TrimPrefix(src, "\ufeff"))
	var out []token
	for i := 0; i < len(r); {
		c := r[i]
		next := rune(0)
		if i+1 < len(r) {
			next = r[i+1]
		}
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '/' && next == '/':
			for i < len(r) && r[i] != '\n' {
				i++
			}
		case c == '/' && next == '*':
			i += 2
			for i+1 < len(r) && !(r[i] == '*' && r[i+1] == '/') {
				i++
			}
			i += 2
		case c == '#' && (i == 0 || startsLine(r, i)):
			return nil, fmt.Errorf("preprocessor directive is not supported")
		case c == '@' && next == '"':
			var b strings.Builder
			for i += 2; ; i++ {
				if i >= len(r) {
					return nil, fmt.Errorf("unterminated verbatim string")
				}
				if r[i] == '"' {
					if i+1 < len(r) && r[i+1] == '"' {
						i++
					} else {
						break
					}
				}
				b.WriteRune(r[i])
			}
			i++
			out = append(out, token{tString, b.String()})
		case c == '"' || c == '\'':
			s, n, err := quoted(r[i:])
			if err != nil {
				return nil, err
			}
			i += n
			out = append(out, token{tString, s})
		case c == '$' && (next == '"' || next == '@'):
			// Marked, so that only a reader which understands interpolation accepts the string.
			out = append(out, token{tIdent, interpolated})
			i++
		case c == '@' && next == '$':
			out = append(out, token{tIdent, interpolated})
			r[i+1] = '@'
			i++
		case unicode.IsDigit(c):
			j := i
			for j < len(r) && (unicode.IsDigit(r[j]) || (r[j] == '.' && j+1 < len(r) && unicode.IsDigit(r[j+1]))) {
				j++
			}
			out = append(out, token{tNumber, string(r[i:j])})
			// Drop a type suffix such as the m in 1.5m.
			for j < len(r) && strings.ContainsRune("mMfFdDlL", r[j]) {
				j++
			}
			i = j
		case c == '_' || unicode.IsLetter(c):
			j := i
			for j < len(r) && (r[j] == '_' || unicode.IsLetter(r[j]) || unicode.IsDigit(r[j])) {
				j++
			}
			out = append(out, token{tIdent, string(r[i:j])})
			i = j
		default:
			out = append(out, token{tPunct, string(c)})
			i++
		}
	}
	return out, nil
}

func startsLine(r []rune, i int) bool {
	for i--; i >= 0 && r[i] != '\n'; i-- {
		if !unicode.IsSpace(r[i]) && r[i] != '\ufeff' {
			return false
		}
	}
	return true
}

// quoted decodes a regular string or character literal and returns how many runes it used.
func quoted(r []rune) (string, int, error) {
	quote := r[0]
	var b strings.Builder
	for i := 1; i < len(r); i++ {
		switch r[i] {
		case quote:
			return b.String(), i + 1, nil
		case '\\':
			i++
			if i >= len(r) {
				return "", 0, fmt.Errorf("unterminated escape")
			}
			switch e := r[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '0':
				b.WriteByte(0)
			case '\\', '"', '\'':
				b.WriteRune(e)
			case 'u':
				if i+4 >= len(r) {
					return "", 0, fmt.Errorf("short unicode escape")
				}
				v, err := strconv.ParseUint(string(r[i+1:i+5]), 16, 32)
				if err != nil {
					return "", 0, err
				}
				b.WriteRune(rune(v))
				i += 4
			default:
				return "", 0, fmt.Errorf(`unknown escape \%c`, e)
			}
		default:
			b.WriteRune(r[i])
		}
	}
	return "", 0, fmt.Errorf("unterminated string")
}

type param struct {
	name     string
	def      []token // default value, if any
	variadic bool
}

type method struct {
	name    string
	params  []param
	cases   [][]token // the argument list of each [TestCase(...)]
	sources []string  // names given to [TestCaseSource]
	test    bool      // has [Test], [TestCase] or [TestCaseSource]
	body    []token
}

type fixture struct {
	methods []*method
	sources map[string][]token // field name to initializer, for TestCaseSource
}

// closing returns the index of the bracket that closes the one at open.
func closing(t []token, open int) (int, error) {
	depth := 0
	for i := open; i < len(t); i++ {
		if t[i].kind != tPunct {
			continue
		}
		switch t[i].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return 0, fmt.Errorf("unbalanced %q", t[open].text)
}

// split cuts a token list at top level commas.
func split(t []token) [][]token {
	var out [][]token
	depth, start := 0, 0
	for i, x := range t {
		if x.kind != tPunct {
			continue
		}
		switch x.text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case ",":
			if depth == 0 {
				out = append(out, t[start:i])
				start = i + 1
			}
		}
	}
	if start < len(t) {
		out = append(out, t[start:])
	}
	return out
}

func parseFixture(src string) (*fixture, error) {
	t, err := lex(src)
	if err != nil {
		return nil, err
	}
	f := &fixture{sources: map[string][]token{}}
	pending := &method{}
	for i := 0; i < len(t); i++ {
		switch {
		case t[i].is("[") && (i == 0 || t[i-1].is("{") || t[i-1].is("}") || t[i-1].is("]") || t[i-1].is(";")):
			end, err := closing(t, i)
			if err != nil {
				return nil, err
			}
			if err := attribute(pending, t[i+1:end]); err != nil {
				return nil, err
			}
			i = end
		case t[i].is("public") || t[i].is("private") || t[i].is("protected"):
			// Find what this declares: a method has "(", a field has "=".
			j := i + 1
			for j < len(t) && !t[j].is("(") && !t[j].is("=") && !t[j].is("{") && !t[j].is(";") {
				j++
			}
			if j >= len(t) {
				return nil, fmt.Errorf("unterminated declaration")
			}
			switch {
			case t[j].is("="):
				open := j + 1
				for open < len(t) && !t[open].is("{") && !t[open].is(";") {
					open++
				}
				if t[open].is("{") {
					end, err := closing(t, open)
					if err != nil {
						return nil, err
					}
					f.sources[t[j-1].text] = t[open+1 : end]
					i = end
				}
			case t[j].is("("):
				end, err := closing(t, j)
				if err != nil {
					return nil, err
				}
				open := end + 1
				if open >= len(t) || !t[open].is("{") {
					return nil, fmt.Errorf("method %s has no block body", t[j-1].text)
				}
				last, err := closing(t, open)
				if err != nil {
					return nil, err
				}
				pending.name = t[j-1].text
				pending.params = params(t[j+1 : end])
				pending.body = t[open+1 : last]
				f.methods = append(f.methods, pending)
				pending = &method{}
				i = last
			default: // a class or property declaration
				pending = &method{}
				i = j - 1
			}
		}
	}
	return f, nil
}

func params(t []token) []param {
	var out []param
	for _, p := range split(t) {
		var def []token
		for i, x := range p {
			if x.is("=") {
				p, def = p[:i], p[i+1:]
				break
			}
		}
		out = append(out, param{name: p[len(p)-1].text, def: def, variadic: p[0].text == "params"})
	}
	return out
}

func attribute(m *method, t []token) error {
	for _, a := range split(t) {
		var args []token
		if len(a) > 1 && a[1].is("(") {
			end, err := closing(a, 1)
			if err != nil {
				return err
			}
			args = a[2:end]
		}
		switch a[0].text {
		case "TestCase":
			m.test = true
			m.cases = append(m.cases, args)
		case "TestCaseSource":
			m.test = true
			// Either "Name" or nameof(Name).
			name := args[0]
			if name.text == "nameof" {
				name = args[2]
			}
			m.sources = append(m.sources, name.text)
		case "Ignore":
			// Upstream does not run it, so its expectations cannot be trusted: map it by hand when one appears.
			return fmt.Errorf("[Ignore] is not supported")
		case "Test":
			m.test = true
		case "TestFixture", "SetUp":
		default:
			return fmt.Errorf("unknown attribute [%s]", a[0].text)
		}
	}
	return nil
}
