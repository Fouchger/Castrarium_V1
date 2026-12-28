package release

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fixtureCase struct {
	Input           string
	Via             string
	InputOffsetDays *int
	Expect          map[string]any
}

// run parses one input the way the upstream test did and returns a lookup of what was read.
func run(series bool, op, input string) (get func(key string) any, rejected bool) {
	var p Parsed
	var sub Subtitle
	ok := true
	values := map[string]any{}

	defer func() {
		if strings.HasPrefix(op, "subtitle") {
			values["title"] = sub.Title
		}
	}()
	switch op {
	case "series":
		p, ok = ParseSeries(input)
	case "seriesPath":
		p, ok = ParseSeriesPath(input)
	case "seasonTitle":
		p, ok = ParseSeasonTitle(input)
	case "seriesName":
		p.Title = SeriesName(input)
	case "movie", "movieTitles":
		p, ok = ParseMovie(input)
	case "movieFolder":
		p, ok = ParseMovieFolder(input)
	case "moviePath":
		p, ok = ParseMoviePath(input)
	case "quality", "verifyQuality", "verifyQualityFormats", "ownQualityName":
		if series {
			p.Quality = SeriesQuality(input)
		} else {
			p.Quality = MovieQuality(input)
		}
	case "releaseGroup":
		if series {
			p.ReleaseGroup = SeriesReleaseGroup(input)
		} else {
			p.ReleaseGroup = MovieReleaseGroup(input)
		}
	case "language":
		if series {
			p.Languages = SeriesLanguages(input)
		} else {
			p.Languages = MovieLanguages(input)
		}
	case "subtitleLang":
		if series {
			sub.Language = SeriesSubtitleLanguage(input)
		} else {
			sub.Language = MovieSubtitleLanguage(input)
		}
	case "subtitleInfo":
		if series {
			sub = SeriesSubtitle(input)
		} else {
			sub = MovieSubtitle(input)
		}
	case "isoLanguage":
		if series {
			sub.Language, ok = SeriesIsoLanguage(input)
		} else {
			sub.Language, ok = MovieIsoLanguage(input)
		}
	case "episodeTitle":
		values["value"] = NormalizeEpisodeTitle(input)
	case "imdbId":
		values["value"] = NormalizeImdbID(input)
	case "cleanTitle", "wordFormats", "cleanMovieTitle":
		if series {
			values["cleanTitle"] = CleanSeriesTitle(input)
		} else {
			values["cleanTitle"] = CleanMovieTitle(input)
		}
	case "sceneName":
		if series {
			values["isSceneName"] = IsSeriesSceneName(input)
		} else {
			name, scene := MovieSceneName(input)
			values["isSceneName"], values["sceneName"] = scene, name
		}
	default:
		panic("unknown operation " + op)
	}

	first := func(s []int) any {
		if len(s) == 0 {
			return nil
		}
		return s[0]
	}
	return func(key string) any {
		if v, found := values[key]; found {
			return v
		}
		switch key {
		case "title":
			return p.Title
		case "titles", "allTitles":
			return p.Titles
		case "titleWithoutYear":
			return p.TitleWithoutYear
		case "titleEqualsTitleWithoutYear":
			return p.Title == p.TitleWithoutYear
		case "year":
			return p.Year
		case "tmdbId":
			return p.TmdbID
		case "imdbId":
			return p.ImdbID
		case "seasons":
			return p.Seasons
		case "episodes":
			return p.Episodes
		case "firstEpisode":
			return first(p.Episodes)
		case "singleEpisodeOrZero":
			if len(p.Episodes) == 1 {
				return p.Episodes[0]
			}
			return 0
		case "episodeCount":
			return len(p.Episodes)
		case "absoluteEpisodes":
			return p.AbsoluteEpisodes
		case "absoluteEpisodesNotEmpty":
			return len(p.AbsoluteEpisodes) > 0
		case "specialAbsoluteEpisodes":
			return p.SpecialAbsoluteEpisodes
		case "specialAbsoluteEpisodesNotEmpty":
			return len(p.SpecialAbsoluteEpisodes) > 0
		case "specialAbsoluteEpisodeCount":
			return len(p.SpecialAbsoluteEpisodes)
		case "firstSpecialAbsoluteEpisode":
			if len(p.SpecialAbsoluteEpisodes) == 0 {
				return nil
			}
			return p.SpecialAbsoluteEpisodes[0]
		case "airDate":
			return p.AirDate
		case "dailyPart":
			return p.DailyPart
		case "fullSeason":
			return p.FullSeason
		case "partialSeason":
			return p.PartialSeason
		case "multiSeason":
			return p.MultiSeason
		case "seasonPart":
			return p.SeasonPart
		case "seasonTitle":
			return p.SeasonTitle
		case "seasonExtra":
			return p.SeasonExtra
		case "splitEpisode":
			return p.SplitEpisode
		case "special":
			return p.Special
		case "possibleSpecial":
			return p.PossibleSpecial()
		case "releaseType":
			return p.ReleaseType
		case "releaseGroup":
			return p.ReleaseGroup
		case "releaseHash":
			return p.Hash
		case "releaseTitle":
			return p.ReleaseTitle
		case "edition":
			return p.Edition
		case "hardcodedSubs":
			return p.HardcodedSubs
		case "languages":
			return p.Languages
		case "languageCount":
			return len(p.Languages)
		case "languagesNotEmpty":
			return len(p.Languages) > 0
		case "firstLanguage":
			if len(p.Languages) == 0 {
				return nil
			}
			return p.Languages[0]
		case "quality", "qualityNot":
			return memberName(series, p.Quality.Name)
		case "source":
			return p.Quality.Source
		case "resolution":
			if p.Quality.Resolution == 0 {
				return "Unknown"
			}
			return fmt.Sprintf("R%dp", p.Quality.Resolution)
		case "modifier":
			return p.Quality.Modifier
		case "revisionVersion":
			return p.Quality.Version
		case "revisionReal":
			return p.Quality.Real
		case "isRepack":
			return p.Quality.IsRepack
		case "sourceDetection":
			return p.Quality.SourceDetection
		case "resolutionDetection":
			return p.Quality.ResolutionDetection
		case "language":
			return sub.Language
		case "languageTags":
			return sub.Tags
		case "rawTitle":
			return sub.RawTitle
		}
		return "no such key " + key
	}, !ok
}

func memberName(series bool, name string) string {
	table := movieQualities
	if series {
		table = seriesQualities
	}
	for _, d := range table {
		if d.name == name {
			return d.member
		}
	}
	return name
}

// canonical writes a value so that upstream's expectation and ours compare as text: empty and absent are alike, and
// Radarr's PortugueseBR is PortugueseBrazil.
func canonical(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	s := strings.ReplaceAll(string(b), `"PortugueseBR"`, `"PortugueseBrazil"`)
	switch s {
	case "null", "[]", `""`:
		return ""
	}
	return s
}

func unordered(v any) string {
	b, _ := json.Marshal(v)
	var list []string
	if json.Unmarshal(b, &list) != nil {
		return canonical(v)
	}
	for i := range list {
		if list[i] == "PortugueseBR" {
			list[i] = "PortugueseBrazil"
		}
	}
	slices.Sort(list)
	return strings.Join(list, ",")
}

// check returns what differs from upstream's expectation, or "".
func check(series bool, op string, c fixtureCase) string {
	input := c.Input
	var date time.Time
	if c.InputOffsetDays != nil {
		date = time.Now().AddDate(0, 0, *c.InputOffsetDays)
		input = dated(input, date)
		op = "series"
	}
	op = strings.TrimSuffix(op, ":titleEqualsTitleWithoutYear")
	if c.Via != "" {
		op = c.Via
	}
	get, rejected := run(series, op, input)

	if c.Expect["rejected"] == true {
		if !rejected {
			return "parsed, upstream rejects it"
		}
		return ""
	}
	if rejected {
		return "not parsed"
	}
	clean := CleanMovieTitle
	if series {
		clean = CleanSeriesTitle
	}
	var diffs []string
	for _, key := range slices.Sorted(mapKeys(c.Expect)) {
		want := c.Expect[key]
		if s, ok := want.(string); ok && c.InputOffsetDays != nil {
			want = dated(s, date)
		}
		var got any
		var same bool
		switch key {
		case "rejected":
			continue
		case "cleanTitleOf":
			got = clean(get("title").(string))
			same = got == clean(want.(string))
		case "languagesContain":
			got = get("languages")
			have := strings.Split(unordered(got), ",")
			same = true
			for _, l := range strings.Split(unordered(want), ",") {
				same = same && slices.Contains(have, l)
			}
		case "languages", "languageTags":
			got = get(key)
			same = unordered(got) == unordered(want)
		case "qualityNot":
			got = get(key)
			same = canonical(got) != canonical(want)
		default:
			got = get(key)
			same = canonical(got) == canonical(want)
		}
		if !same {
			diffs = append(diffs, fmt.Sprintf("%s: got %s want %s", key, canonical(got), canonical(want)))
		}
	}
	return strings.Join(diffs, "; ")
}

func mapKeys(m map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func dated(s string, d time.Time) string {
	return strings.NewReplacer("{year}", d.Format("2006"), "{month}", d.Format("01"), "{day}", d.Format("02")).Replace(s)
}

// TestUpstreamCases runs every case taken from Sonarr and Radarr. A case that does not pass is listed in skip.json
// with the reason; a listed case that passes fails the test, so the list only shrinks.
func TestUpstreamCases(t *testing.T) {
	var skip map[string]string
	b, err := os.ReadFile("skip.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &skip); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("testdata/*/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test data: %v", err)
	}
	seen := map[string]bool{}
	total := 0
	for _, file := range files {
		if filepath.Base(file) == "manifest.json" {
			continue
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var fixture struct {
			Source  string
			Methods []struct {
				Name, Op string
				Cases    []fixtureCase
			}
		}
		if err := json.Unmarshal(b, &fixture); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		for _, m := range fixture.Methods {
			for _, c := range m.Cases {
				total++
				id := fixture.Source + "/" + name + "." + m.Name + ": " + c.Input
				diff := check(fixture.Source == "Sonarr", m.Op, c)
				_, skipped := skip[id]
				seen[id] = true
				switch {
				case diff != "" && !skipped:
					t.Errorf("%s [%s]\n\t%s", id, m.Op, diff)
				case diff == "" && skipped:
					t.Errorf("%s passes: take it out of skip.json", id)
				}
			}
		}
	}
	for id, reason := range skip {
		if !seen[id] || reason == "" {
			t.Errorf("skip.json: %q needs to name a case and give a reason", id)
		}
	}
	t.Logf("%d cases, %d skipped", total, len(skip))
}

// Upstream's CrapParserFixture checks random names with generated input, which cannot be extracted.
func TestRandomNamesDoNotParse(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var names []string
	hash := []byte("CRAPPY TEST SEED")
	for range 100 {
		sum := md5.Sum(hash)
		hash = fmt.Appendf(nil, "%X", sum)
		names = append(names, string(hash))
	}
	for _, length := range []int{32, 40} {
		for range 500 {
			b := make([]byte, length)
			for i := range b {
				b[i] = letters[random.IntN(len(letters))]
			}
			names = append(names, string(b))
		}
	}
	for _, name := range names {
		if p, ok := ParseSeries(name); ok {
			t.Errorf("series parsed %q as %q", name, p.Title)
		}
		if p, ok := ParseSeries(name + ".mkv"); ok {
			t.Errorf("series parsed %q.mkv as %q", name, p.Title)
		}
	}
}

// The names that matter are at the end of a path, however long the folders above them are.
func TestLongPathKeepsItsNames(t *testing.T) {
	folders := strings.Repeat("/a-long-folder-name", 100)
	if p, ok := ParseSeriesPath(folders + "/Series Title/Season 1/Series.Title.S01E02.720p.mkv"); !ok || p.Title != "Series Title" {
		t.Errorf("series: %q, %v", p.Title, ok)
	}
	if p, ok := ParseMoviePath(folders + "/Movie.Title.2020.1080p.BluRay-GROUP.mkv"); !ok || p.Title != "Movie Title" {
		t.Errorf("movie: %q, %v", p.Title, ok)
	}
}

// A parse that has used its budget reads nothing.
func TestSpentBudgetParsesNothing(t *testing.T) {
	spent := time.Now().Add(-time.Second)
	if _, ok := parseSeries("Series.Title.S01E02.720p", spent); ok {
		t.Error("series parsed")
	}
	if _, ok := parseMovie("Movie.Title.2020.1080p", false, spent); ok {
		t.Error("movie parsed")
	}
}

// A long or hostile name must come back, parsed or not.
func TestHostileNamesReturn(t *testing.T) {
	for _, name := range []string{
		strings.Repeat("a.", 100000), strings.Repeat("S01E01", 5000), strings.Repeat("[", 3000) + "1080p",
		"Show - 1-999999999 [1080p]", "", "\x00", "🎬.2020.1080p",
	} {
		ParseSeries(name)
		ParseSeriesPath(name)
		ParseSeasonTitle(name)
		ParseMovie(name)
		ParseMoviePath(name)
		SeriesQuality(name)
		MovieQuality(name)
		SeriesLanguages(name)
		MovieLanguages(name)
		SeriesSubtitle(name)
		MovieSubtitle(name)
		SeriesReleaseGroup(name)
		MovieReleaseGroup(name)
		CleanSeriesTitle(name)
		CleanMovieTitle(name)
		NormalizeEpisodeTitle(name)
		NormalizeImdbID(name)
	}
}
