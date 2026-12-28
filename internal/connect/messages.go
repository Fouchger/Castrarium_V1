package connect

import (
	"fmt"
	"strings"
)

// The metadata sites a title can be linked to.
var linkOptions = []Option{{"imdb", "IMDb"}, {"tmdb", "TMDb"}, {"trakt", "Trakt"}}

type link struct{ Label, URL string }

// links are the pages of the event's title at the chosen sites.
func links(e Event, chosen []string) []link {
	var out []link
	m := e.Media
	if m == nil {
		return nil
	}
	kind, trakt := "movie", "movie"
	if e.Kind == Series {
		kind, trakt = "tv", "show"
	}
	for _, name := range chosen {
		switch {
		case name == "imdb" && m.ImdbID != "":
			out = append(out, link{"IMDb", "https://www.imdb.com/title/" + m.ImdbID})
		case name == "tmdb" && m.TmdbID > 0:
			out = append(out, link{"TMDb", fmt.Sprintf("https://www.themoviedb.org/%s/%d", kind, m.TmdbID)})
		case name == "trakt" && m.TmdbID > 0:
			out = append(out, link{"Trakt", fmt.Sprintf("https://trakt.tv/search/tmdb/%d?id_type=%s", m.TmdbID, trakt)})
		}
	}
	return out
}

// quality names a quality as messages show it.
func quality(q string, proper bool) string {
	if proper {
		q += " Proper"
	}
	return q
}

// GrabMessage, and its like below, say what an event is about as Sonarr and
// Radarr say it.
func GrabMessage(m Media, kind string, episodes []Episode, q string) string {
	if kind == Movie {
		return fmt.Sprintf("%s (%d) [%s]", m.Title, m.Year, q)
	}
	return EpisodeMessage(m, episodes, q)
}

func EpisodeMessage(m Media, episodes []Episode, q string) string {
	if len(episodes) == 0 {
		return fmt.Sprintf("%s - [%s]", m.Title, q)
	}
	first := episodes[0]
	if m.Type == "daily" {
		return fmt.Sprintf("%s - %s - %s [%s]", m.Title, first.AirDate, first.Title, q)
	}
	var numbers strings.Builder
	var titles []string
	for _, e := range episodes {
		if e.Season != first.Season {
			return fmt.Sprintf("%s - Seasons %d-%d [%s]", m.Title, first.Season, episodes[len(episodes)-1].Season, q)
		}
		fmt.Fprintf(&numbers, "x%02d", e.Number)
		titles = append(titles, e.Title)
	}
	return fmt.Sprintf("%s - %d%s - %s [%s]", m.Title, first.Season, numbers.String(), strings.Join(titles, " + "), q)
}
