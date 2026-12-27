package autosearch

import "testing"

func TestTitleMatches(t *testing.T) {
	cases := []struct {
		movieTitle, releaseTitle string
		want                     bool
	}{
		{"The Matrix", "The.Matrix.1999.1080p.WEBDL.x264-GROUP", true},
		{"The Matrix", "The.Matrix.Reloaded.1999.1080p.WEBDL.x264-GROUP", false},
		{"Arrival", "Some.Other.Movie.2016.2160p.Remux-GROUP", false},
		{"12 Angry Men", "12.Angry.Men.1957.Bluray.1080p", true},
		{"1917", "1917.2019.1080p.BluRay.x264-GROUP", true},
		{"1917", "1917.1080p.BluRay.x264-GROUP", true},
		{"Rocky II", "Rocky.II.1979.1080p.BluRay.x264-GROUP", true},
		{"Rocky II", "Rocky.1976.1080p.BluRay.x264-GROUP", false},
		{"Severance", "Severance.S01E02.1080p.WEB-DL.x264-GROUP", true},
		{"Severance", "Severance.Reunion.S01E02.1080p.WEB-DL.x264-GROUP", false},
	}
	for _, c := range cases {
		got := titleMatches(c.movieTitle, c.releaseTitle)
		if got != c.want {
			t.Errorf("titleMatches(%q, %q) = %v, want %v", c.movieTitle, c.releaseTitle, got, c.want)
		}
	}
}

func TestYearMatches(t *testing.T) {
	if !yearMatches(1999, "The.Matrix.1999.1080p.WEBDL") {
		t.Error("expected matching year to pass")
	}
	if yearMatches(1999, "The.Matrix.2003.1080p.WEBDL") {
		t.Error("expected a clearly different year to fail")
	}
	if !yearMatches(1999, "The.Matrix.1080p.WEBDL") {
		t.Error("expected no year token at all to pass (not a clear mismatch)")
	}
	if !yearMatches(0, "Anything.Title.Here") {
		t.Error("expected movieYear 0 to always pass")
	}
}
