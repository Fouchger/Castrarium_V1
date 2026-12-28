package naming

import "testing"

func upstream() Config {
	c := Default()
	c.ReplaceIllegalCharacters = true
	c.StandardEpisodeFormat = "{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}"
	c.StandardMovieFormat = "{Movie Title} ({Release Year}) {edition-{Edition Tags}} {Quality Full}{-Release Group}"
	return c
}

func TestDefaultsKeepExistingNames(t *testing.T) {
	c := Default()
	s := Series{Title: `Marvel: What If?`, Year: 2021}
	for got, want := range map[string]string{
		c.SeriesFolder(s):    "Marvel What If (2021)",
		c.SeasonFolder(s, 1): "Season 01",
		c.SeasonFolder(s, 0): "Season 00",
		c.EpisodeFileName(s, []Episode{{Season: 1, Number: 2, Title: "x"}}, File{Quality: "SDTV"}): "Marvel What If (2021) - S01E02",
		c.MovieFolder(Movie{Title: "Heat", Year: 1995}):                                            "Heat (1995)",
		c.MovieFileName(Movie{Title: "Heat", Year: 1995, Version: 2}, File{}):                      "Heat (1995) (Version 2)",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestSamples(t *testing.T) {
	c := upstream()
	got := c.Sample()
	for got, want := range map[string]string{
		got.SingleEpisodeExample: "The Series Title's! - S01E01 - Episode Title (1) WEBDL-1080p Proper",
		got.MultiEpisodeExample:  "The Series Title's! - S01E01-E03 - Episode Title WEBDL-1080p Proper",
		got.MovieExample:         "The Movie - Title (2010) {edition-Ultimate Extended Edition} Bluray-1080p Proper-EVOLVE",
		got.SeriesFolderExample:  "The Series Title's! (2010)",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestTokens(t *testing.T) {
	s := Series{Title: "The Office", Year: 2005}
	e := []Episode{{Season: 2, Number: 3, Title: "Dundies", AirDate: "2005-09-20"}, {Season: 2, Number: 4, Title: "Dundies"}}
	for style, want := range map[int]string{
		Extend: "S02E03-04", Duplicate: "S02E03.S02E04", Repeat: "S02E03E04", Scene: "S02E03-E04", Range: "S02E03-04", PrefixedRange: "S02E03-E04",
	} {
		c := Default()
		c.MultiEpisodeStyle = style
		c.StandardEpisodeFormat = "{Series.TitleThe}.S{season:00}E{episode:00}"
		if style == Duplicate {
			c.StandardEpisodeFormat = "{Series.TitleThe}.S{season:00}E{episode:00}"
		}
		if got := c.EpisodeFileName(s, e, File{}); got != "Office,.The."+want {
			t.Errorf("style %d: %q", style, got)
		}
	}
	c := Default()
	c.DailyEpisodeFormat = "{series title} {Air-Date}{ - Release Group}{[Custom Formats]}"
	s.Type = "daily"
	if got := c.EpisodeFileName(s, e[:1], File{}); got != "the office 2005-09-20" {
		t.Errorf("daily: %q", got)
	}
}

func TestValidate(t *testing.T) {
	if errs := Default().Validate(); len(errs) != 0 {
		t.Fatal(errs)
	}
	c := Default()
	c.StandardEpisodeFormat, c.SeriesFolderFormat, c.MovieFolderFormat = "{Series Title}", "../x", ""
	if errs := c.Validate(); len(errs) != 3 {
		t.Fatal(errs)
	}
}
