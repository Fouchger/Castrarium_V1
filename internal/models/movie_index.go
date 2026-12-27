package models

// MovieIndexCollection names the TMDB collection a movie belongs to.
type MovieIndexCollection struct {
	TmdbID int    `json:"tmdbId"`
	Title  string `json:"title"`
}

// MovieMetadata is what a refresh reads from TMDB. Release dates are
// "YYYY-MM-DD", or "" when unknown.
type MovieMetadata struct {
	PosterPath       string   `json:"-"`
	OriginalTitle    string   `json:"originalTitle"`
	Overview         string   `json:"overview"`
	Studio           string   `json:"studio"`
	Genres           []string `json:"genres"`
	Keywords         []string `json:"keywords"`
	Certification    string   `json:"certification"`
	OriginalLanguage string   `json:"originalLanguage"`
	Runtime          int      `json:"runtime"`
	Popularity       float64  `json:"popularity"`
	TmdbRating       float64  `json:"tmdbRating"`
	TmdbVotes        int      `json:"tmdbVotes"`
	InCinemas        string   `json:"inCinemas"`
	DigitalRelease   string   `json:"digitalRelease"`
	PhysicalRelease  string   `json:"physicalRelease"`
	ImdbID           string   `json:"imdbId"`
	YoutubeTrailerID string   `json:"youTubeTrailerId"`
	CollectionTmdbID int      `json:"-"`
	CollectionTitle  string   `json:"-"`
}

// MovieIndexItem is one movie in the Movies index.
type MovieIndexItem struct {
	MovieLibraryEntry
	MovieMetadata
	Path        string                `json:"path"`
	Status      string                `json:"status"`
	ReleaseDate string                `json:"releaseDate"`
	IsAvailable bool                  `json:"isAvailable"`
	Collection  *MovieIndexCollection `json:"collection,omitempty"`
	SizeOnDisk  int64                 `json:"sizeOnDisk"`
	Tags        []int                 `json:"tags"`
	Queued      bool                  `json:"queued"`
}
