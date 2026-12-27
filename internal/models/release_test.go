package models

import (
	"slices"
	"testing"
)

// Cases from Radarr's ReleaseGroupParser, Edition and Language parser tests.
func TestParseReleaseGroup(t *testing.T) {
	for name, want := range map[string]string{
		"Movie.2009.720p.BluRay.x264-SiNNERS.mkv":        "SiNNERS",
		"Movie (2009) 1080p WEB-DL DD5.1 H.264-NTb":      "NTb",
		"[FFF] Movie - 2012 [720p]":                      "FFF",
		"Movie.2019.1080p.BluRay.x265.10bit.Tigole)":     "Tigole",
		"Movie.2019.2160p.UHD.BluRay [QxR]":              "QxR",
		"Movie.2019.1080p.BluRay-GRP [rarbg]":            "GRP",
		"Movie.2019.1080p.BluRay.x264-GRP-Obfuscated":    "GRP",
		"Movie.2019.1080p.WEB-DL":                        "",
		"Movie.2019.BluRay.1080p.DTS-HD":                 "",
		"Movie (2019).mkv":                               "",
		"Movie.2019.1080p.BluRay.DTS-ES":                 "",
		"Movie.2019.720p.BluRay.x264-CtrlHD-RP":          "CtrlHD",
		"www.Torrenting.org - Movie.2008.720p.X264-DIMENSION": "DIMENSION",
	} {
		if got := ParseReleaseGroup(name); got != want {
			t.Errorf("ParseReleaseGroup(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParseEdition(t *testing.T) {
	for name, want := range map[string]string{
		".2012.Directors.Cut.1080p":            "Directors Cut",
		".2012.Extended.1080p":                 "Extended",
		".2012.Special.Edition.Remastered.mkv": "Special Edition Remastered",
		".2012.IMAX.2160p":                     "IMAX",
		".2012.25th.Anniversary.Edition":       "25th Anniversary Edition",
		".2012.Final.1080p":                    "",
		".2012.1080p.BluRay":                   "",
	} {
		if got := ParseEdition(name); got != want {
			t.Errorf("ParseEdition(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParseLanguages(t *testing.T) {
	for name, want := range map[string][]int{
		".2012.FRENCH.1080p":       {2},
		".2012.German.DL.1080p":    {4, LanguageOriginal},
		".2012.German.WEB-DL":      {4},
		".2012.ITA.ENG.1080p":      {1, 5},
		".2012.1080p.BluRay":       {0},
		".2012.1080p.DTS-ES.x264":  {0},
		".2012.SUB.FR.1080p":       {2},
		".2012.PL.1080p":           {12},
		".2012.Hindi.Tamil.1080p":  {26, 43},
	} {
		got := ParseLanguages(name)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("ParseLanguages(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestReleaseTagsAndFileLanguages(t *testing.T) {
	// The title's own words are not tags.
	tags := ReleaseTags("The.English.Patient.1996.1080p.mkv", "The English Patient")
	if got := FileLanguages(tags, "fr"); !slices.Equal(got, []int{2}) {
		t.Errorf("languages = %v, want French, the original", got)
	}
	if got := ParseReleaseGroup(ReleaseTags("Spider-Man (2002).mkv", "Spider-Man")); got != "" {
		t.Errorf("release group = %q, want none", got)
	}
	if got := FileLanguages(".German.DL", "ja"); !slices.Equal(got, []int{4, 8}) {
		t.Errorf("German DL = %v", got)
	}
}

func TestParseRevision(t *testing.T) {
	if proper, real := ParseRevision("Movie.2012.REAL.PROPER.1080p"); !proper || !real {
		t.Error("want proper and real")
	}
	if proper, real := ParseRevision("Real.Steel.1080p"); proper || real {
		t.Error("want neither")
	}
}
