package main

import (
	"reflect"
	"strings"
	"testing"
)

const sample = `
namespace X
{
    public class SampleFixture
    {
        [TestCase("Show.S01E02", "Show", 2)]
        // [TestCase("Removed.S01E02", "Removed", 2)]
        public void should_parse(string postTitle, string title, int episode)
        {
            var result = Parser.Parser.ParseTitle(postTitle);
            result.SeriesTitle.Should().Be(title);
            result.EpisodeNumbers.First().Should().Be(episode);
        }
    }
}`

func extractSample(t *testing.T, src string, m *mapping) ([]Case, error) {
	t.Helper()
	fx, err := parseFixture(src)
	if err != nil {
		t.Fatal(err)
	}
	return extract(fx, fx.methods[0], m, nil)
}

func TestExtractReadsAssertions(t *testing.T) {
	got, err := extractSample(t, sample, &mapping{op: "series"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Case{{Input: "Show.S01E02", Expect: map[string]any{"title": "Show", "firstEpisode": number("2")}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}

// A case must never be emitted with part of its expectation missing.
func TestExtractFailsInsteadOfDroppingExpectations(t *testing.T) {
	for name, change := range map[string][2]string{
		"unused argument":   {"result.EpisodeNumbers.First().Should().Be(episode);", ""},
		"unknown subject":   {"result.SeriesTitle", "result.Nonsense"},
		"unknown assertion": {"Should().Be(title)", "Should().StartWith(title)"},
		"no expectation":    {"(string postTitle, string title, int episode)", "(string postTitle)"},
	} {
		src := strings.Replace(sample, change[0], change[1], 1)
		if name == "no expectation" {
			src = strings.NewReplacer(change[0], change[1], `, "Show", 2)`, ")",
				"result.SeriesTitle.Should().Be(title);", "", "result.EpisodeNumbers.First().Should().Be(episode);", "").Replace(sample)
		}
		if _, err := extractSample(t, src, &mapping{op: "series"}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestMappingFile(t *testing.T) {
	m, err := loadMapping(mappingText)
	if err != nil {
		t.Fatal(err)
	}
	for key, v := range m {
		if _, ok := calls[strings.TrimSuffix(v.op, ":titleEqualsTitleWithoutYear")]; ok {
			continue
		}
		switch v.op {
		case "exclude", "verifyQuality", "verifyQualityFormats", "ownQualityName", "wordFormats", "relativeDate", "movieTitles":
		default:
			t.Errorf("%s: unknown operation %q", key, v.op)
		}
	}
}

// Ways a later upstream commit could assert something the extractor does not read.
func TestExtractFailsOnAssertionsItWouldDrop(t *testing.T) {
	const last = "result.EpisodeNumbers.First().Should().Be(episode);"
	for _, extra := range []string{
		"Assert.That(result.Special, Is.True);",
		"result.SeriesTitle.ShouldBe(title);",
		"CollectionAssert.IsEmpty(result.AbsoluteEpisodeNumbers);",
	} {
		src := strings.Replace(sample, last, last+"\n"+extra, 1)
		if _, err := extractSample(t, src, &mapping{op: "series"}); err == nil {
			t.Errorf("%s: want an error", extra)
		}
	}
	if _, err := parseFixture(strings.Replace(sample, "public void", "[Ignore(\"broken\")]\npublic void", 1)); err == nil {
		t.Error("[Ignore]: want an error")
	}
}

// A [Test] method is a test whatever it is called and however it asserts.
func TestParseFixtureMarksTests(t *testing.T) {
	fx, err := parseFixture(`public class F { [Test] public void odd_name() { } private void Helper() { } }`)
	if err != nil {
		t.Fatal(err)
	}
	if !fx.methods[0].test || fx.methods[1].test {
		t.Errorf("got %v and %v", fx.methods[0].test, fx.methods[1].test)
	}
}
