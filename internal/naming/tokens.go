package naming

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// tokenPattern is a "{Token}" of a format: an optional "{edition-" or "{imdb-"
// tag, what goes before and after the value, the token, and its argument.
var tokenPattern = regexp.MustCompile(`(?i)(\{[-{ ._\[(]*(?:imdb(?:id)?-|edition-))?\{([- ._\[(]*)([a-z0-9]+(?:([- ._]+)[a-z0-9]+)?)(?::([ ,a-z0-9|+-]*[,a-z0-9|+]))?([- ._)\]]*)\}(\})?`)

type token struct {
	prefix, suffix, arg string
}

// orDefault is value, unless the token has text around it that would be left
// around a made up value.
func (t token) orDefault(value string) string {
	if t.prefix == "" && t.suffix == "" {
		return value
	}
	return ""
}

type handlers map[string]func(token) string

// add names a token; separators and case make no difference to which it is.
func (h handlers) add(name string, f func(token) string) { h[tokenKey(name)] = f }

func (h handlers) value(name, v string) { h.add(name, func(token) string { return v }) }

func tokenKey(name string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if strings.ContainsRune("- ._{}", r) {
			return -1
		}
		return r
	}, name))
}

// replaceTokens fills in a format. The case of the token decides the case of
// its value, and its separator replaces the value's spaces.
func replaceTokens(pattern string, h handlers, c Config) string {
	return tokenPattern.ReplaceAllStringFunc(pattern, func(match string) string {
		m := tokenPattern.FindStringSubmatch(match)
		tag, name, separator := m[1], m[3], m[4]
		t := token{prefix: m[2], arg: m[5], suffix: m[6]}
		closing := m[7]
		if tag != "" {
			t.suffix, closing = t.suffix+closing, ""
		}
		handler, ok := h[tokenKey(name)]
		if !ok {
			return closing
		}
		value := strings.TrimSpace(handler(t))
		if letters := strings.IndexFunc(name, unicode.IsLetter) >= 0; letters && name == strings.ToLower(name) {
			value = strings.ToLower(value)
		} else if letters && name == strings.ToUpper(name) {
			value = strings.ToUpper(value)
		}
		if strings.TrimSpace(separator) != "" {
			value = strings.ReplaceAll(value, " ", separator)
		}
		value = cleanFileName(value, c)
		if value == "" {
			return closing
		}
		return tag + t.prefix + value + t.suffix + closing
	})
}

// truncate cuts a value to the length a token asks for, from the start when it
// is negative.
func truncate(value, arg string) string {
	n, _ := strconv.Atoi(arg)
	runes := []rune(value)
	size := n
	if size < 0 {
		size = -size
	}
	if n == 0 || len(runes) <= size {
		return value
	}
	keep := max(size-3, 0)
	if n < 0 {
		return "..." + strings.TrimLeft(string(runes[len(runes)-keep:]), " .")
	}
	return strings.TrimRight(string(runes[:keep]), " .") + "..."
}

// truncateBytes cuts s to at most limit bytes, "..." included.
func truncateBytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := max(limit-3, 0)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimRight(s[:cut], " .") + "..."
}
