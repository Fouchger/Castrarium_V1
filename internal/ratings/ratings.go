// Package ratings fetches external critic/audience scores (Rotten Tomatoes, IMDb) for #124's
// rating badges. Two implementations exist: OMDBClient (an official, documented API -- the
// default and recommended path) and a Go port of real Seerr's own best-effort scrapers
// (rottentomatoes.go, imdb.go) for when no OMDB key is configured. See Service's own doc comment
// for how the choice is made.
package ratings

// RTRating is one title's Rotten Tomatoes score.
type RTRating struct {
	Title          string `json:"title,omitempty"`
	URL            string `json:"url,omitempty"`
	CriticsRating  string `json:"criticsRating,omitempty"` // "Certified Fresh"/"Fresh"/"Rotten"
	CriticsScore   int    `json:"criticsScore"`
	AudienceRating string `json:"audienceRating,omitempty"` // "Upright"/"Spilled"
	AudienceScore  int    `json:"audienceScore,omitempty"`
}

// IMDBRating is one title's IMDb score.
type IMDBRating struct {
	URL       string  `json:"url,omitempty"`
	Score     float64 `json:"score"`
	VoteCount int     `json:"voteCount,omitempty"`
}

// Result is what GetMovieRatings/GetTVRatings return -- either field may be nil if that source
// has no data for the title (not an error: both sources are explicitly best-effort).
type Result struct {
	RT   *RTRating   `json:"rt,omitempty"`
	IMDB *IMDBRating `json:"imdb,omitempty"`
}
