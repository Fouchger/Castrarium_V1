package release

// Ported from Sonarr (f8e9c8e): src/NzbDrone.Core/Parser/{Parser,SceneChecker}.cs, Parser/Model/ParsedEpisodeInfo.cs

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// errInvalidDate is upstream's InvalidDateException: no later expression is tried.
var errInvalidDate = errors.New("invalid date")

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

var shortMonths = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var brackets = strings.NewReplacer("【", "[", "】", "]")

func reverse(s string) string {
	r := []rune(s)
	slices.Reverse(r)
	return string(r)
}

// unreverse turns a name written backwards around, keeping its extension.
func unreverse(title string, extensions map[string]string) string {
	bare := removeFileExtension(title, extensions)
	return reverse(bare) + title[len(bare):]
}

func hasLetterOrDigit(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

func validBeforeParsing(title string, extensions map[string]string, rejected ...[]*rx) bool {
	lower := strings.ToLower(title)
	if strings.Contains(lower, "password") && strings.Contains(lower, "yenc") || !hasLetterOrDigit(title) {
		return false
	}
	bare := removeFileExtension(title, extensions)
	for _, set := range rejected {
		for _, re := range set {
			if re.is(bare) {
				return false
			}
		}
	}
	return true
}

// ParseSeries reads an episode or season release name, as Sonarr does.
func ParseSeries(name string) (Parsed, bool) {
	p, ok := parseSeries(name, deadline())
	return p.Parsed, ok
}

// seriesResult keeps what the port needs beyond Parsed.
type seriesResult struct {
	Parsed
	miniSeries bool
	tokens     string // what follows the episode numbers
}

func parseSeries(title string, until time.Time) (result seriesResult, ok bool) {
	defer func() {
		// A name that upstream would throw on, or an expression that ran too long, is a name not parsed.
		if recover() != nil {
			result, ok = seriesResult{}, false
		}
	}()
	title = cut(title)
	if !validBeforeParsing(title, seriesExtensions, sonarrRejectHashedReleasesRegexes, sonarrSeasonFolderRegexes) {
		return result, false
	}
	if sonarrReversedTitleRegex.is(title) {
		title = unreverse(title, seriesExtensions)
	}
	releaseTitle := brackets.Replace(removeFileExtension(title, seriesExtensions))
	for _, r := range sonarrParserCommonPreSubstitutionRegex {
		releaseTitle = r.replace(releaseTitle)
	}
	simple := sonarrSimpleTitleRegex.replace(releaseTitle)
	simple = sonarrParserCommonWebsitePrefixRegex.replace(simple)
	simple = sonarrParserCommonWebsitePostfixRegex.replace(simple)
	simple = sonarrParserCommonCleanTorrentSuffixRegex.replace(simple)
	simple = sonarrCleanQualityBracketsRegex.replaceFunc(simple, func(m string) string {
		if parseSeriesQualityName(m).unknown() {
			return m
		}
		return ""
	})
	if m, found := sonarrSixDigitAirDateRegex.find(simple); found {
		year, month, day := m.group("airyear"), m.group("airmonth"), m.group("airday")
		if month != "00" || day != "00" {
			simple = strings.ReplaceAll(simple, m.group("airdate"), fmt.Sprintf("20%s.%s.%s", year, month, day))
		}
	}

	for _, re := range sonarrReportTitleRegex {
		within(until)
		matches := re.all(simple)
		if len(matches) == 0 {
			continue
		}
		r, err := fromMatches(matches, releaseTitle)
		if err != nil {
			break
		}
		if r == nil {
			continue
		}
		if r.FullSeason && containsFold(r.tokens, "Special") {
			r.FullSeason = false
			r.Special = true
		}
		r.Languages = seriesLanguagesIn(r.tokens)
		r.Quality = parseSeriesQuality(title).quality()
		r.ReleaseGroup = seriesGroups.parse(releaseTitle)
		if group := matches[0].group("subgroup"); group != "" {
			r.ReleaseGroup = group
		}
		if hash := strings.Trim(matches[0].group("hash"), "[]()"); hash != "1280x720" {
			r.Hash = hash
		}
		r.ReleaseType = releaseType(r.Parsed)
		return *r, true
	}
	return result, false
}

func releaseType(p Parsed) ReleaseType {
	switch {
	case len(p.Episodes) > 1 || len(p.AbsoluteEpisodes) > 1:
		return MultiEpisode
	case len(p.Episodes) == 1 || len(p.AbsoluteEpisodes) == 1:
		return SingleEpisode
	case p.FullSeason && p.MultiSeason:
		return MultiSeasonPack
	case p.FullSeason:
		return SeasonPack
	}
	return UnknownRelease
}

// PossibleSpecial reports whether the release may be a special that needs matching by title.
func (p Parsed) PossibleSpecial() bool {
	blank := strings.TrimSpace(p.Title) == ""
	season0 := len(p.Seasons) == 0 || p.Seasons[0] == 0
	return p.AirDate == "" && blank && (len(p.Episodes) == 0 || season0 && len(p.Seasons) > 0) ||
		!blank && p.Special ||
		len(p.Episodes) == 1 && p.Episodes[0] == 0
}

func span(first, last int) []int {
	// A release cannot hold this many episodes: it is a number that was never an episode range.
	if last-first >= 10000 {
		panic("episode range too large")
	}
	out := make([]int, 0, last-first+1)
	for i := first; i <= last; i++ {
		out = append(out, i)
	}
	return out
}

// numerals normalises full width and other digits to ASCII.
func numerals(s string) string {
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII && unicode.IsDigit(r) {
			// Each block of decimal digits starts at a code point where the value is 0.
			for _, t := range unicode.Digit.R16 {
				if r >= rune(t.Lo) && r <= rune(t.Hi) {
					return '0' + (r-rune(t.Lo))%10
				}
			}
		}
		return r
	}, norm.NFKC.String(s))
}

func number(s string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(numerals(s))); err == nil {
		return n
	}
	if i := slices.Index(numberWords, strings.ToLower(s)); i >= 0 {
		return i
	}
	panic(s + " isn't a number")
}

func decimal(s string) float64 {
	n, err := strconv.ParseFloat(numerals(s), 64)
	if err != nil {
		panic(err)
	}
	return n
}

// intGroup is Convert.ToInt32 of a group, 0 when it did not match.
func intGroup(m match, name string) int {
	if !m.has(name) {
		return 0
	}
	return number(m.group(name))
}

var dots = strings.NewReplacer(".", " ", "_", " ")

func fromMatches(matches []match, releaseTitle string) (*seriesResult, error) {
	first := matches[0]
	name := dots.Replace(first.group("title"))
	name = strings.Trim(sonarrRequestInfoRegex.replace(name, ""), " ")
	year, _ := strconv.Atoi(first.group("airyear"))
	end := first.end("title")
	r := &seriesResult{Parsed: Parsed{ReleaseTitle: releaseTitle}}

	if year < 1900 {
		r.Seasons = []int{0}
		for _, m := range matches {
			episodes, absolute := m.values("episode"), m.values("absoluteepisode")
			if len(episodes) > 0 {
				from, to := number(episodes[0]), number(episodes[len(episodes)-1])
				if from > to {
					return nil, nil
				}
				r.Episodes = span(from, to)
				end = max(end, m.end("episode"))
				r.Special = r.Special || m.has("special")
				r.SplitEpisode = r.SplitEpisode || m.has("splitepisode")
			}
			if len(absolute) > 0 {
				from, to := decimal(absolute[0]), decimal(absolute[len(absolute)-1])
				if from > to {
					return nil, nil
				}
				if from != float64(int(from)) || to != float64(int(to)) {
					if len(absolute) != 1 {
						return nil, nil // several matches are not allowed for specials
					}
					r.SpecialAbsoluteEpisodes = []float64{from}
					r.Special = true
				} else {
					r.AbsoluteEpisodes = span(int(from), int(to))
					r.Special = r.Special || m.has("special")
				}
				end = max(end, m.end("absoluteepisode"))
			}
			if len(episodes) == 0 && len(absolute) == 0 {
				r.SeasonExtra = strings.TrimSpace(first.group("extras")) != ""
				switch {
				case strings.TrimSpace(first.group("seasonpart")) != "":
					r.SeasonPart = intGroup(first, "seasonpart")
					r.PartialSeason = true
				case first.has("special"):
					r.Special = true
				default:
					r.FullSeason = true
				}
			}
			if len(episodes) == 2 && first.has("episodecount") && episodes[1] == first.group("episodecount") {
				r.Episodes = nil
				r.FullSeason = true
			}
		}

		var seasons []int
		for _, c := range first.captures("season") {
			if n, err := strconv.Atoi(c.String()); err == nil {
				seasons = append(seasons, n)
				end = max(end, c.Index+c.Length)
			}
		}
		slices.Sort(seasons)
		seasons = slices.Compact(seasons)
		switch {
		case len(seasons) == 1 || len(seasons) > 2:
			r.Seasons = seasons
		case len(seasons) == 2:
			r.Seasons = span(seasons[0], seasons[1])
		case len(r.AbsoluteEpisodes) == 0 && len(r.Episodes) > 0:
			// No season and not absolute numbering: a mini series, which is season 1.
			r.Seasons = []int{1}
			r.miniSeries = true
		}
		r.MultiSeason = len(r.Seasons) > 1
	} else {
		var month, day int
		switch {
		case first.has("ambiguousairmonth") && first.has("ambiguousairday"):
			month, day = intGroup(first, "ambiguousairmonth"), intGroup(first, "ambiguousairday")
			if day <= 12 && month <= 12 {
				return nil, errInvalidDate
			}
		case first.has("shortairmonth"):
			var ok bool
			if month, ok = shortMonths[strings.ToLower(first.group("shortairmonth"))]; !ok {
				return nil, errInvalidDate
			}
			day = intGroup(first, "airday")
		default:
			month, day = intGroup(first, "airmonth"), intGroup(first, "airday")
		}
		if month > 12 { // the scene swapped them
			month, day = day, month
		}
		date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local)
		if date.Year() != year || int(date.Month()) != month || date.Day() != day {
			return nil, errInvalidDate
		}
		// Early releases are allowed, dates far in the future are a parse error.
		now := time.Now().AddDate(0, 0, 14)
		if date.After(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)) {
			return nil, errInvalidDate
		}
		if year < 1970 && strings.TrimSpace(first.group("titleyear")) == "" {
			return nil, errInvalidDate
		}
		end = max(end, first.end("airyear"), first.end("airmonth"), first.end("airday"))
		r.Seasons = []int{0}
		r.AirDate = date.Format("2006-01-02")
		r.DailyPart = intGroup(first, "part")
	}

	r.tokens = releaseTitle
	if runes := []rune(releaseTitle); end < len(runes) {
		r.tokens = string(runes[end:])
	}
	r.Title = name
	titleInfo(&r.Parsed, first)
	return r, nil
}

// titleInfo is upstream's SeriesTitleInfo: the year and the alternative titles inside a title.
func titleInfo(p *Parsed, first match) {
	p.TitleWithoutYear = p.Title
	if m, ok := sonarrYearInTitleRegex.find(p.Title); ok {
		p.TitleWithoutYear = m.group("title")
		p.Year, _ = strconv.Atoi(m.group("year"))
	}
	if m, ok := sonarrTitleComponentsRegex.find(p.TitleWithoutYear); ok {
		p.Titles = m.values("title")
	} else if values := first.values("title"); len(values) > 1 {
		for _, v := range values {
			p.Titles = append(p.Titles, dots.Replace(v))
		}
	}
}

// ParseSeriesPath reads a file path, using the folder name where the file name is not enough.
func ParseSeriesPath(path string) (Parsed, bool) {
	p, ok := parseSeriesPath(path, deadline())
	return p.Parsed, ok
}

func parseSeriesPath(path string, until time.Time) (result seriesResult, ok bool) {
	defer func() {
		if recover() != nil {
			result, ok = seriesResult{}, false
		}
	}()
	// Each part is cut, not the path, which may be long before the names that matter.
	name, folder := cut(baseName(path)), cut(parentName(path))
	for _, r := range sonarrParserCommonPathPreSubstitutionRegex {
		name = r.replace(name)
	}
	result, ok = parseSeries(name, until)

	// Parse the folder and file separately, and combine them if both parse.
	if m, found := sonarrSimpleEpisodeNumberRegex.find(name); found && folder != "" &&
		(!ok || result.miniSeries || len(result.AbsoluteEpisodes) > 0) {
		if season, found := sonarrSeasonFolderRegex.find(folder); found && season.has("season") {
			episodes := m.values("episode")
			first, last := number(episodes[0]), number(episodes[len(episodes)-1])
			title := fmt.Sprintf("S%sE%02d", season.group("season"), first)
			if first != last {
				title += fmt.Sprintf("-E%02d", last)
			}
			if m.has("remaining") {
				title += " " + m.group("remaining")
			}
			return parseSeries(title, until)
		}
	}
	if n, err := strconv.Atoi(nameWithoutExtension(name)); !ok && err == nil {
		if result, ok = parseSeries(folder, until); ok {
			switch {
			case slices.Contains(result.AbsoluteEpisodes, n):
				result.AbsoluteEpisodes = []int{n}
			case slices.Contains(result.Episodes, n):
				result.Episodes = []int{n}
			default:
				result, ok = seriesResult{}, false
			}
		}
	}
	if !ok {
		result, ok = parseSeries(folder+" "+name, until)
	}
	if !ok {
		result, ok = parseSeries(folder+extension(name), until)
	}
	return result, ok
}

// ParseSeasonTitle reads a release that names only a season's own title, as anime season packs often do.
func ParseSeasonTitle(name string) (result Parsed, ok bool) {
	defer func() {
		if recover() != nil {
			result, ok = Parsed{}, false
		}
	}()
	name = cut(name)
	releaseTitle := removeFileExtension(name, seriesExtensions)
	if sonarrAnimeSpecialMarkerRegex.is(releaseTitle) {
		return Parsed{}, false
	}
	title := sonarrAnimeSeasonReleaseMetadataRegex.replace(releaseTitle, " ")
	title = strings.TrimSpace(sonarrDuplicateSpacesRegex.replace(title, " "))
	// A bracket left over means the season title could not be taken out.
	if title == "" || strings.ContainsAny(title, "[](){}") {
		return Parsed{}, false
	}
	return Parsed{
		ReleaseTitle: releaseTitle, Title: title, TitleWithoutYear: title,
		FullSeason: true, SeasonTitle: true, ReleaseType: SeasonPack,
		Languages:    seriesLanguagesIn(releaseTitle),
		Quality:      parseSeriesQuality(name).quality(),
		ReleaseGroup: seriesGroups.parse(releaseTitle),
	}, true
}

// SeriesName is the series title in a name, or the whole name cleaned when it does not parse.
func SeriesName(name string) string {
	if p, ok := ParseSeries(name); ok {
		return p.Title
	}
	return CleanSeriesTitle(name)
}

// IsSeriesSceneName reports whether a name looks like a scene release, preferring to say no.
func IsSeriesSceneName(name string) bool {
	if !strings.Contains(name, ".") || strings.Contains(name, " ") {
		return false
	}
	p, ok := ParseSeries(name)
	return ok && p.ReleaseGroup != "" && p.Quality.Name != "Unknown" && strings.TrimSpace(p.Title) != ""
}
