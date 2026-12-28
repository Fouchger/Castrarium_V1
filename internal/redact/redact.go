// Package redact strips credentials out of URLs before text is logged, stored
// or returned to a client. Webhook and bot URLs carry their secret in the path,
// indexer URLs in the query, so only the scheme and host are kept.
package redact

import (
	"net/url"
	"regexp"
	"strings"
)

var urlPattern = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>` + "`" + `]+|\bmagnet:\?[^\s"'<>` + "`" + `]+`)

// String returns s with every URL in it reduced to scheme://host.
func String(s string) string {
	return urlPattern.ReplaceAllStringFunc(s, redactURL)
}

func redactURL(raw string) string {
	trimmed, tail := splitTrailingPunct(raw)
	if strings.HasPrefix(strings.ToLower(trimmed), "magnet:") {
		return "magnet:?[redacted]" + tail
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		scheme, _, _ := strings.Cut(trimmed, "://")
		return scheme + "://[redacted]" + tail
	}
	out := u.Scheme + "://" + u.Host
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		out += "/[redacted]"
	}
	return out + tail
}

// splitTrailingPunct splits off punctuation that ends the surrounding
// sentence rather than the URL itself: a run of ".,:;" plus any run of
// ")", "]" or "}" that has no matching opener earlier in raw, so a bracket
// that is actually part of the URL (including one already produced by this
// package, "[redacted]") is left alone. That makes String idempotent:
// redacting an already-redacted URL reproduces the same text instead of
// stripping a bracket into the tail and growing a new one in its place.
func splitTrailingPunct(raw string) (trimmed, tail string) {
	i := len(raw)
loop:
	for i > 0 {
		switch raw[i-1] {
		case '.', ',', ':', ';':
			i--
		case ')':
			if closesEarlierOpen(raw[:i], '(', ')') {
				break loop
			}
			i--
		case ']':
			if closesEarlierOpen(raw[:i], '[', ']') {
				break loop
			}
			i--
		case '}':
			if closesEarlierOpen(raw[:i], '{', '}') {
				break loop
			}
			i--
		default:
			break loop
		}
	}
	return raw[:i], raw[i:]
}

func closesEarlierOpen(s string, open, close byte) bool {
	return strings.Count(s, string(open)) >= strings.Count(s, string(close))
}

type redactedError struct{ err error }

func (e redactedError) Error() string { return String(e.err.Error()) }

// Unwrap keeps errors.Is and errors.As working on the original chain.
func (e redactedError) Unwrap() error { return e.err }

// Error wraps err so that its message carries no URL credentials.
func Error(err error) error {
	if err == nil {
		return nil
	}
	return redactedError{err}
}
