// Package naming builds the file and folder names of movies and episodes from
// the formats in Settings > Media Management.
// Ported from Sonarr and Radarr (both GPL-3.0),
// https://github.com/Sonarr/Sonarr and https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Organizer. See THIRD_PARTY_LICENSES.
package naming

import "sync/atomic"

// Colon replacement choices, Sonarr's ColonReplacementFormat.
const (
	ColonDelete = iota
	ColonDash
	ColonSpaceDash
	ColonSpaceDashSpace
	ColonSmart
	ColonCustom
)

// Multi-episode styles, Sonarr's MultiEpisodeStyle.
const (
	Extend = iota
	Duplicate
	Repeat
	Scene
	Range
	PrefixedRange
)

// Config is the naming of movies and episodes. The settings both apps have are
// held once.
type Config struct {
	ReplaceIllegalCharacters     bool   `json:"replaceIllegalCharacters"`
	ColonReplacementFormat       int    `json:"colonReplacementFormat"`
	CustomColonReplacementFormat string `json:"customColonReplacementFormat"`

	RenameEpisodes        bool   `json:"renameEpisodes"`
	MultiEpisodeStyle     int    `json:"multiEpisodeStyle"`
	StandardEpisodeFormat string `json:"standardEpisodeFormat"`
	DailyEpisodeFormat    string `json:"dailyEpisodeFormat"`
	AnimeEpisodeFormat    string `json:"animeEpisodeFormat"`
	SeriesFolderFormat    string `json:"seriesFolderFormat"`
	SeasonFolderFormat    string `json:"seasonFolderFormat"`
	SpecialsFolderFormat  string `json:"specialsFolderFormat"`

	RenameMovies        bool   `json:"renameMovies"`
	StandardMovieFormat string `json:"standardMovieFormat"`
	MovieFolderFormat   string `json:"movieFolderFormat"`
}

// Default is the naming Castrarium used before it could be changed, so that an
// upgrade renames nothing.
func Default() Config {
	return Config{
		ColonReplacementFormat: ColonSmart,
		RenameEpisodes:         true,
		MultiEpisodeStyle:      PrefixedRange,
		StandardEpisodeFormat:  "{Series TitleYear} - S{season:00}E{episode:00}",
		DailyEpisodeFormat:     "{Series TitleYear} - S{season:00}E{episode:00}",
		AnimeEpisodeFormat:     "{Series TitleYear} - S{season:00}E{episode:00}",
		SeriesFolderFormat:     "{Series TitleYear}",
		SeasonFolderFormat:     "Season {season:00}",
		SpecialsFolderFormat:   "Season 00",
		RenameMovies:           true,
		StandardMovieFormat:    "{Movie Title} ({Release Year})",
		MovieFolderFormat:      "{Movie Title} ({Release Year})",
	}
}

var current atomic.Pointer[Config]

// Current is the saved naming.
func Current() Config {
	if c := current.Load(); c != nil {
		return *c
	}
	return Default()
}

// Set makes c the naming in use.
func Set(c Config) { current.Store(&c) }
