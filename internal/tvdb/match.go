package tvdb

import (
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
)

// LibraryEpisode is an episode the library already has, numbered by its current metadata source. ID is the library's.
type LibraryEpisode struct {
	ID, Season, Number int
	Title, AirDate     string
}

// Mapping says which TVDB episode each library episode is.
type Mapping struct {
	Episodes map[int]Episode // by library episode ID
	Unmapped []LibraryEpisode
}

// dateSlack is how far apart two sources may date one episode: they record it in different time zones.
const dateSlack = 48 * time.Hour

// Match maps library episodes onto TVDB's (#629). An episode is only mapped when one TVDB episode can be it, and no
// two share one; the rest are reported, never guessed.
//
// The passes run from the strongest evidence to the weakest, each on what the ones before left:
//  1. the same title and air date;
//  2. the same title, air dates close or unknown;
//  3. the same air date, taken in order, where the sources agree on the days around it (see agreedDays).
//
// Specials share a day with ordinary episodes, so the last pass keeps them apart.
func Match(library []LibraryEpisode, remote []Episode) Mapping {
	m := Mapping{Episodes: map[int]Episode{}}
	taken := map[int]bool{} // TVDB ids

	left := slices.Clone(library)
	slices.SortFunc(left, func(a, b LibraryEpisode) int {
		return compareNumber(a.Season, a.Number, b.Season, b.Number)
	})
	theirs := slices.Clone(remote)
	slices.SortFunc(theirs, func(a, b Episode) int {
		return compareNumber(a.SeasonNumber, a.EpisodeNumber, b.SeasonNumber, b.EpisodeNumber)
	})

	// pass pairs the episodes of each key which has as many on both sides; one is true when it may only have one.
	pass := func(ours func(LibraryEpisode) string, other func(Episode) string, one bool, agree func(string, string) bool) {
		mine, yours := map[string][]LibraryEpisode{}, map[string][]Episode{}
		for _, e := range left {
			if k := ours(e); k != "" {
				mine[k] = append(mine[k], e)
			}
		}
		for _, e := range theirs {
			if k := other(e); k != "" && !taken[e.ID] {
				yours[k] = append(yours[k], e)
			}
		}
		for k, episodes := range mine {
			found := yours[k]
			if len(found) != len(episodes) || one && len(found) != 1 {
				continue
			}
			for i, e := range episodes {
				if agree(e.AirDate, found[i].AirDate) {
					m.Episodes[e.ID], taken[found[i].ID] = found[i], true
				}
			}
		}
		left = slices.DeleteFunc(left, func(e LibraryEpisode) bool { _, ok := m.Episodes[e.ID]; return ok })
	}
	always := func(string, string) bool { return true }

	dated := func(title, date string) string {
		if t := titleKey(title); t != "" && date != "" {
			return date + "|" + t
		}
		return ""
	}
	pass(func(e LibraryEpisode) string { return dated(e.Title, e.AirDate) },
		func(e Episode) string { return dated(e.Name, e.AirDate) }, true, always)
	pass(func(e LibraryEpisode) string { return titleKey(e.Title) },
		func(e Episode) string { return titleKey(e.Name) }, true, datesClose)
	var ours, other []string
	for _, e := range left {
		if k := day(e.Season, e.AirDate); k != "" {
			ours = append(ours, k)
		}
	}
	for _, e := range theirs {
		if k := day(e.SeasonNumber, e.AirDate); k != "" && !taken[e.ID] {
			other = append(other, k)
		}
	}
	agreed := agreedDays(ours, other)
	onAgreedDay := func(season int, date string) string {
		if k := day(season, date); agreed[k] {
			return k
		}
		return ""
	}
	pass(func(e LibraryEpisode) string { return onAgreedDay(e.Season, e.AirDate) },
		func(e Episode) string { return onAgreedDay(e.SeasonNumber, e.AirDate) }, false, always)

	m.Unmapped = left
	return m
}

// day is the key of an air date, keeping specials apart, or "" without a date.
func day(season int, date string) string {
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return ""
	}
	if season == 0 {
		return "0|" + date
	}
	return "1|" + date
}

// agreedDays are the days which can be matched by date alone. The sources may date a show a day apart, and then
// each day holds another episode's counterpart. So days within dateSlack of each other stand or fall together: every
// one of them must have as many episodes on both sides.
func agreedDays(ours, theirs []string) map[string]bool {
	count := map[string]int{}
	for _, k := range ours {
		count[k]++
	}
	for _, k := range theirs {
		count[k]--
	}
	days := slices.Sorted(maps.Keys(count))
	agreed := map[string]bool{}
	for start := 0; start < len(days); {
		end, same := start+1, count[days[start]] == 0
		for ; end < len(days) && near(days[end-1], days[end]); end++ {
			same = same && count[days[end]] == 0
		}
		for _, k := range days[start:end] {
			agreed[k] = same
		}
		start = end
	}
	return agreed
}

// near reports whether two day keys are of one kind and within dateSlack.
func near(a, b string) bool {
	return a[:2] == b[:2] && datesClose(a[2:], b[2:])
}

func compareNumber(season, number, otherSeason, otherNumber int) int {
	if season != otherSeason {
		return season - otherSeason
	}
	return number - otherNumber
}

// titleKey is a title as compared, or "" for one which only numbers the episode, such as "Episode 3" or "TBA".
func titleKey(title string) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, title)
	switch strings.TrimRightFunc(key, unicode.IsDigit) {
	case "", "episode", "tba", "tbd", "chapter", "part":
		return ""
	}
	return key
}

// datesClose also holds when either date is unknown.
func datesClose(a, b string) bool {
	first, err1 := time.Parse(time.DateOnly, a)
	second, err2 := time.Parse(time.DateOnly, b)
	if err1 != nil || err2 != nil {
		return true
	}
	return first.Sub(second).Abs() <= dateSlack
}
