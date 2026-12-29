// Matching (docs/design/decision-engine.md, section 5): which library title a parsed release is for, and which of its
// episodes. The order of the steps and the title cleaning follow Sonarr's ParsingService (f8e9c8e) and Radarr's
// (1652275).

package decision

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/core/media"
	"github.com/Fouchger/Castrarium/internal/core/release"
)

// Alias is another name of a title. A scene name may number its seasons apart from the library.
type Alias struct {
	Title        string
	SeasonOffset int // added to the season of a release which uses this name
}

// Title is a library movie or series as matching sees it.
type Title struct {
	Kind           media.Kind
	ID             int
	Name           string
	OriginalName   string
	Year           int
	Aliases        []Alias
	TmdbID, TvdbID int
	ImdbID         string
}

// Episode is one episode of a series.
type Episode struct {
	ID, Season, Number, Absolute int
	AirDate                      string // 2006-01-02
}

// Match is the title a release is for.
type Match struct {
	Title        Title
	SeasonOffset int
}

func reject(reason string) *Rejection { return &Rejection{Reason: reason} }

// MatchTitle finds the one title of a kind a release is for. It never picks between two.
func MatchTitle(parsed release.Parsed, indexer Indexer, kind media.Kind, library []Title) (Match, *Rejection) {
	if kind == media.Movie && episodeMarker.MatchString(parsed.ReleaseTitle) {
		return Match{}, reject("the release holds episodes, not a movie")
	}

	// 1. The indexer's ids. A title whose id differs from the release's is another one, whatever its name.
	var byID []Match
	var others []Title
	for _, t := range library {
		if t.Kind != kind {
			continue
		}
		same, differs := compareIDs(parsed, indexer, t)
		switch {
		case same:
			byID = append(byID, Match{Title: t})
		case !differs:
			others = append(others, t)
		}
	}
	if len(byID) > 0 {
		return only(byID)
	}

	clean := release.CleanSeriesTitle
	if kind == media.Movie {
		clean = release.CleanMovieTitle
	}
	// A name with its year in it, such as "1923" or "Doctor Who (2005)", is tried as written first.
	names := append([]string{parsed.Title}, parsed.Titles...)
	without := parsed.TitleWithoutYear

	// 2. Scene mapping.
	if found := named(others, clean, parsed.Year, names, without, func(t Title) []Alias { return t.Aliases }); len(found) > 0 {
		return only(found)
	}
	// 3 and 4. The title and original title, with the year.
	if found := named(others, clean, parsed.Year, names, without, func(t Title) []Alias {
		return []Alias{{Title: t.Name}, {Title: t.OriginalName}}
	}); len(found) > 0 {
		return only(found)
	}
	return Match{}, reject("no library title has this name")
}

// only is step 5: more than one title is refused.
func only(found []Match) (Match, *Rejection) {
	if len(found) > 1 {
		return Match{}, reject("more than one library title has this name")
	}
	return found[0], nil
}

// named lists the titles one of whose names is the release's. When the release states a year, a title of another year
// does not match.
func named(library []Title, clean func(string) string, year int, names []string, without string, of func(Title) []Alias) []Match {
	var out []Match
	for _, t := range library {
		for _, alias := range of(t) {
			key := clean(alias.Title)
			if key == "" {
				continue
			}
			// A year read out of the name has to be the title's. A name which still holds that year is the title's whole
			// name, such as "Blade Runner 2049", whatever year the title is from.
			matches := func(name string) bool {
				if name == "" || clean(name) != key {
					return false
				}
				return year == 0 || t.Year == 0 || year == t.Year || strings.Contains(name, strconv.Itoa(year))
			}
			if slices.ContainsFunc(names, matches) || matches(without) {
				out = append(out, Match{Title: t, SeasonOffset: alias.SeasonOffset})
				break
			}
		}
	}
	return out
}

// compareIDs reports whether the release carries an id of the title, or one which says it is another title.
func compareIDs(parsed release.Parsed, indexer Indexer, t Title) (same, differs bool) {
	check := func(theirs, ours int) {
		if theirs > 0 && ours > 0 {
			same, differs = same || theirs == ours, differs || theirs != ours
		}
	}
	check(indexer.TmdbID, t.TmdbID)
	check(parsed.TmdbID, t.TmdbID)
	check(indexer.TvdbID, t.TvdbID)
	for _, id := range []string{indexer.ImdbID, parsed.ImdbID} {
		theirs, ours := release.NormalizeImdbID(id), release.NormalizeImdbID(t.ImdbID)
		if theirs != "" && ours != "" {
			same, differs = same || theirs == ours, differs || theirs != ours
		}
	}
	return same, differs && !same
}

// episodeMarker is how a name states a season or episode. The series parser is no test of this: it reads numbers out of
// movie names too, such as the year of "Alien.1979".
var episodeMarker = regexp.MustCompile(`(?i)(^|[ ._\-\[(])(s\d{1,2}([ ._-]?e\d{1,3})*|\d{1,2}x\d{2,3}|season[ ._-]?\d{1,2})($|[ ._\-\])])`)

// MatchEpisodes lists the episodes a release holds, all of which the library has to know.
func MatchEpisodes(parsed release.Parsed, seasonOffset int, episodes []Episode) ([]int, *Rejection) {
	switch {
	case parsed.MultiSeason:
		return nil, reject("multi-season releases are not supported")
	case parsed.PartialSeason:
		return nil, reject("partial season packs are not supported")
	case parsed.SeasonExtra:
		return nil, reject("the release holds season extras")
	case parsed.SplitEpisode:
		return nil, reject("split episode releases are not supported")
	}
	season := -1
	if len(parsed.Seasons) > 0 {
		season = parsed.Seasons[0] + seasonOffset
	}
	var ids []int
	pick := func(match func(Episode) bool) int {
		n := 0
		for _, e := range episodes {
			if match(e) {
				ids, n = append(ids, e.ID), n+1
			}
		}
		return n
	}
	wanted := 0
	switch {
	case parsed.FullSeason:
		wanted = 1
		pick(func(e Episode) bool { return e.Season == season })
	case parsed.AirDate != "":
		// Two episodes of one day cannot be told apart by the date alone.
		if pick(func(e Episode) bool { return e.Season > 0 && e.AirDate == parsed.AirDate }) != 1 {
			return nil, reject("no single episode aired on that date")
		}
		return ids, nil
	case len(parsed.Episodes) > 0 && season >= 0:
		wanted = len(parsed.Episodes)
		for _, n := range parsed.Episodes {
			pick(func(e Episode) bool { return e.Season == season && e.Number == n })
		}
	case len(parsed.AbsoluteEpisodes) > 0:
		wanted = len(parsed.AbsoluteEpisodes)
		for _, n := range parsed.AbsoluteEpisodes {
			pick(func(e Episode) bool { return e.Season > 0 && e.Absolute == n })
		}
	default:
		return nil, reject("the release names no episode")
	}
	if len(ids) < wanted {
		return nil, reject("the library does not have every episode of the release")
	}
	return ids, nil
}
