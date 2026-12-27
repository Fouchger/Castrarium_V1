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
	QualityCutoff    string    `json:"-"`
	CutoffUnmet      bool      `json:"cutoffUnmet"`
	AddedAt          time.Time `json:"addedAt"`
	// FolderPath is the movie's own folder, "" if not recorded yet.
	FolderPath          string `json:"-"`
	MinimumAvailability string `json:"minimumAvailability"`
	// Version is 1, or higher for an extra copy of a movie already in the
	// library.
	Version int `json:"version"`
}

// MovieCollection is a TMDB collection's monitoring options, Radarr's
// MovieCollection.
type MovieCollection struct {
	TmdbID              int    `json:"tmdbId"`
	Monitored           bool   `json:"monitored"`
	QualityProfileID    int    `json:"qualityProfileId"`
	RootFolder          string `json:"rootFolder"`
	MinimumAvailability string `json:"minimumAvailability"`
}
