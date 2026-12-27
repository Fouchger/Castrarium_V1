// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Languages/Language.cs, Parser/IsoLanguages.cs and
// Parser/LanguageParser.cs. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package models

import (
	"regexp"
	"slices"
	"strings"
)

// Language is a language as Radarr numbers it.
type Language struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

const (
	LanguageUnknown = 0
	// LanguageOriginal stands for the movie's original language. It is only
	// ever a parse result, never stored.
	LanguageOriginal = -2
)

// languageNames is indexed by Radarr's language id.
var languageNames = []string{
	"Unknown", "English", "French", "Spanish", "German", "Italian", "Danish", "Dutch",
	"Japanese", "Icelandic", "Chinese", "Russian", "Polish", "Vietnamese", "Swedish",
	"Norwegian", "Finnish", "Turkish", "Portuguese", "Flemish", "Greek", "Korean",
	"Hungarian", "Hebrew", "Lithuanian", "Czech", "Hindi", "Romanian", "Thai",
	"Bulgarian", "Portuguese (Brazil)", "Arabic", "Ukrainian", "Persian", "Bengali",
	"Slovak", "Latvian", "Spanish (Latino)", "Catalan", "Croatian", "Serbian", "Bosnian",
	"Estonian", "Tamil", "Indonesian", "Telugu", "Macedonian", "Slovenian", "Malayalam",
	"Kannada", "Albanian", "Afrikaans", "Marathi", "Tagalog", "Urdu", "Romansh",
	"Mongolian", "Georgian", "Irish",
}

// Languages returns every language a file may be given, by name.
func Languages() []Language {
	out := make([]Language, len(languageNames))
	for id, name := range languageNames {
		out[id] = Language{id, name}
	}
	slices.SortFunc(out, func(a, b Language) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// ValidLanguageID reports whether id is one Languages returns.
func ValidLanguageID(id int) bool { return id >= 0 && id < len(languageNames) }

// LanguagesByID names ids, dropping any that are not languages.
func LanguagesByID(ids []int) []Language {
	out := []Language{}
	for _, id := range ids {
		if ValidLanguageID(id) {
			out = append(out, Language{id, languageNames[id]})
		}
	}
	return out
}

var isoLanguages = map[string]int{
	"en": 1, "fr": 2, "es": 3, "de": 4, "it": 5, "da": 6, "nl": 7, "ja": 8, "is": 9, "zh": 10,
	"cn": 10, "ru": 11, "pl": 12, "vi": 13, "sv": 14, "no": 15, "nb": 15, "nn": 15, "fi": 16,
	"tr": 17, "pt": 18, "el": 20, "ko": 21, "hu": 22, "he": 23, "lt": 24, "cs": 25, "hi": 26,
	"ro": 27, "mo": 27, "th": 28, "bg": 29, "ar": 31, "uk": 32, "fa": 33, "bn": 34, "sk": 35,
	"lv": 36, "ca": 38, "hr": 39, "sr": 40, "bs": 41, "et": 42, "ta": 43, "id": 44, "te": 45,
	"mk": 46, "sl": 47, "ml": 48, "kn": 49, "sq": 50, "af": 51, "mr": 52, "tl": 53, "ur": 54,
	"rm": 55, "mn": 56, "ka": 57, "ga": 58,
}

// LanguageIDByISO returns the language of an ISO 639-1 code, as TMDB gives
// a movie's original language, or LanguageUnknown.
func LanguageIDByISO(code string) int { return isoLanguages[strings.ToLower(code)] }

// languageWords are matched anywhere in a lower-cased name.
var languageWords = []struct {
	word string
	id   int
}{
	{"english", 1}, {"spanish", 3}, {"danish", 6}, {"dutch", 7}, {"japanese", 8}, {"icelandic", 9},
	{"mandarin", 10}, {"cantonese", 10}, {"chinese", 10}, {"korean", 21}, {"russian", 11},
	{"romanian", 27}, {"hindi", 26}, {"arabic", 31}, {"thai", 28}, {"bulgarian", 29}, {"polish", 12},
	{"vietnamese", 13}, {"swedish", 14}, {"norwegian", 15}, {"finnish", 16}, {"turkish", 17},
	{"portuguese", 18}, {"brazilian", 30}, {"hungarian", 22}, {"hebrew", 23}, {"ukrainian", 32},
	{"persian", 33}, {"bengali", 34}, {"slovak", 35}, {"latvian", 36}, {"latino", 37}, {"tamil", 43},
	{"telugu", 45}, {"malayalam", 48}, {"kannada", 49}, {"albanian", 50}, {"afrikaans", 51},
	{"marathi", 52}, {"tagalog", 53},
}

var (
	// Case sensitive; what may not precede or follow is checked in code.
	casedLanguagePattern = regexp.MustCompile(`\b(?:(EN)|(LT)|(CZ)|(PL)|(BG)|(SK)|(DE)|(ES))\b`)
	casedLanguageIDs     = []int{1, 24, 25, 12, 29, 35, 4, 3}
	subBefore            = regexp.MustCompile(`(?i)SUB[\W_|^]$`)
	subAfter             = regexp.MustCompile(`(?i)^[\W_|^]SUB`)
	dtsBefore            = regexp.MustCompile(`DTS[._ -]$`)

	languagePatterns = []struct {
		id      int
		pattern *regexp.Regexp
	}{
		{1, regexp.MustCompile(`(?i)\beng\b`)},
		{5, regexp.MustCompile(`(?i)\b(?:ita|italian)\b`)},
		{4, regexp.MustCompile(`(?i)(?:swiss)?german\b|videomann|ger[. ]dub|\bger\b`)},
		{19, regexp.MustCompile(`(?i)flemish`)},
		{29, regexp.MustCompile(`(?i)bgaudio`)},
		{27, regexp.MustCompile(`(?i)rodubbed`)},
		{30, regexp.MustCompile(`(?i)\b(?:dublado|pt-BR)\b`)},
		{20, regexp.MustCompile(`(?i)greek`)},
		{2, regexp.MustCompile(`(?i)\b(?:FR|VO|VF|VFF|VFQ|VFI|VF2|TRUEFRENCH|FRENCH|FRE|FRA)\b`)},
		{11, regexp.MustCompile(`(?i)\b(?:rus|ru)\b`)},
		{22, regexp.MustCompile(`(?i)\b(?:HUNDUB|HUN)\b`)},
		{23, regexp.MustCompile(`(?i)\b(?:HebDub|HebDubbed)\b`)},
		{12, regexp.MustCompile(`(?i)\b(?:PL\W?DUB|DUB\W?PL|LEK\W?PL|PL\W?LEK)\b`)},
		{10, regexp.MustCompile(`(?i)\[(?:CH[ST]|BIG5|GB)\]|简|繁|字幕`)},
		{32, regexp.MustCompile(`(?i)(?:\dx)?UKR`)},
		{3, regexp.MustCompile(`(?i)\b(?:español|castellano)\b`)},
		{38, regexp.MustCompile(`(?i)\b(?:catalan?\b|catalán|català)`)},
		{36, regexp.MustCompile(`(?i)\b(?:lat|lav|lv)\b`)},
		{45, regexp.MustCompile(`(?i)\btel\b`)},
		{13, regexp.MustCompile(`(?i)\bVIE\b`)},
		{8, regexp.MustCompile(`(?i)\bJAP\b`)},
		{21, regexp.MustCompile(`(?i)\bKOR\b`)},
		{54, regexp.MustCompile(`(?i)\burdu\b`)},
		{55, regexp.MustCompile(`(?i)\b(?:romansh|rumantsch|romansch)\b`)},
		{56, regexp.MustCompile(`(?i)\b(?:mongolian|khalkha)\b`)},
		{57, regexp.MustCompile(`(?i)\b(?:georgian|geo|ka|kat)\b`)},
		{58, regexp.MustCompile(`(?i)\b(?:irish|gaeilge)\b`)},
		{LanguageOriginal, regexp.MustCompile(`(?i)\b(?:orig|original)\b`)},
	}

	germanDualTag  = regexp.MustCompile(`(?i)\bDL\b`)
	webBefore      = regexp.MustCompile(`(?i)WEB[-_. ]?$`)
	germanMultiTag = regexp.MustCompile(`(?i)\bML\b`)
)

// ParseLanguages is Radarr's LanguageParser.ParseLanguages: the language ids
// a release or file name carries, or LanguageUnknown. Pass the name without
// the movie's title (see ReleaseTags), whose words are not languages.
func ParseLanguages(name string) []int {
	var out []int
	add := func(id int) {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	lower := strings.ToLower(name)
	for _, w := range languageWords {
		if strings.Contains(lower, w.word) {
			add(w.id)
		}
	}
	for _, m := range casedLanguagePattern.FindAllStringSubmatchIndex(name, -1) {
		before, after := name[:m[0]], name[m[1]:]
		if subBefore.MatchString(before) || subAfter.MatchString(after) {
			continue
		}
		for i, id := range casedLanguageIDs {
			if m[2+2*i] >= 0 && !(id == 3 && dtsBefore.MatchString(before)) {
				add(id)
			}
		}
	}
	for _, p := range languagePatterns {
		if p.pattern.MatchString(name) {
			add(p.id)
		}
	}
	if len(out) == 0 {
		return []int{LanguageUnknown}
	}
	if len(out) == 1 && out[0] == 4 {
		dual := false
		for _, m := range germanDualTag.FindAllStringIndex(name, -1) {
			dual = dual || !webBefore.MatchString(name[:m[0]])
		}
		switch {
		case dual:
			add(LanguageOriginal)
		case germanMultiTag.MatchString(name):
			add(LanguageOriginal)
			add(1)
		}
	}
	return out
}

// FileLanguages is the languages recorded for a file of a movie whose
// original language is originalISO: those name carries, else the original.
func FileLanguages(name, originalISO string) []int {
	original := LanguageIDByISO(originalISO)
	var out []int
	for _, id := range ParseLanguages(name) {
		if id == LanguageOriginal || id == LanguageUnknown {
			id = original
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
