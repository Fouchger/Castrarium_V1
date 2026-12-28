package release

// Ported from Sonarr (f8e9c8e) and Radarr (1652275): src/NzbDrone.Core/Parser/Parser.cs, the title cleaning that
// matching compares with.

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// removeAccents drops the combining marks of the decomposed form.
func removeAccents(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String())
}

// foldedLetters are the letters without a decomposition that Sonarr folds: from the table of the library it uses
// (Diacritical.Net 1.0.5, MIT) and the three it adds in Globalization/AdditionalDiacriticsProvider.cs. Titles are
// lower cased first.
var foldedLetters = map[rune]string{
	'ð': "d", 'þ': "th", 'ø': "o", 'ł': "l", 'đ': "d", 'æ': "ae", 'œ': "oe", 'ß': "ss", 'ħ': "h", 'ŧ': "t",
	'ı': "i", 'ĳ': "ij", 'ſ': "s", 'ǝ': "e",
}

// removeDiacritics folds Latin letters only, one at a time: other scripts and separate combining marks stay, as
// upstream's per character table leaves them.
func removeDiacritics(s string) string {
	var b strings.Builder
	for _, r := range s {
		if folded, ok := foldedLetters[r]; ok {
			b.WriteString(folded)
			continue
		}
		if unicode.Is(unicode.Latin, r) {
			r = []rune(norm.NFD.String(string(r)))[0]
		}
		b.WriteRune(r)
	}
	return b.String()
}

// asItIs reports a title that cleaning leaves alone: blank, or only a number.
func asItIs(title string) bool {
	_, err := strconv.ParseInt(strings.TrimSpace(title), 10, 64)
	return strings.TrimSpace(title) == "" || err == nil
}

// CleanSeriesTitle is Sonarr's key for comparing series titles.
func CleanSeriesTitle(title string) string {
	if asItIs(title) {
		return title
	}
	return guard(title, func() string {
		clean := sonarrNormalizeRegex.replace(sonarrPercentRegex.replace(cut(title), "percent"))
		return removeDiacritics(strings.ToLower(clean))
	})
}

var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss")

// CleanMovieTitle is Radarr's key for comparing movie titles.
func CleanMovieTitle(title string) string {
	if asItIs(title) {
		return title
	}
	return guard(title, func() string {
		clean := radarrNormalizeRegex.replace(cut(title), "")
		return removeAccents(umlauts.Replace(strings.ToLower(clean)))
	})
}

// NormalizeEpisodeTitle is Sonarr's key for matching a special by its episode title.
func NormalizeEpisodeTitle(title string) string {
	return guard(title, func() string { return normalizeEpisodeTitle(cut(title)) })
}

func normalizeEpisodeTitle(title string) string {
	for _, re := range sonarrSpecialEpisodeTitleRegex {
		if m, ok := re.find(title); ok {
			title = m.group("episodetitle")
			break
		}
	}
	title = sonarrPartRegex.replace(title, "")
	title = sonarrPunctuationRegex.replace(title, " ")
	title = sonarrDuplicateSpacesRegex.replace(title, " ")
	return strings.ToLower(strings.TrimSpace(title))
}

var imdbID = newRx(`^(\d{1,10}|(tt)\d{1,10})$`, 0)

// NormalizeImdbID returns the id as "tt0000000", or "" when it is not an IMDb id.
func NormalizeImdbID(id string) string {
	if len(id) <= 2 || len(id) > 12 || !imdbID.is(id) {
		return ""
	}
	id = strings.ReplaceAll(id, "tt", "")
	return "tt" + strings.Repeat("0", max(0, 7-len(id))) + id
}
