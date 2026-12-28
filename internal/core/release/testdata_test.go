package release

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// expected says where each expected field in testdata is found. A new field in the cases fails here until the types
// can hold it.
var expected = map[string]string{
	"absoluteEpisodes": "Parsed.AbsoluteEpisodes", "absoluteEpisodesNotEmpty": "Parsed.AbsoluteEpisodes",
	"airDate": "Parsed.AirDate", "allTitles": "Parsed.Titles", "titles": "Parsed.Titles",
	"dailyPart": "Parsed.DailyPart", "edition": "Parsed.Edition",
	"episodeCount": "Parsed.Episodes", "episodes": "Parsed.Episodes", "firstEpisode": "Parsed.Episodes",
	"singleEpisodeOrZero":             "Parsed.Episodes",
	"firstSpecialAbsoluteEpisode":     "Parsed.SpecialAbsoluteEpisodes",
	"specialAbsoluteEpisodeCount":     "Parsed.SpecialAbsoluteEpisodes",
	"specialAbsoluteEpisodes":         "Parsed.SpecialAbsoluteEpisodes",
	"specialAbsoluteEpisodesNotEmpty": "Parsed.SpecialAbsoluteEpisodes",
	"fullSeason":                      "Parsed.FullSeason", "partialSeason": "Parsed.PartialSeason", "multiSeason": "Parsed.MultiSeason",
	"seasonPart": "Parsed.SeasonPart", "seasonTitle": "Parsed.SeasonTitle", "seasonExtra": "Parsed.SeasonExtra",
	"seasons": "Parsed.Seasons", "splitEpisode": "Parsed.SplitEpisode", "special": "Parsed.Special",
	"releaseType": "Parsed.ReleaseType", "releaseGroup": "Parsed.ReleaseGroup", "releaseHash": "Parsed.Hash",
	"releaseTitle": "Parsed.ReleaseTitle", "hardcodedSubs": "Parsed.HardcodedSubs",
	"title": "Parsed.Title", "titleWithoutYear": "Parsed.TitleWithoutYear", "year": "Parsed.Year",
	"tmdbId": "Parsed.TmdbID", "imdbId": "Parsed.ImdbID",
	"titleEqualsTitleWithoutYear": "Parsed.TitleWithoutYear",
	"languagesContain":            "Parsed.Languages", "languages": "Parsed.Languages", "languageCount": "Parsed.Languages",
	"firstLanguage": "Parsed.Languages", "languagesNotEmpty": "Parsed.Languages",
	"quality": "Quality.Name", "qualityNot": "Quality.Name", "source": "Quality.Source",
	"resolution": "Quality.Resolution", "modifier": "Quality.Modifier", "revisionVersion": "Quality.Version",
	"revisionReal": "Quality.Real", "isRepack": "Quality.IsRepack",
	"sourceDetection": "Quality.SourceDetection", "resolutionDetection": "Quality.ResolutionDetection",
	"language": "Subtitle.Language", "languageTags": "Subtitle.Tags", "rawTitle": "Subtitle.RawTitle",
	// Results of a function rather than a parsed field.
	"cleanTitle": "", "cleanTitleOf": "", "isSceneName": "", "sceneName": "", "possibleSpecial": "",
	"rejected": "", "value": "",
}

func TestTypesHoldEveryExpectedField(t *testing.T) {
	types := map[string]reflect.Type{
		"Parsed": reflect.TypeFor[Parsed](), "Quality": reflect.TypeFor[Quality](), "Subtitle": reflect.TypeFor[Subtitle](),
	}
	for key, field := range expected {
		if field == "" {
			continue
		}
		name, f, _ := strings.Cut(field, ".")
		if _, ok := types[name].FieldByName(f); !ok {
			t.Errorf("%s: no field %s", key, field)
		}
	}
	files, err := filepath.Glob("testdata/*/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test data: %v", err)
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var fixture struct {
			Methods []struct {
				Cases []struct{ Expect map[string]any }
			}
		}
		if err := json.Unmarshal(b, &fixture); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for _, m := range fixture.Methods {
			for _, c := range m.Cases {
				for key := range c.Expect {
					if _, ok := expected[key]; !ok {
						t.Fatalf("%s: nothing holds the expected field %q", file, key)
					}
				}
			}
		}
	}
}
