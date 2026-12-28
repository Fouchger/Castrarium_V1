// Package media names what a release can be for: a movie, or one or more episodes.
//
// These types pass between parsing, decision and grab, so Developer 1 and Developer 2 both approve changes to them
// (docs/team/README.md).
package media

// Kind is the value stored in download.media_type (docs/design/download-pipeline.md, section 4).
type Kind string

const (
	Movie  Kind = "movie"
	Series Kind = "series"
)

// Target is the library item or items a release delivers.
type Target struct {
	Kind     Kind
	MovieID  int // set when Kind is Movie
	SeriesID int // set when Kind is Series
	// EpisodeIDs holds every episode the release covers, so a season pack lists the whole season it delivers.
	// Empty for a movie.
	EpisodeIDs []int
}

// Matched reports whether the target names something to deliver.
func (t Target) Matched() bool {
	switch t.Kind {
	case Movie:
		return t.MovieID > 0
	case Series:
		return t.SeriesID > 0 && len(t.EpisodeIDs) > 0
	}
	return false
}
