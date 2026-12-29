package decision

import (
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/core/media"
	"github.com/Fouchger/Castrarium/internal/core/release"
)

func series(id int, name string, year int) Title {
	return Title{Kind: media.Series, ID: id, Name: name, Year: year}
}

func TestMatchSeries(t *testing.T) {
	office := series(1, "The Office", 2005)
	who := series(2, "Doctor Who", 2005)
	us := series(3, "This Is Us", 2016)
	year := series(4, "1923", 2022)
	oldWho := series(5, "Doctor Who", 1963)
	aliased := series(6, "Money Heist", 2017)
	aliased.Aliases = []Alias{{Title: "La Casa de Papel"}, {Title: "Heist Part Two", SeasonOffset: 1}}
	withID := series(7, "Shameless", 2011)
	withID.TvdbID = 100

	for _, test := range []struct {
		release string
		indexer Indexer
		library []Title
		want    int // 0: rejected
	}{
		{release: "The.Office.S01E01.720p.HDTV", library: []Title{office}, want: 1},
		// The three examples of #624.
		{release: "The.Office.UK.S01E01.720p.HDTV", library: []Title{office}},
		{release: "Doctor.Who.1963.S01E01.720p.HDTV", library: []Title{who}},
		{release: "This.S01E01.720p.HDTV", library: []Title{us}},

		{release: "Doctor.Who.1963.S01E01.720p.HDTV", library: []Title{who, oldWho}, want: 5},
		{release: "Doctor.Who.2005.S01E01.720p.HDTV", library: []Title{who, oldWho}, want: 2},
		{release: "Doctor.Who.S01E01.720p.HDTV", library: []Title{who, oldWho}},
		{release: "1923.S01E01.720p.WEB", library: []Title{year}, want: 4},
		{release: "La.Casa.de.Papel.S01E01.720p.WEB", library: []Title{aliased}, want: 6},
		// The indexer's id settles it, either way.
		{release: "Some.Other.Name.S01E01.720p.WEB", indexer: Indexer{TvdbID: 100}, library: []Title{withID}, want: 7},
		{release: "Shameless.S01E01.720p.WEB", indexer: Indexer{TvdbID: 200}, library: []Title{withID}},
	} {
		parsed, ok := release.ParseSeries(test.release)
		if !ok {
			t.Errorf("%s: not parsed", test.release)
			continue
		}
		got, rejection := MatchTitle(parsed, test.indexer, media.Series, test.library)
		if got.Title.ID != test.want || (rejection == nil) != (test.want != 0) {
			t.Errorf("%s: matched %d (%v), want %d", test.release, got.Title.ID, rejection, test.want)
		}
	}
}

func TestMatchMovie(t *testing.T) {
	movie := Title{Kind: media.Movie, ID: 1, Name: "Alien", Year: 1979}
	for name, want := range map[string]bool{
		"Alien.1979.1080p.BluRay.x264-GRP": true,
		"Alien.1986.1080p.BluRay.x264-GRP": false,
		"Aliens.1979.1080p.BluRay":         false,
		"Alien.S01E01.1080p.WEB.x264-GRP":  false,
		"Alien.Season.1.1080p.WEB-GRP":     false,
	} {
		parsed, _ := release.ParseMovie(name)
		_, rejection := MatchTitle(parsed, Indexer{}, media.Movie, []Title{movie})
		if (rejection == nil) != want {
			t.Errorf("%s: %v", name, rejection)
		}
	}
}

func TestMatchEpisodes(t *testing.T) {
	episodes := []Episode{
		{ID: 1, Season: 1, Number: 1, Absolute: 1, AirDate: "2024-01-01"},
		{ID: 2, Season: 1, Number: 2, Absolute: 2, AirDate: "2024-01-02"},
		{ID: 3, Season: 2, Number: 1, Absolute: 3, AirDate: "2025-01-01"},
	}
	for _, test := range []struct {
		release string
		offset  int
		want    []int // nil: rejected
	}{
		{release: "Show.S01E02.720p.HDTV", want: []int{2}},
		{release: "Show.S01E01E02.720p.HDTV", want: []int{1, 2}},
		{release: "Show.1x02.720p.HDTV", want: []int{2}},
		{release: "Show.S01.720p.BluRay", want: []int{1, 2}},
		{release: "Show.S01E01.720p.HDTV", offset: 1, want: []int{3}},
		{release: "Show.2024.01.02.720p.HDTV", want: []int{2}},
		// The forms of #625.
		{release: "Show.S01.E05.720p.HDTV"},
		{release: "Show.S01-S05.COMPLETE.720p.BluRay"},
		{release: "Show.S01E09.720p.HDTV"},
		{release: "Show.S01E02E03.720p.HDTV"},
	} {
		parsed, ok := release.ParseSeries(test.release)
		var got []int
		if ok {
			got, _ = MatchEpisodes(parsed, test.offset, episodes)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v (parsed %+v)", test.release, got, test.want, parsed)
		}
	}
}
