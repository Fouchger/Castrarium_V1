package release

// Ported from Sonarr (f8e9c8e) and Radarr (1652275):
// src/NzbDrone.Core/Parser/{LanguageParser,IsoLanguages}.cs, Languages/Language.cs, Organizer/FileNameBuilder.cs
//
// A Language is upstream's member name. Radarr's PortugueseBR is Sonarr's PortugueseBrazil, so both give the latter.

import (
	"slices"
	"strings"
)

const (
	unknownLanguage  Language = "Unknown"
	english          Language = "English"
	german           Language = "German"
	originalLanguage Language = "Original"
)

// displayNames are the languages whose upstream display name is not their member name.
var displayNames = map[Language]string{"PortugueseBrazil": "Portuguese (Brazil)", "SpanishLatino": "Spanish (Latino)"}

var seriesLanguages = languageList("Unknown English French Spanish German Italian Danish Dutch Japanese Icelandic " +
	"Chinese Russian Polish Vietnamese Swedish Norwegian Finnish Turkish Portuguese Flemish Greek Korean Hungarian " +
	"Hebrew Lithuanian Czech Arabic Hindi Bulgarian Malayalam Ukrainian Slovak Thai PortugueseBrazil SpanishLatino " +
	"Romanian Latvian Persian Catalan Croatian Serbian Bosnian Estonian Tamil Indonesian Macedonian Slovenian " +
	"Azerbaijani Uzbek Malay Urdu Romansh Georgian Irish Original")

var movieLanguages = languageList("Unknown English French Spanish German Italian Danish Dutch Japanese Icelandic " +
	"Chinese Russian Polish Vietnamese Swedish Norwegian Finnish Turkish Portuguese Flemish Greek Korean Hungarian " +
	"Hebrew Lithuanian Czech Hindi Romanian Thai Bulgarian PortugueseBrazil Arabic Ukrainian Persian Bengali Slovak " +
	"Latvian SpanishLatino Catalan Croatian Serbian Bosnian Estonian Tamil Indonesian Telugu Macedonian Slovenian " +
	"Malayalam Kannada Albanian Afrikaans Marathi Tagalog Urdu Romansh Mongolian Georgian Irish Original")

func languageList(names string) []Language {
	var out []Language
	for _, n := range strings.Fields(names) {
		out = append(out, Language(n))
	}
	return out
}

type isoLanguage struct {
	two, country, three string
	language            Language
}

// isoTable reads "two:country:three:Language" entries, keeping upstream's order: the first match wins.
func isoTable(entries string) []isoLanguage {
	var out []isoLanguage
	for _, e := range strings.Fields(entries) {
		f := strings.Split(e, ":")
		out = append(out, isoLanguage{f[0], f[1], f[2], Language(f[3])})
	}
	return out
}

var seriesIso = isoTable("en::eng:English fr:fr:fra:French es::spa:Spanish de:de:deu:German it::ita:Italian " +
	"da::dan:Danish nl::nld:Dutch ja::jpn:Japanese is::isl:Icelandic zh:cn:zho:Chinese ru::rus:Russian " +
	"pl::pol:Polish vi::vie:Vietnamese sv::swe:Swedish no::nor:Norwegian nb::nob:Norwegian fi::fin:Finnish " +
	"tr::tur:Turkish pt:pt:por:Portuguese nl::nld:Flemish el::ell:Greek ko::kor:Korean hu::hun:Hungarian " +
	"he::heb:Hebrew lt::lit:Lithuanian cs::ces:Czech ar::ara:Arabic hi::hin:Hindi bg::bul:Bulgarian " +
	"ml::mal:Malayalam uk::ukr:Ukrainian sk::slk:Slovak th:th:tha:Thai pt:br:por:PortugueseBrazil " +
	"es:mx:spa:SpanishLatino ro::ron:Romanian lv::lav:Latvian fa::fas:Persian ca::cat:Catalan hr::hrv:Croatian " +
	"sr::srp:Serbian bs::bos:Bosnian et::est:Estonian ta::tam:Tamil id::ind:Indonesian mk::mkd:Macedonian " +
	"sl::slv:Slovenian az::aze:Azerbaijani uz::uzb:Uzbek ms::msa:Malay ur::urd:Urdu rm::roh:Romansh " +
	"ka::kat:Georgian ga::gle:Irish")

var movieIso = isoTable("en::eng:English fr:fr:fra:French es::spa:Spanish de:de:deu:German it::ita:Italian " +
	"da::dan:Danish nl::nld:Dutch ja::jpn:Japanese is::isl:Icelandic zh:cn:zho:Chinese ru::rus:Russian " +
	"pl::pol:Polish vi::vie:Vietnamese sv::swe:Swedish no::nor:Norwegian nb::nob:Norwegian nn::nno:Norwegian " +
	"fi::fin:Finnish tr::tur:Turkish pt:pt:por:Portuguese el::ell:Greek ko::kor:Korean hu::hun:Hungarian " +
	"he::heb:Hebrew cs::ces:Czech hi::hin:Hindi th::tha:Thai bg::bul:Bulgarian ro::ron:Romanian " +
	"pt:br::PortugueseBrazil ar::ara:Arabic uk::ukr:Ukrainian fa::fas:Persian bn::ben:Bengali lt::lit:Lithuanian " +
	"sk::slk:Slovak lv::lav:Latvian es:mx:spa:SpanishLatino ca::cat:Catalan hr::hrv:Croatian sr::srp:Serbian " +
	"bs::bos:Bosnian et::est:Estonian ta::tam:Tamil id::ind:Indonesian te::tel:Telugu mk::mkd:Macedonian " +
	"sl::slv:Slovenian ml::mal:Malayalam kn::kan:Kannada sq::sqi:Albanian af::afr:Afrikaans mr::mar:Marathi " +
	"tl::tgl:Tagalog ur::urd:Urdu rm::roh:Romansh mn::mon:Mongolian ka::kat:Georgian ga::gle:Irish")

var seriesAlternateIso = map[string]Language{
	"cze": "Czech", "dut": "Dutch", "mac": "Macedonian", "rum": "Romanian", "yue": "Chinese", "zhtw": "Chinese",
}

var movieAlternateIso = map[string]Language{
	"cze": "Czech", "dut": "Dutch", "mac": "Macedonian", "rum": "Romanian", "yue": "Chinese", "zhtw": "Chinese",
	"cn": "Chinese", "mo": "Romanian",
}

// bibliographic maps ISO 639-2/B codes to the 639-2/T ones the tables use.
var bibliographic = pairs("alb:sqi arm:hye baq:eus bur:mya chi:zho cze:ces dut:nld fre:fra geo:kat ger:deu gre:ell " +
	"gsw:deu ice:isl mac:mkd mao:mri may:msa per:fas rum:ron slo:slk tib:bod wel:cym")

var movieBibliographic = pairs("khk:mon mvf:mon mol:ron")

func pairs(s string) map[string]string {
	out := map[string]string{}
	for _, p := range strings.Fields(s) {
		k, v, _ := strings.Cut(p, ":")
		out[k] = v
	}
	return out
}

func findByLanguage(table []isoLanguage, l Language) (Language, bool) {
	ok := slices.ContainsFunc(table, func(i isoLanguage) bool { return i.language == l })
	return l, ok
}

func findByTwoLetter(table []isoLanguage, code string, country []string) (Language, bool) {
	var found []isoLanguage
	for _, l := range table {
		if l.two == code {
			found = append(found, l)
		}
	}
	if len(country) > 0 {
		want := ""
		if c := strings.ToLower(country[0]); slices.ContainsFunc(found, func(l isoLanguage) bool { return l.country == c }) {
			want = c
		}
		found = slices.DeleteFunc(found, func(l isoLanguage) bool { return l.country != want })
	}
	if len(found) == 0 {
		return "", false
	}
	return found[0].language, true
}

func findByThreeLetter(table []isoLanguage, code string) (Language, bool) {
	i := slices.IndexFunc(table, func(l isoLanguage) bool { return l.three == code })
	if i < 0 {
		return "", false
	}
	return table[i].language, true
}

// SeriesIsoLanguage is Sonarr's lookup of a language code such as "en", "pt-br" or "ger".
func SeriesIsoLanguage(code string) (Language, bool) {
	parts := strings.Split(code, "-")
	lang := strings.ToLower(parts[0])
	switch len(lang) {
	case 2:
		return findByTwoLetter(seriesIso, lang, parts[1:])
	}
	if alternate, ok := seriesAlternateIso[code]; ok {
		return findByLanguage(seriesIso, alternate)
	}
	if len(lang) == 3 {
		if t, ok := bibliographic[lang]; ok {
			lang = t
		}
		return findByThreeLetter(seriesIso, lang)
	}
	return "", false
}

// MovieIsoLanguage is Radarr's lookup, which tries its alternate codes first.
func MovieIsoLanguage(code string) (Language, bool) {
	if alternate, ok := movieAlternateIso[code]; ok {
		return findByLanguage(movieIso, alternate)
	}
	parts := strings.Split(code, "-")
	lang := strings.ToLower(parts[0])
	switch len(lang) {
	case 2:
		return findByTwoLetter(movieIso, lang, parts[1:])
	case 3:
		if t, ok := bibliographic[lang]; ok {
			lang = t
		} else if t, ok := movieBibliographic[lang]; ok {
			lang = t
		}
		return findByThreeLetter(movieIso, lang)
	}
	return "", false
}

type languageSet []Language

func (s *languageSet) add(l Language) {
	if !slices.Contains(*s, l) {
		*s = append(*s, l)
	}
}

// word adds a language when the lower cased title contains any of the words.
func (s *languageSet) word(lower string, l Language, words ...string) {
	for _, w := range words {
		if strings.Contains(lower, w) {
			s.add(l)
			return
		}
	}
}

// groups adds, for each "group:Language" pair, the language whose group matched.
func (s *languageSet) groups(m match, groups string) {
	for _, pair := range strings.Fields(groups) {
		group, l, _ := strings.Cut(pair, ":")
		if m.has(group) {
			s.add(Language(l))
		}
	}
}

// finish adds what German releases tagged DL or ML carry, and Unknown when nothing was named.
func (s *languageSet) finish(title string, dual, multi *rx) []Language {
	if len(*s) == 0 {
		s.add(unknownLanguage)
	}
	if len(*s) == 1 && (*s)[0] == german {
		if dual.is(title) {
			s.add(originalLanguage)
		} else if multi.is(title) {
			s.add(originalLanguage)
			s.add(english)
		}
	}
	return *s
}

// SeriesLanguages is Sonarr's reading of the languages in a title.
func SeriesLanguages(title string) []Language {
	return guard([]Language{unknownLanguage}, func() []Language { return seriesLanguagesIn(cut(title)) })
}

func seriesLanguagesIn(title string) []Language {
	for _, r := range sonarrLanguageCleanSeriesTitleRegex {
		if r.tryReplace(&title) {
			break
		}
	}
	lower := strings.ToLower(title)
	var s languageSet
	for _, w := range strings.Fields("spanish:Spanish danish:Danish dutch:Dutch japanese:Japanese icelandic:Icelandic " +
		"mandarin:Chinese cantonese:Chinese chinese:Chinese korean:Korean russian:Russian polish:Polish " +
		"vietnamese:Vietnamese swedish:Swedish norwegian:Norwegian finnish:Finnish turkish:Turkish " +
		"portuguese:Portuguese hungarian:Hungarian hebrew:Hebrew arabic:Arabic hindi:Hindi malayalam:Malayalam " +
		"ukrainian:Ukrainian bulgarian:Bulgarian slovak:Slovak brazilian:PortugueseBrazil dublado:PortugueseBrazil " +
		"latino:SpanishLatino latvian:Latvian azerbaijani:Azerbaijani azerbaijan:Azerbaijani uzbek:Uzbek " +
		"uzbekistan:Uzbek") {
		word, l, _ := strings.Cut(w, ":")
		s.word(lower, Language(l), word)
	}

	if m, ok := sonarrLanguageCaseSensitiveLanguageRegex.find(title); ok {
		s.groups(m, "lithuanian:Lithuanian czech:Czech polish:Polish bulgarian:Bulgarian slovak:Slovak german:German")
	}
	for _, m := range sonarrLanguageLanguageRegex.all(title) {
		s.groups(m, "english:English italian:Italian german:German flemish:Flemish greek:Greek french:French "+
			"russian:Russian dutch:Dutch hungarian:Hungarian hebrew:Hebrew polish:Polish chinese:Chinese "+
			"bulgarian:Bulgarian ukrainian:Ukrainian spanish:Spanish thai:Thai romanian:Romanian catalan:Catalan "+
			"latvian:Latvian turkish:Turkish urdu:Urdu romansh:Romansh georgian:Georgian irish:Irish "+
			"japanese:Japanese portuguese:Portuguese original:Original")
	}
	s.word(lower, english, "english")
	return s.finish(title, sonarrLanguageGermanDualLanguageRegex, sonarrLanguageGermanMultiLanguageRegex)
}

// MovieLanguages is Radarr's reading of the languages in a title.
func MovieLanguages(title string) []Language {
	return guard([]Language{unknownLanguage}, func() []Language { return movieLanguagesIn(cut(title)) })
}

func movieLanguagesIn(title string) []Language {
	lower := strings.ToLower(title)
	var s languageSet
	for _, w := range strings.Fields("english:English spanish:Spanish danish:Danish dutch:Dutch japanese:Japanese " +
		"icelandic:Icelandic mandarin:Chinese cantonese:Chinese chinese:Chinese korean:Korean russian:Russian " +
		"romanian:Romanian hindi:Hindi arabic:Arabic thai:Thai bulgarian:Bulgarian polish:Polish " +
		"vietnamese:Vietnamese swedish:Swedish norwegian:Norwegian finnish:Finnish turkish:Turkish " +
		"portuguese:Portuguese brazilian:PortugueseBrazil hungarian:Hungarian hebrew:Hebrew ukrainian:Ukrainian " +
		"persian:Persian bengali:Bengali slovak:Slovak latvian:Latvian latino:SpanishLatino tamil:Tamil " +
		"telugu:Telugu malayalam:Malayalam kannada:Kannada albanian:Albanian afrikaans:Afrikaans marathi:Marathi " +
		"tagalog:Tagalog") {
		word, l, _ := strings.Cut(w, ":")
		s.word(lower, Language(l), word)
	}

	for _, m := range radarrLanguageCaseSensitiveLanguageRegex.all(title) {
		s.groups(m, "english:English lithuanian:Lithuanian czech:Czech polish:Polish bulgarian:Bulgarian "+
			"slovak:Slovak spanish:Spanish german:German")
	}
	for _, m := range radarrLanguageLanguageRegex.all(title) {
		s.groups(m, "english:English italian:Italian german:German flemish:Flemish greek:Greek french:French "+
			"russian:Russian bulgarian:Bulgarian brazilian:PortugueseBrazil dutch:Dutch hungarian:Hungarian "+
			"hebrew:Hebrew polish:Polish chinese:Chinese spanish:Spanish catalan:Catalan ukrainian:Ukrainian "+
			"latvian:Latvian romanian:Romanian telugu:Telugu vietnamese:Vietnamese japanese:Japanese korean:Korean "+
			"urdu:Urdu romansh:Romansh mongolian:Mongolian georgian:Georgian irish:Irish original:Original")
	}
	return s.finish(title, radarrLanguageGermanDualLanguageRegex, radarrLanguageGermanMultiLanguageRegex)
}

// subtitleSource is what differs between the two sources' subtitle parsing.
type subtitleSource struct {
	language, title, copy *rx
	iso                   func(string) (Language, bool)
	all                   []Language
}

var (
	seriesSubtitles = subtitleSource{
		sonarrLanguageSubtitleLanguageRegex, sonarrLanguageSubtitleLanguageTitleRegex, sonarrLanguageSubtitleTitleRegex,
		SeriesIsoLanguage, seriesLanguages,
	}
	movieSubtitles = subtitleSource{
		radarrLanguageSubtitleLanguageRegex, radarrLanguageSubtitleLanguageTitleRegex, radarrLanguageSubtitleTitleRegex,
		MovieIsoLanguage, movieLanguages,
	}
)

// SeriesSubtitleLanguage is the language of a subtitle file, by Sonarr's rules.
func SeriesSubtitleLanguage(fileName string) Language { return seriesSubtitles.safeLanguage(fileName) }

// MovieSubtitleLanguage is the language of a subtitle file, by Radarr's rules.
func MovieSubtitleLanguage(fileName string) Language { return movieSubtitles.safeLanguage(fileName) }

// SeriesSubtitle reads the title, tags and language of a subtitle file, by Sonarr's rules.
func SeriesSubtitle(fileName string) Subtitle { return seriesSubtitles.safeInfo(fileName) }

// MovieSubtitle reads the title, tags and language of a subtitle file, by Radarr's rules.
func MovieSubtitle(fileName string) Subtitle { return movieSubtitles.safeInfo(fileName) }

func (s subtitleSource) safeLanguage(fileName string) Language {
	return guard(unknownLanguage, func() Language { return s.fileLanguage(cut(fileName)) })
}

func (s subtitleSource) safeInfo(fileName string) Subtitle {
	return guard(Subtitle{Language: unknownLanguage}, func() Subtitle { return s.info(cut(fileName)) })
}

func (s subtitleSource) code(code string) Language {
	if l, ok := s.iso(strings.ToLower(code)); ok {
		return l
	}
	return unknownLanguage
}

func (s subtitleSource) fileLanguage(fileName string) Language {
	simple := nameWithoutExtension(fileName)
	if m, ok := s.language.find(simple); ok {
		return s.code(m.group("iso_code"))
	}
	for _, l := range s.all {
		name, ok := displayNames[l]
		if !ok {
			name = string(l)
		}
		if strings.HasSuffix(strings.ToLower(simple), strings.ToLower(name)) {
			return l
		}
	}
	return unknownLanguage
}

func tags(values []string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, strings.ToLower(v))
		}
	}
	return out
}

func (s subtitleSource) info(fileName string) Subtitle {
	m, ok := s.title.find(nameWithoutExtension(fileName))
	if !ok || !m.has("title") || len(m.captures("iso_code")) != 1 {
		var found []string
		if b, ok := s.language.find(nameWithoutExtension(fileName)); ok {
			found = tags(b.values("tags"))
		}
		return Subtitle{Tags: found, Language: s.fileLanguage(fileName)}
	}
	found := append(m.values("tags1"), m.values("tags2")...)
	out := Subtitle{RawTitle: m.group("title"), Tags: tags(found), Language: s.code(m.group("iso_code"))}
	out.Title = out.RawTitle
	if c, ok := s.copy.find(out.RawTitle); ok {
		out.Title = c.group("title")
	}
	return out
}
