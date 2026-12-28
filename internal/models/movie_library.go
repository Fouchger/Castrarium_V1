package models

import "time"

// MovieLibraryEntry is one title in Castrarium's own Radarr-equivalent
// library — a movie the user has told Castrarium to manage, independent of
// Seerr-style request tracking (see Media/MediaRequest). RootFolder is
// free-text for this phase; a later phase replaces it with a real Root
// Folder entity (see issue #200).
type MovieLibraryEntry struct {
	ID               int       `json:"id"`
	TmdbID           int       `json:"tmdbId"`
	Title            string    `json:"title"`
	Year             int       `json:"year,omitempty"`
	PosterPath       string    `json:"posterPath,omitempty"`
	Monitored        bool      `json:"monitored"`
	QualityProfileID int       `json:"qualityProfileId"`
	QualityProfile   string    `json:"qualityProfile"`
	RootFolder       string    `json:"rootFolder"`
	HasFile          bool      `json:"hasFile"`
	FileQuality      string    `json:"fileQuality,omitempty"`
	Profile          QualityProfile `json:"-"`
	CutoffUnmet      bool      `json:"cutoffUnmet"`
	AddedAt          time.Time `json:"addedAt"`
	// FolderPath is the movie's own folder, "" if not recorded yet.
	FolderPath          string `json:"-"`
	MinimumAvailability string `json:"minimumAvailability"`
	// Version is 1, or higher for an extra copy of a movie already in the
	// library.
	Version int `json:"version"`
}

// MovieCollection is a TMDB collection and its monitoring options, Radarr's
// MovieCollection.
type MovieCollection struct {
	TmdbID              int        `json:"tmdbId"`
	Title               string     `json:"title"`
	Overview            string     `json:"overview"`
	PosterPath          string     `json:"posterPath"`
	BackdropPath        string     `json:"backdropPath"`
	Monitored           bool       `json:"monitored"`
	QualityProfileID    int        `json:"qualityProfileId"`
	RootFolder          string     `json:"rootFolderPath"`
	MinimumAvailability string     `json:"minimumAvailability"`
	SearchOnAdd         bool       `json:"searchOnAdd"`
	Tags                []int      `json:"tags"`
	LastInfoSync        *time.Time `json:"lastInfoSync,omitempty"`
}

// CollectionMovie is one movie of a stored collection.
type CollectionMovie struct {
	TmdbID           int      `json:"tmdbId"`
	Title            string   `json:"title"`
	Year             int      `json:"year"`
	Overview         string   `json:"overview"`
	PosterPath       string   `json:"posterPath"`
	InCinemas        string   `json:"inCinemas"`
	DigitalRelease   string   `json:"digitalRelease"`
	PhysicalRelease  string   `json:"physicalRelease"`
	Runtime          int      `json:"runtime"`
	Genres           []string `json:"genres"`
	Certification    string   `json:"certification"`
	ImdbID           string   `json:"imdbId"`
	YoutubeTrailerID string   `json:"youTubeTrailerId"`
	TmdbRating       float64  `json:"tmdbRating"`
	TmdbVotes        int      `json:"tmdbVotes"`
	// Worked out when listed.
	Status      string `json:"status"`
	Folder      string `json:"folder"`
	IsExisting  bool   `json:"isExisting"`
	IsExcluded  bool   `json:"isExcluded"`
	IsAvailable bool   `json:"isAvailable"`
	// The library entry, when IsExisting.
	LibraryID           int    `json:"libraryId,omitempty"`
	Monitored           bool   `json:"monitored"`
	HasFile             bool   `json:"hasFile"`
	MinimumAvailability string `json:"-"`
}
