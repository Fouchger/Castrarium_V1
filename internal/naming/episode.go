package naming

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Series is what a name may say about a series.
type Series struct {
	Title, ImdbID        string
	Year, TmdbID, TvdbID int
	// Type is "standard", "daily" or "anime".
	Type string
}

// Episode is what a name may say about an episode.
type Episode struct {
	Season, Number int
	// Absolute is 0 when unknown.
	Absolute       int
	Title, AirDate string
}

var (
	seasonPattern   = regexp.MustCompile(`(?i)\{season(?::0+)?\}`)
	episodePattern  = regexp.MustCompile(`(?i)\{episode(?::0+)?\}`)
	absolutePattern = regexp.MustCompile(`(?i)\{absolute(?::0+)?\}`)
	// "S{season:00}E{episode:00}": the whole, and the letter before the episode.
	seasonEpisodePattern = regexp.MustCompile(`(?i)s?\{season(?::0+)?\}([- ._]?[ex])(\{episode(?::0+)?\})`)
	airDatePattern       = regexp.MustCompile(`(?i)\{Air(\s|\W|_)Date\}`)
	trailingRun          = regexp.MustCompile(`[- ._]+$`)
	seriesTitleToken     = regexp.MustCompile(`(?i)\{Series[- ._](Clean)?Title(The)?(Without)?(Year)?(?::[0-9-]+)?\}`)
	originalToken        = regexp.MustCompile(`(?i)\{original[- ._](?:title|filename)\}`)
	multiPartPattern     = regexp.MustCompile(`(?i)(?::?\s?(?:\(\d+\)|(Part|Pt\.?)\s?\d+))$`)
)

func number(token string, value int) string {
	_, format, _ := strings.Cut(strings.Trim(token, "{}"), ":")
	s := strconv.Itoa(value)
	for len(s) < len(format) {
		s = "0" + s
	}
	return s
}

func fill(s string, p *regexp.Regexp, value int) string {
	return p.ReplaceAllStringFunc(s, func(t string) string { return number(t, value) })
}

// seasonEpisodes writes the season and episode numbers of one or several
// episodes into a format, in the multi-episode style.
func seasonEpisodes(pattern string, episodes []Episode, style int) string {
	for {
		at := seasonEpisodePattern.FindStringSubmatchIndex(pattern)
		if at == nil {
			return pattern
		}
		whole, episodeSeparator, episode := pattern[at[0]:at[1]], pattern[at[2]:at[3]], pattern[at[4]:at[5]]
		// What joins the numbers to the token before them.
		separator := ""
		if before := trailingRun.FindString(pattern[:at[0]]); before != "" && strings.HasSuffix(strings.TrimSuffix(pattern[:at[0]], before), "}") {
			separator = before
		}
		list := episodes
		var repeat string
		switch style {
		case Duplicate:
			repeat = separator + whole
		case Repeat:
			repeat = episodeSeparator + episode
		case Scene:
			repeat = "-" + episodeSeparator + episode
		case Range, PrefixedRange:
			repeat = "-" + episode
			if style == PrefixedRange {
				repeat = "-" + episodeSeparator + episode
			}
			if len(list) > 2 {
				list = []Episode{list[0], list[len(list)-1]}
			}
		default:
			repeat = "-" + episode
		}
		out := fill(whole, episodePattern, list[0].Number)
		for _, e := range list[1:] {
			out += fill(repeat, episodePattern, e.Number)
		}
		pattern = pattern[:at[0]] + fill(out, seasonPattern, episodes[0].Season) + pattern[at[1]:]
	}
}

// absoluteNumbers writes absolute episode numbers, or nothing when they are
// unknown.
func absoluteNumbers(pattern string, anime bool, episodes []Episode, style int) string {
	known := anime && !slices.ContainsFunc(episodes, func(e Episode) bool { return e.Absolute == 0 })
	return absolutePattern.ReplaceAllStringFunc(pattern, func(t string) string {
		if !known {
			return ""
		}
		list := episodes
		if (style == Range || style == PrefixedRange) && len(list) > 2 {
			list = []Episode{list[0], list[len(list)-1]}
		}
		parts := make([]string, len(list))
		for i, e := range list {
			parts[i] = number(t, e.Absolute)
		}
		separator := "-"
		if style == Duplicate || style == Repeat {
			separator = " "
		}
		return strings.Join(parts, separator)
	})
}

func seriesTokens(s Series) handlers {
	h := handlers{}
	withYear := func(title string) string {
		if s.Year == 0 || yearSuffixPattern.MatchString(title) {
			return title
		}
		return title + " (" + strconv.Itoa(s.Year) + ")"
	}
	cleanTheYear := func() string {
		out := cleanTitleThe(titleWithoutYear(s.Title))
		if s.Year != 0 {
			out += " " + strconv.Itoa(s.Year)
		}
		return out
	}
	for name, value := range map[string]func() string{
		"{Series Title}":                    func() string { return s.Title },
		"{Series CleanTitle}":               func() string { return cleanTitle(s.Title) },
		"{Series TitleYear}":                func() string { return withYear(s.Title) },
		"{Series CleanTitleYear}":           func() string { return cleanTitle(withYear(s.Title)) },
		"{Series TitleWithoutYear}":         func() string { return titleWithoutYear(s.Title) },
		"{Series CleanTitleWithoutYear}":    func() string { return cleanTitle(titleWithoutYear(s.Title)) },
		"{Series TitleThe}":                 func() string { return titleThe(s.Title) },
		"{Series CleanTitleThe}":            func() string { return cleanTitleThe(s.Title) },
		"{Series TitleTheYear}":             func() string { return withYear(titleThe(s.Title)) },
		"{Series CleanTitleTheYear}":        cleanTheYear,
		"{Series TitleTheWithoutYear}":      func() string { return titleWithoutYear(titleThe(s.Title)) },
		"{Series CleanTitleTheWithoutYear}": func() string { return cleanTitleThe(titleWithoutYear(s.Title)) },
		"{Series TitleFirstCharacter}":      func() string { return titleFirstCharacter(titleThe(s.Title)) },
	} {
		h.add(name, func(t token) string { return truncate(value(), t.arg) })
	}
	h.value("{Series Year}", strconv.Itoa(s.Year))
	h.value("{ImdbId}", s.ImdbID)
	optional := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	h.value("{TvdbId}", optional(s.TvdbID))
	h.value("{TmdbId}", optional(s.TmdbID))
	h.value("{TvMazeId}", "")
	return h
}

// SeriesFolder is the name of a series' folder.
func (c Config) SeriesFolder(s Series) string {
	name := replaceReservedName(cleanFolderName(replaceTokens(c.SeriesFolderFormat, seriesTokens(s), c)))
	return truncateBytes(name, maxNameBytes)
}

// SeasonFolder is the name of a season's folder.
func (c Config) SeasonFolder(s Series, season int) string {
	h := seriesTokens(s)
	h.add("{Season}", func(t token) string { return number("{season:"+t.arg+"}", season) })
	h.value("{Season Title}", "")
	h.value("{Season CleanTitle}", "")
	format := c.SeasonFolderFormat
	if season == 0 {
		format = c.SpecialsFolderFormat
	}
	name := strings.Trim(cleanFolderName(replaceTokens(format, h, c)), " .-_")
	return truncateBytes(replaceReservedName(name), maxNameBytes)
}

// episodeFormat is the format a series' episodes are named with.
func (c Config) episodeFormat(s Series, episodes []Episode) string {
	switch {
	case s.Type == "daily" && episodes[0].Season > 0:
		return c.DailyEpisodeFormat
	case s.Type == "anime":
		return c.AnimeEpisodeFormat
	}
	return c.StandardEpisodeFormat
}

// EpisodeFormat is the format used for a type of series.
func (c Config) EpisodeFormat(seriesType string, season int) string {
	return c.episodeFormat(Series{Type: seriesType}, []Episode{{Season: season}})
}

// RequiresEpisodeTitle reports whether naming a series' episodes uses their
// titles.
func (c Config) RequiresEpisodeTitle(seriesType string, season int) bool {
	if !c.RenameEpisodes {
		return false
	}
	for _, m := range tokenPattern.FindAllStringSubmatch(c.EpisodeFormat(seriesType, season), -1) {
		if key := tokenKey(m[3]); key == "episodetitle" || key == "episodecleantitle" {
			return true
		}
	}
	return false
}

func episodeTitle(titles []string, separator, arg string, limit int) string {
	if n, _ := strconv.Atoi(arg); n > 0 {
		limit = min(limit, n)
	}
	joined := strings.Join(titles, " "+separator+" ")
	if len(joined) <= limit {
		return joined
	}
	first, last := titles[0], titles[len(titles)-1]
	if len(titles) > 1 && len(first)+len(last)+3 <= limit {
		return strings.TrimRight(first, " .") + "..." + last
	}
	if len(titles) > 1 && len(first)+3 <= limit {
		return strings.TrimRight(first, " .") + "..."
	}
	return truncateBytes(first, limit)
}

func episodeTitles(episodes []Episode) []string {
	var titles []string
	add := func(t string) {
		if !slices.Contains(titles, t) {
			titles = append(titles, t)
		}
	}
	for _, e := range episodes {
		t := strings.TrimRight(e.Title, " .?")
		if len(episodes) > 1 {
			t = strings.TrimSpace(multiPartPattern.ReplaceAllString(t, ""))
		}
		add(t)
	}
	return titles
}

// EpisodeFileName is the name of the file holding episodes, without its
// extension. A "/" in the format makes folders.
func (c Config) EpisodeFileName(s Series, episodes []Episode, f File) string {
	if !c.RenameEpisodes || len(episodes) == 0 {
		return f.originalTitle(c)
	}
	episodes = slices.Clone(episodes)
	slices.SortFunc(episodes, func(a, b Episode) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	var parts []string
	for _, pattern := range strings.FieldsFunc(c.episodeFormat(s, episodes), func(r rune) bool { return r == '/' || r == '\\' }) {
		identified := seasonEpisodePattern.MatchString(pattern) || absolutePattern.MatchString(pattern) || airDatePattern.MatchString(pattern)
		pattern = seasonEpisodes(pattern, episodes, c.MultiEpisodeStyle)
		pattern = absoluteNumbers(pattern, s.Type == "anime", episodes, c.MultiEpisodeStyle)

		h := seriesTokens(s)
		h.add("{Season}", func(t token) string { return number("{season:"+t.arg+"}", episodes[0].Season) })
		h.add("{Episode}", func(t token) string { return number("{episode:"+t.arg+"}", episodes[0].Number) })
		airDate := "Unknown"
		if episodes[0].AirDate != "" {
			airDate = strings.ReplaceAll(episodes[0].AirDate, "-", " ")
		}
		h.value("{Air Date}", airDate)
		addFileTokens(h, c, f, "Sonarr", !identified || f.SceneName != "")
		h.value("{Release Hash}", "")

		titled := func(limit int) string {
			titles := episodeTitles(episodes)
			h.add("{Episode Title}", func(t token) string { return episodeTitle(titles, "+", t.arg, limit) })
			clean := make([]string, len(titles))
			for i, title := range titles {
				clean[i] = cleanTitle(title)
			}
			h.add("{Episode CleanTitle}", func(t token) string { return episodeTitle(clean, "and", t.arg, limit) })
			part := collapseSeparators(strings.TrimSpace(replaceTokens(pattern, h, c)))
			return trailingSeparators.ReplaceAllString(part, "")
		}
		// Episode titles give way when the name would be too long.
		limit := maxNameBytes - 30
		part := titled(limit)
		for len(part) > maxNameBytes-30 && limit > 0 {
			limit -= len(part) - (maxNameBytes - 30)
			part = titled(max(limit, 0))
		}
		parts = append(parts, replaceReservedName(truncateBytes(part, maxNameBytes-30)))
	}
	return strings.Join(parts, "/")
}
