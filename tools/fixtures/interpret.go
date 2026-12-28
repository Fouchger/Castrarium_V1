package main

// Turns one upstream test case into input and expected fields by interpreting the assertions in the test method.
// Anything it does not recognise is an error, so a case can never be emitted without its expectations.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Case is one extracted expectation.
type Case struct {
	Input string `json:"input"`
	// Via is set when upstream reads the value off a whole parse rather than the function the operation names.
	Via string `json:"via,omitempty"`
	// InputOffsetDays is set when upstream builds the input from today's date: the harness replaces
	// {year}, {month} and {day} in Input, and in Expect.airDate, with today plus this many days.
	InputOffsetDays *int           `json:"inputOffsetDays,omitempty"`
	Expect          map[string]any `json:"expect"`
}

// calls maps a mapping file operation to the upstream call whose argument is the case input.
var calls = map[string][]string{
	"series":          {"Parser.ParseTitle"},
	"seriesPath":      {"Parser.ParsePath"},
	"seriesName":      {"Parser.ParseSeriesName"},
	"seasonTitle":     {"Parser.ParseSeasonTitle"},
	"movie":           {"Parser.ParseMovieTitle"},
	"moviePath":       {"Parser.ParseMoviePath"},
	"quality":         {"QualityParser.ParseQuality"},
	"releaseGroup":    {"ReleaseGroupParser.ParseReleaseGroup", "Parser.ParsePath"},
	"language":        {"LanguageParser.ParseLanguages", "Parser.ParseTitle", "Parser.ParseMovieTitle"},
	"subtitleLang":    {"LanguageParser.ParseSubtitleLanguage"},
	"subtitleInfo":    {"LanguageParser.ParseSubtitleLanguageInformation"},
	"episodeTitle":    {"Parser.NormalizeEpisodeTitle"},
	"imdbId":          {"Parser.NormalizeImdbId"},
	"isoLanguage":     {"IsoLanguages.Find"},
	"sceneName":       {"SceneChecker.IsSceneTitle", "SceneChecker.GetSceneTitle"},
	"cleanTitle":      {".CleanSeriesTitle", ".CleanMovieTitle"},
	"cleanMovieTitle": {".CleanMovieTitle"},
}

// subjects maps what upstream asserts on to the expected field name.
var subjects = map[string]string{
	"": "result",

	"SeriesTitle": "title", "PrimaryMovieTitle": "title",
	"SeasonNumbers": "seasons", "EpisodeNumbers": "episodes",
	"AbsoluteEpisodeNumbers": "absoluteEpisodes", "SpecialAbsoluteEpisodeNumbers": "specialAbsoluteEpisodes",
	"AbsoluteEpisodeNumbers.Single()":       "absoluteEpisodes",
	"EpisodeNumbers.First()":                "firstEpisode",
	"EpisodeNumbers[0]":                     "firstEpisode",
	"EpisodeNumbers.SingleOrDefault()":      "singleEpisodeOrZero",
	"SpecialAbsoluteEpisodeNumbers.First()": "firstSpecialAbsoluteEpisode",
	"FullSeason":                            "fullSeason",
	"IsPartialSeason":                       "partialSeason",
	"IsMultiSeason":                         "multiSeason",
	"IsSeasonExtra":                         "seasonExtra",
	"IsSplitEpisode":                        "splitEpisode",
	"IsSeasonTitle":                         "seasonTitle",
	"Special":                               "special",
	"IsPossibleSpecialEpisode":              "possibleSpecial",
	"SeasonPart":                            "seasonPart",
	"DailyPart":                             "dailyPart",
	"AirDate":                               "airDate",
	"ReleaseType":                           "releaseType",
	"ReleaseGroup":                          "releaseGroup",
	"ReleaseHash":                           "releaseHash",
	"ReleaseTitle":                          "releaseTitle",
	"Quality":                               "quality",
	"Quality.Quality":                       "quality",
	"Quality.Source":                        "source",
	"Source":                                "source",
	"Quality.Resolution":                    "resolution",
	"Quality.Modifier":                      "modifier",
	"Quality.SourceDetectionSource":         "sourceDetection",
	"SourceDetectionSource":                 "sourceDetection",
	"Quality.ResolutionDetectionSource":     "resolutionDetection",
	"ResolutionDetectionSource":             "resolutionDetection",
	"Revision.Version":                      "revisionVersion",
	"Revision.Real":                         "revisionReal",
	"Revision.IsRepack":                     "isRepack",
	"Languages":                             "languages",
	"Languages.Count":                       "languageCount",
	"Languages.First()":                     "firstLanguage",
	"First().Id":                            "firstLanguage",
	"Language":                              "language",
	"LanguageTags":                          "languageTags",
	"RawTitle":                              "rawTitle",
	"MovieTitle.CleanMovieTitle()":          "cleanTitle",
	"CleanSeriesTitle()":                    "cleanTitle",
	"CleanMovieTitle()":                     "cleanTitle",
	"Title":                                 "title",
	"TitleWithoutYear":                      "titleWithoutYear",
	"Year":                                  "year",
	"AllTitles":                             "allTitles",
	"TmdbId":                                "tmdbId",
	"ImdbId":                                "imdbId",
	"Edition":                               "edition",
	"HardcodedSubs":                         "hardcodedSubs",
	"SeriesTitleInfo.Year":                  "year",
	"SeriesTitleInfo.TitleWithoutYear":      "titleWithoutYear",
	"SeriesTitleInfo.AllTitles":             "allTitles",
}

var lists = map[string]bool{
	"seasons": true, "episodes": true, "absoluteEpisodes": true, "specialAbsoluteEpisodes": true,
	"allTitles": true, "languageTags": true,
}

// env is one case's arguments while its method body is interpreted.
type env struct {
	values map[string]any
	used   map[string]bool
	locals map[string]any
}

func (e *env) lookup(name string) (any, bool) {
	if v, ok := e.locals[name]; ok && name != "replaceUnicode" {
		if _, isParam := e.values[name]; isParam {
			e.used[name] = true
		}
		return v, true
	}
	if v, ok := e.values[name]; ok {
		e.used[name] = true
		return v, true
	}
	v, ok := e.locals[name]
	return v, ok
}

func render(t []token) string {
	var b strings.Builder
	for _, x := range t {
		if x.kind == tString {
			b.WriteString(strconv.Quote(x.text))
		} else {
			b.WriteString(x.text)
		}
	}
	return b.String()
}

// number keeps a literal valid as JSON: C# allows leading zeros, such as 001.
func number(s string) json.Number {
	if i, err := strconv.Atoi(s); err == nil {
		return json.Number(strconv.Itoa(i))
	}
	return json.Number(s)
}

// eval resolves a literal, an enum member, a parameter or one of the few expressions the fixtures use.
func (e *env) eval(t []token) (any, error) {
	if len(t) == 0 {
		return nil, fmt.Errorf("empty expression")
	}
	// Drop .AsOsAgnostic(): paths stay as written and the harness adapts them.
	if n := len(t); n > 4 && t[n-3].text == "AsOsAgnostic" {
		t = t[:n-4]
	}
	if s := render(t); strings.HasPrefix(s, "Language.All.Single(") {
		return e.eval(t[len(t)-2 : len(t)-1])
	} else if strings.HasPrefix(s, "Path.Combine(") {
		parts := []string{}
		for _, a := range split(t[4 : len(t)-1]) {
			v, err := e.eval(a)
			if err != nil {
				return nil, err
			}
			parts = append(parts, fmt.Sprint(v))
		}
		return strings.Join(parts, `\`), nil
	} else if strings.HasPrefix(s, "Language.") && strings.HasSuffix(s, ".Id") {
		t = t[:len(t)-2]
	}
	// A cast: (decimal)x or (Language)x.
	if len(t) > 3 && t[0].is("(") && t[2].is(")") {
		return e.eval(t[3:])
	}
	s := render(t)
	if len(t) == 1 {
		switch x := t[0]; {
		case x.kind == tString:
			return x.text, nil
		case x.kind == tNumber:
			return number(x.text), nil
		case x.text == "true" || x.text == "false":
			return x.text == "true", nil
		case x.text == "null":
			return nil, nil
		default:
			if v, ok := e.lookup(x.text); ok {
				return v, nil
			}
		}
		return nil, fmt.Errorf("unknown name %q", s)
	}
	if t[0].is("-") && len(t) == 2 && t[1].kind == tNumber {
		return number("-" + t[1].text), nil
	}
	// new[] {...}, new int[] {...}, new string[] {...}, new object[] {...}
	if t[0].is("new") || t[0].is("[") {
		open := 0
		if t[0].is("new") {
			for open < len(t) && !t[open].is("{") {
				open++
			}
		}
		// new string[0]
		if open == len(t) && strings.HasSuffix(render(t), "[0]") {
			return []any{}, nil
		}
		if open < len(t) {
			end, err := closing(t, open)
			if err != nil {
				return nil, err
			}
			out := []any{}
			for _, item := range split(t[open+1 : end]) {
				v, err := e.eval(item)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			return out, nil
		}
	}
	// Enum members: Quality.WEBDL720p, Language.French, Resolution.R720p, ...
	if len(t) == 3 && t[1].is(".") {
		switch t[0].text {
		case "Quality", "Language", "QualitySource", "Resolution", "Modifier", "QualityDetectionSource", "ReleaseType":
			return t[2].text, nil
		}
		if t[2].text == "Length" {
			if v, ok := e.lookup(t[0].text); ok {
				if l, ok := v.([]any); ok {
					return len(l), nil
				}
			}
		}
	}
	if s == "airDate.ToString(Episode.AIR_DATE_FORMAT)" || s == "twoDaysFromNow.ToString(Episode.AIR_DATE_FORMAT)" {
		v, ok := e.locals["airDate"]
		if !ok {
			return nil, fmt.Errorf("airDate is not defined")
		}
		return v, nil
	}
	return nil, fmt.Errorf("unknown expression %q", s)
}

// statements splits a method body. Braces that belong to an initializer stay inside their statement.
func statements(body []token) [][]token {
	var out [][]token
	start, depth := 0, 0
	init := []bool{} // one entry per open brace: true if it is an initializer
	for i, x := range body {
		if x.kind != tPunct {
			continue
		}
		cut := false
		switch x.text {
		case "(", "[":
			depth++
		case ")", "]":
			depth--
		case "{":
			isInit := depth > 0 || (i > 0 && (body[i-1].is("]") || body[i-1].is("new") || body[i-1].is("=")))
			control := i > start && (body[start].is("using") || body[start].is("foreach") || body[start].is("for") || body[start].is("if") || body[start].is("try"))
			for j := i - 1; !isInit && !control && j >= start; j-- {
				isInit = body[j].is("new")
			}
			init = append(init, isInit)
			cut = !isInit
		case "}":
			n := len(init) - 1
			cut = !init[n]
			init = init[:n]
		case ";":
			cut = depth == 0
		}
		if cut {
			if i > start {
				out = append(out, body[start:i])
			}
			start = i + 1
		}
	}
	if start < len(body) {
		out = append(out, body[start:])
	}
	return out
}

// assertion splits "subject.Should().Verb(args)".
func assertion(st []token) (subject []token, verb string, args []token, ok bool, err error) {
	for i := 0; i+5 < len(st); i++ {
		if st[i].is(".") && st[i+1].is("Should") && st[i+2].is("(") && st[i+3].is(")") && st[i+4].is(".") {
			end, err := closing(st, i+6)
			if err != nil {
				return nil, "", nil, false, err
			}
			if end != len(st)-1 {
				return nil, "", nil, false, fmt.Errorf("chained assertion %q", render(st))
			}
			return st[:i], st[i+5].text, st[i+7 : end], true, nil
		}
	}
	return nil, "", nil, false, nil
}

// findCall returns the argument list of the first use of one of the operation's upstream calls.
func findCall(body []token, names []string) (receiver, args []token, found bool, err error) {
	for _, name := range names {
		for i := range body {
			if !body[i].is("(") || i == 0 {
				continue
			}
			fn := body[i-1].text
			var match bool
			if suffix, method := strings.CutPrefix(name, "."); method {
				match = fn == suffix && i >= 3 && body[i-2].is(".")
				if match {
					receiver = body[i-3 : i-2]
				}
			} else {
				class, f, _ := strings.Cut(name, ".")
				match = fn == f && i >= 3 && body[i-2].is(".") && body[i-3].text == class
			}
			if match {
				end, err := closing(body, i)
				if err != nil {
					return nil, nil, false, err
				}
				return receiver, body[i+1 : end], true, nil
			}
		}
	}
	return nil, nil, false, nil
}

// expectation records one assertion in the expected fields.
func (e *env) expectation(expect map[string]any, subject []token, verb string, args []token) error {
	// Strip the variable or the parser call the assertion starts from, leaving the property path.
	s := render(subject)
	for _, p := range []string{"result", "parsed", "movieInfo", "movie", "subtitleTitleInfo", "seriesTitleInfo", "parsedEpisodeInfo"} {
		if s == p {
			s = ""
		} else if rest, ok := strings.CutPrefix(s, p+"."); ok {
			s = rest
		} else if rest, ok := strings.CutPrefix(s, p+"["); ok {
			s = "[" + rest
		} else {
			continue
		}
		if p == "seriesTitleInfo" {
			s = "SeriesTitleInfo." + s
		}
		break
	}
	for i := range subject {
		if subject[i].is("(") && i > 0 && (strings.HasPrefix(subject[i-1].text, "Parse") || subject[i-1].text == "Find" || subject[i-1].text == "IsSceneTitle" || subject[i-1].text == "GetSceneTitle" || subject[i-1].text == "NormalizeImdbId") {
			end, err := closing(subject, i)
			if err != nil {
				return err
			}
			s = strings.TrimPrefix(render(subject[end+1:]), ".")
			switch subject[i-1].text {
			case "IsSceneTitle":
				s = "IsSceneTitle"
			case "GetSceneTitle":
				s = "SceneTitle"
			}
			break
		}
	}
	// "literal".CleanMovieTitle() and title.CleanMovieTitle() are the value under test.
	if len(subject) > 2 && subject[1].is(".") && strings.HasPrefix(subject[2].text, "Clean") {
		s = subject[2].text + "()"
	}

	field, ok := subjects[s]
	switch s {
	case "IsSceneTitle":
		field, ok = "isSceneName", true
	case "SceneTitle":
		field, ok = "sceneName", true
	}
	if !ok {
		return fmt.Errorf("unknown assertion subject %q", s)
	}

	var value any
	if len(args) > 0 {
		var err error
		if value, err = e.eval(split(args)[0]); err != nil {
			return err
		}
		if n := len(split(args)); n > 1 {
			all := []any{}
			for _, a := range split(args) {
				v, err := e.eval(a)
				if err != nil {
					return err
				}
				all = append(all, v)
			}
			value = all
		}
	}
	list := func(v any) any {
		if l, ok := v.([]any); ok {
			return l
		}
		return []any{v}
	}
	set := func(k string, v any) error {
		if old, ok := expect[k]; ok && fmt.Sprint(old) != fmt.Sprint(v) {
			return fmt.Errorf("two different expectations for %s", k)
		}
		expect[k] = v
		return nil
	}

	switch verb {
	case "NotBeNull":
		return nil
	case "BeNull":
		if field == "result" {
			return set("rejected", true)
		}
		return set(field, nil)
	case "BeTrue":
		return set(field, true)
	case "BeFalse":
		return set(field, false)
	case "BeEmpty":
		return set(field, []any{})
	case "NotBeEmpty", "NotBeNullOrEmpty":
		return set(field+"NotEmpty", true)
	case "HaveCount":
		return set(strings.TrimSuffix(field, "s")+"Count", value)
	case "NotBe":
		return set(field+"Not", value)
	case "Contain":
		if field == "result" || field == "languages" {
			l, _ := expect["languagesContain"].([]any)
			expect["languagesContain"] = append(l, value)
			return nil
		}
		return fmt.Errorf("Contain on %s", field)
	case "Be", "Equal", "BeEquivalentTo":
		if field == "result" {
			field = "value"
		}
		if strings.HasSuffix(s, ".Single()") || lists[field] {
			value = list(value)
		}
		return set(field, value)
	}
	return fmt.Errorf("unknown assertion verb %q", verb)
}
