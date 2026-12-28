package naming

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	titlePrefixPattern  = regexp.MustCompile(`(?i)^(The|An|A) (.*?)((?: *\([^)]+\))*)$`)
	yearSuffixPattern   = regexp.MustCompile(`\(\d{4}\)$`)
	reservedNamePattern = regexp.MustCompile(`(?i)^(?:aux|com[1-9]|con|lpt[1-9]|nul|prn)\.`)
	trailingSeparators  = regexp.MustCompile(`[- ._]+$`)
	contractionAhead    = regexp.MustCompile(`(?i)^(?:(?:s|m|t|ve|ll|d|re)\s|\s|$)`)
	badCharacters       = []string{`\`, "/", "<", ">", "?", "*", "|", `"`}
	goodCharacters      = []string{"+", "+", "", "", "!", "-", "", ""}
)

// cleanFileName replaces or removes what a file name cannot hold.
func cleanFileName(name string, c Config) string {
	switch {
	case !c.ReplaceIllegalCharacters:
		name = strings.ReplaceAll(name, ":", "")
	case c.ColonReplacementFormat == ColonSmart:
		name = strings.ReplaceAll(strings.ReplaceAll(name, ": ", " - "), ":", "-")
	default:
		replacement := map[int]string{ColonDash: "-", ColonSpaceDash: " -", ColonSpaceDashSpace: " - ",
			ColonCustom: c.CustomColonReplacementFormat}[c.ColonReplacementFormat]
		name = strings.ReplaceAll(name, ":", replacement)
	}
	for i, bad := range badCharacters {
		good := ""
		if c.ReplaceIllegalCharacters {
			good = goodCharacters[i]
		}
		name = strings.ReplaceAll(name, bad, good)
	}
	name = strings.ReplaceAll(name, "\x00", "")
	return strings.TrimRight(strings.TrimLeft(name, " ."), " ")
}

// collapseSeparators turns a run of the same separator into one.
func collapseSeparators(s string) string {
	var b strings.Builder
	var last rune
	for _, r := range s {
		if r == last && strings.ContainsRune("- ._", r) {
			continue
		}
		last = r
		b.WriteRune(r)
	}
	return b.String()
}

func cleanFolderName(name string) string {
	return strings.Trim(collapseSeparators(name), " .")
}

func replaceReservedName(s string) string {
	return reservedNamePattern.ReplaceAllStringFunc(s, func(m string) string { return strings.Replace(m, ".", "_", 1) })
}

// cleanTitle is the apps' CleanTitle: no punctuation or accents, "&" as "and".
func cleanTitle(title string) string {
	runes := []rune(strings.ReplaceAll(title, "&", "and"))
	var b strings.Builder
	space := func(i int) bool { return i >= 0 && i < len(runes) && unicode.IsSpace(runes[i]) }
	for i, r := range runes {
		switch {
		case strings.ContainsRune(`,<>/\;:'"|`+"`"+`’~!?@*-_=`, r) && space(i-1) && space(i+1):
		case strings.ContainsRune("'`’:?,", r) && contractionAhead.MatchString(string(runes[i+1:])):
		case strings.ContainsRune("()[]{}", r):
		case r == '/':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return removeDiacritics(b.String())
}

func removeDiacritics(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String())
}

// titleThe moves a leading article to the end.
func titleThe(title string) string { return titlePrefixPattern.ReplaceAllString(title, "$2, $1$3") }

func cleanTitleThe(title string) string {
	if m := titlePrefixPattern.FindStringSubmatch(title); m != nil {
		return strings.TrimSpace(cleanTitle(m[2])) + ", " + m[1] + cleanTitle(m[3])
	}
	return cleanTitle(title)
}

func titleWithoutYear(title string) string {
	return strings.TrimSpace(yearSuffixPattern.ReplaceAllString(title, ""))
}

func titleFirstCharacter(title string) string {
	for i, r := range []rune(title) {
		if i > 1 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return removeDiacritics(string(unicode.ToUpper(r)))
		}
	}
	return "_"
}
