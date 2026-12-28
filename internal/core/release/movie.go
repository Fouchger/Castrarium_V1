package release

// Ported from Radarr (1652275): src/NzbDrone.Core/Parser/{Parser,SceneChecker}.cs

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ParseMovie reads a movie release name, as Radarr does.
func ParseMovie(name string) (Parsed, bool) { return parseMovie(name, false, deadline()) }

// ParseMovieFolder reads a movie folder or file name, where the year may come first.
func ParseMovieFolder(name string) (Parsed, bool) { return parseMovie(name, true, deadline()) }

// ParseMoviePath reads a file path, using the folder name where the file name is not enough.
func ParseMoviePath(path string) (Parsed, bool) {
	// Each part is cut, not the path, which may be long before the names that matter.
	name, folder := cut(baseName(path)), cut(parentName(path))
	until := deadline()
	p, ok := parseMovie(name, true, until)
	if !ok {
		p, ok = parseMovie(folder+" "+name, false, until)
	}
	if !ok {
		p, ok = parseMovie(folder+extension(name), false, until)
	}
	return p, ok
}

func parseMovie(title string, isDir bool, until time.Time) (result Parsed, ok bool) {
	defer func() {
		if recover() != nil {
			result, ok = Parsed{}, false
		}
	}()
	title = cut(title)
	if !validBeforeParsing(title, movieExtensions, radarrRejectHashedReleasesRegex) {
		return result, false
	}
	// Upstream means to turn a reversed name around here but interpolates a char array, which loses the name. The
	// intent is ported.
	if radarrReversedTitleRegex.is(title) {
		title = unreverse(title, movieExtensions)
	}
	releaseTitle := brackets.Replace(strings.Trim(removeFileExtension(title, movieExtensions), "-_"))
	for _, r := range radarrParserCommonPreSubstitutionRegex {
		releaseTitle = r.replace(releaseTitle)
	}
	simple := radarrSimpleTitleRegex.replace(releaseTitle)
	simple = radarrParserCommonWebsitePrefixRegex.replace(simple)
	simple = radarrParserCommonWebsitePostfixRegex.replace(simple)
	simple = radarrParserCommonCleanTorrentSuffixRegex.replace(simple)
	simple = radarrCleanQualityBracketsRegex.replaceFunc(simple, func(m string) string {
		if parseMovieQualityName(m).unknown() {
			return m
		}
		return ""
	})

	regexes := radarrReportMovieTitleRegex
	if isDir {
		regexes = append(slices.Clip(regexes), radarrReportMovieTitleFolderRegex...)
	}
	for _, re := range regexes {
		within(until)
		matches := re.all(simple)
		if len(matches) == 0 {
			continue
		}
		first := matches[0]
		p, found := fromMovieMatch(first)
		if !found {
			continue
		}
		simpleRelease := radarrSimpleReleaseTitleRegex.replace(releaseTitle, "")
		replaced := p.Title
		if first.has("title") {
			replaced = first.group("title")
		}
		if strings.TrimSpace(replaced) != "" {
			placeholder := "A Movie"
			if strings.Contains(replaced, ".") {
				placeholder = "A.Movie"
			}
			if first.has("title") {
				// The title's position in the simplified name, applied to the release name as upstream does.
				c := first.captures("title")
				last := c[len(c)-1]
				runes := []rune(simpleRelease)
				if last.Index+last.Length > len(runes) {
					panic("title is outside the release name")
				}
				simpleRelease = string(runes[:last.Index]) + placeholder + string(runes[last.Index+last.Length:])
			} else {
				simpleRelease = strings.ReplaceAll(simpleRelease, replaced, placeholder)
			}
		}
		p.ReleaseGroup = movieGroups.parse(simpleRelease)
		if group := first.group("subgroup"); group != "" {
			p.ReleaseGroup = group
		}
		p.HardcodedSubs = hardcodedSubs(title)
		languageTitle := simpleRelease
		if strings.TrimSpace(p.ReleaseGroup) != "" {
			languageTitle = strings.ReplaceAll(languageTitle, p.ReleaseGroup, "RlsGrp")
		}
		p.Languages = movieLanguagesIn(languageTitle)
		p.Quality = parseMovieQuality(title).quality()
		if strings.TrimSpace(p.Edition) == "" {
			p.Edition = edition(simpleRelease)
		}
		if hash := strings.Trim(first.group("hash"), "[]"); hash != "1280x720" {
			p.Hash = hash
		}
		p.ReleaseTitle = releaseTitle
		p.ImdbID = imdbIn(simpleRelease)
		p.TmdbID = tmdbIn(simpleRelease)
		return p, true
	}
	return result, false
}

func fromMovieMatch(m match) (Parsed, bool) {
	if !m.has("title") || m.group("title") == "(" {
		return Parsed{}, false
	}
	name := strings.ReplaceAll(m.group("title"), "_", " ")
	name = radarrNormalizeAlternativeTitleRegex.replace(name, " AKA ")
	name = strings.Trim(radarrRequestInfoRegex.replace(name, ""), " ")
	name = joinAcronyms(strings.Split(name, "."))

	var p Parsed
	p.Year, _ = strconv.Atoi(m.group("year"))
	if m.has("edition") {
		p.Edition = strings.ReplaceAll(m.group("edition"), ".", " ")
	}
	p.Title = name
	p.Titles = []string{name}
	// Delete parentheses of the form (aka ...), then split by AKA.
	unbracketed := radarrBracketedAlternativeTitleRegex.replace(name, "$1 AKA $2")
	for _, alternative := range radarrAlternativeTitleRegex.split(unbracketed) {
		if strings.TrimSpace(alternative) != "" && alternative != name {
			p.Titles = append(p.Titles, alternative)
		}
	}
	return p, true
}

func isInt(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

// joinAcronyms turns the dots of a release name into spaces, keeping those of an acronym such as S.H.I.E.L.D.
func joinAcronyms(parts []string) string {
	var b strings.Builder
	acronym := false
	for n, part := range parts {
		next := ""
		if len(parts) >= n+2 {
			next = parts[n+1]
		}
		lower := strings.ToLower(part)
		single := utf8.RuneCountInString(part) == 1
		switch {
		case single && lower != "a" && !isInt(part) && (acronym || n < len(parts)-1) &&
			(acronym || utf8.RuneCountInString(next) != 1 || !isInt(next)),
			lower == "a" && (acronym || utf8.RuneCountInString(next) == 1),
			lower == "dr":
			b.WriteString(part + ".")
			acronym = true
		default:
			if acronym {
				b.WriteString(" ")
				acronym = false
			}
			b.WriteString(part + " ")
		}
	}
	return strings.Trim(b.String(), " ")
}

func imdbIn(title string) string {
	if m, ok := radarrReportImdbId.find(title); ok {
		if id := m.group("imdbid"); len(id) == 9 || len(id) == 10 {
			return id
		}
	}
	return ""
}

func tmdbIn(title string) int {
	if m, ok := radarrReportTmdbId.find(title); ok {
		id, _ := strconv.Atoi(m.group("tmdbid"))
		return id
	}
	return 0
}

func edition(title string) string {
	if m, ok := radarrReportEditionRegex.find(title); ok && strings.TrimSpace(m.group("edition")) != "" {
		return strings.ReplaceAll(m.group("edition"), ".", " ")
	}
	return ""
}

func hardcodedSubs(title string) string {
	m, ok := radarrHardcodedSubsRegex.last(title)
	switch {
	case ok && m.has("hcsub"):
		return m.group("hcsub")
	case ok && m.has("hc"):
		return "Generic Hardcoded Subs"
	}
	return ""
}

// MovieSceneName is the scene release name, when the name looks like one. It prefers to say no.
func MovieSceneName(name string) (string, bool) {
	if !strings.Contains(name, ".") || strings.Contains(name, " ") {
		return "", false
	}
	p, ok := ParseMovie(name)
	if !ok || p.ReleaseGroup == "" || p.Quality.Name == "Unknown" || strings.TrimSpace(p.Title) == "" ||
		strings.TrimSpace(p.ReleaseTitle) == "" {
		return "", false
	}
	return p.ReleaseTitle, true
}
