package tvdb

import (
	"reflect"
	"slices"
	"testing"
)

func TestMatch(t *testing.T) {
	local := func(id, season, number int, title, date string) LibraryEpisode {
		return LibraryEpisode{ID: id, Season: season, Number: number, Title: title, AirDate: date}
	}
	remote := func(id, season, number int, name, date string) Episode {
		return Episode{ID: id, SeasonNumber: season, EpisodeNumber: number, Name: name, AirDate: date}
	}
	for _, test := range []struct {
		name     string
		library  []LibraryEpisode
		remote   []Episode
		want     map[int]int // library ID to TVDB ID
		unmapped []int
	}{
		{
			name:    "one long season which TVDB splits in two",
			library: []LibraryEpisode{local(1, 1, 1, "Start", "2020-01-01"), local(2, 1, 13, "Return", "2020-07-01")},
			remote:  []Episode{remote(10, 1, 1, "Start", "2020-01-01"), remote(20, 2, 1, "Return!", "2020-07-02")},
			want:    map[int]int{1: 10, 2: 20},
		},
		{
			name:    "a season released in one day, in order",
			library: []LibraryEpisode{local(2, 1, 2, "Episode 2", "2021-05-05"), local(1, 1, 1, "Episode 1", "2021-05-05")},
			remote:  []Episode{remote(20, 1, 2, "B", "2021-05-05"), remote(10, 1, 1, "A", "2021-05-05")},
			want:    map[int]int{1: 10, 2: 20},
		},
		{
			name:     "a day with more episodes on one side is not guessed",
			library:  []LibraryEpisode{local(1, 1, 1, "Uno", "2021-05-05")},
			remote:   []Episode{remote(10, 1, 1, "One", "2021-05-05"), remote(20, 1, 2, "Two", "2021-05-05")},
			unmapped: []int{1},
		},
		{
			name:    "titles differ but the day has one",
			library: []LibraryEpisode{local(1, 1, 1, "The Beginning", "2019-03-03")},
			remote:  []Episode{remote(10, 3, 4, "Beginnings", "2019-03-03")},
			want:    map[int]int{1: 10},
		},
		{
			name: "sources a day apart on a daily show",
			library: []LibraryEpisode{local(1, 1, 1, "Episode 1", "2021-01-02"), local(2, 1, 2, "Episode 2", "2021-01-03"),
				local(3, 1, 3, "Episode 3", "2021-01-04")},
			remote:   []Episode{remote(10, 1, 1, "", "2021-01-01"), remote(20, 1, 2, "", "2021-01-02"), remote(30, 1, 3, "", "2021-01-03")},
			unmapped: []int{1, 2, 3},
		},
		{
			name:    "a daily show the sources agree on",
			library: []LibraryEpisode{local(1, 1, 1, "", "2021-01-01"), local(2, 1, 2, "", "2021-01-02")},
			remote:  []Episode{remote(10, 2, 1, "", "2021-01-01"), remote(20, 2, 2, "", "2021-01-02")},
			want:    map[int]int{1: 10, 2: 20},
		},
		{
			name:    "a day one side lacks does not reach a week away",
			library: []LibraryEpisode{local(1, 1, 1, "", "2021-01-01"), local(2, 1, 2, "", "2021-01-08")},
			remote:  []Episode{remote(10, 1, 1, "", "2021-01-01")},
			want:    map[int]int{1: 10}, unmapped: []int{2},
		},
		{
			name:     "a repeated title far from its date",
			library:  []LibraryEpisode{local(1, 1, 1, "Pilot", "2019-03-03")},
			remote:   []Episode{remote(10, 1, 1, "Pilot", "2005-01-01")},
			unmapped: []int{1},
		},
		{
			name:     "two of a title and no dates",
			library:  []LibraryEpisode{local(1, 1, 1, "Home", "")},
			remote:   []Episode{remote(10, 1, 1, "Home", ""), remote(20, 2, 1, "Home", "")},
			unmapped: []int{1},
		},
		{
			name:    "a special does not take an ordinary episode's day",
			library: []LibraryEpisode{local(1, 0, 1, "Making of", "2020-01-01"), local(2, 1, 1, "Uno", "2020-01-01")},
			remote:  []Episode{remote(10, 1, 1, "One", "2020-01-01")},
			want:    map[int]int{2: 10}, unmapped: []int{1},
		},
		{
			name:     "no two share an episode",
			library:  []LibraryEpisode{local(1, 1, 1, "Same", "2020-01-01"), local(2, 1, 2, "Same", "2020-01-01")},
			remote:   []Episode{remote(10, 1, 1, "Same", "2020-01-01")},
			unmapped: []int{1, 2},
		},
	} {
		got := Match(test.library, test.remote)
		mapped := map[int]int{}
		for id, e := range got.Episodes {
			mapped[id] = e.ID
		}
		if test.want == nil {
			test.want = map[int]int{}
		}
		var unmapped []int
		for _, e := range got.Unmapped {
			unmapped = append(unmapped, e.ID)
		}
		slices.Sort(unmapped)
		if !reflect.DeepEqual(mapped, test.want) || !slices.Equal(unmapped, test.unmapped) {
			t.Errorf("%s: mapped %v unmapped %v, want %v and %v", test.name, mapped, unmapped, test.want, test.unmapped)
		}
	}
}
