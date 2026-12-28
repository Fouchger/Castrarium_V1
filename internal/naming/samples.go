package naming

import "github.com/Fouchger/Castrarium/internal/models"

// Examples are the names a configuration gives the apps' sample titles; "" for
// an invalid format.
type Examples struct {
	SingleEpisodeExample     string `json:"singleEpisodeExample"`
	MultiEpisodeExample      string `json:"multiEpisodeExample"`
	DailyEpisodeExample      string `json:"dailyEpisodeExample"`
	AnimeEpisodeExample      string `json:"animeEpisodeExample"`
	AnimeMultiEpisodeExample string `json:"animeMultiEpisodeExample"`
	SeriesFolderExample      string `json:"seriesFolderExample"`
	SeasonFolderExample      string `json:"seasonFolderExample"`
	SpecialsFolderExample    string `json:"specialsFolderExample"`
	MovieExample             string `json:"movieExample"`
	MovieFolderExample       string `json:"movieFolderExample"`
}

// Sample builds the examples of the page.
func (c Config) Sample() Examples {
	invalid := c.Validate()
	series := func(kind string) Series {
		return Series{Title: "The Series Title's!", Year: 2010, ImdbID: "tt12345", TvdbID: 12345, TmdbID: 11223, Type: kind}
	}
	episodes := []Episode{
		{Season: 1, Number: 1, Absolute: 1, Title: "Episode Title (1)", AirDate: "2013-10-30"},
		{Season: 1, Number: 2, Absolute: 2, Title: "Episode Title (2)"},
		{Season: 1, Number: 3, Absolute: 3, Title: "Episode Title (3)"},
	}
	info := &models.MediaInfo{VideoCodec: "x264", VideoBitDepth: 10, VideoDynamicRange: "HDR", VideoDynamicRangeType: "HLG",
		AudioStreams:    []models.AudioStream{{Language: "ger", Codec: "DTS", Channels: 5.1}},
		SubtitleStreams: []models.SubtitleStream{{Language: "eng"}, {Language: "ger"}}}
	file := func(name string) File {
		return File{Quality: "WEBDL-1080p", Proper: true, ReleaseGroup: "RlsGrp", SceneName: name, Path: name + ".mkv", MediaInfo: info}
	}
	// Renaming is shown as if on, as the fields are only shown then.
	on := c
	on.RenameEpisodes, on.RenameMovies = true, true
	named := func(field string, build func() string) string {
		if invalid[field] != "" {
			return ""
		}
		return build()
	}
	episode := func(field, kind, release string, list []Episode) string {
		return named(field, func() string { return on.EpisodeFileName(series(kind), list, file(release)) })
	}
	movie := Movie{Title: "The Movie: Title", OriginalTitle: "The Original Movie Title", Collection: "The Movie Collection",
		Certification: "R", Year: 2010, ImdbID: "tt0066921", TmdbID: 345691}
	movieFile := file("The.Movie.Title.2010.1080p.BluRay.DTS.x264-EVOLVE")
	movieFile.Quality, movieFile.ReleaseGroup, movieFile.Edition = "Bluray-1080p", "EVOLVE", "Ultimate Extended Edition"
	return Examples{
		SingleEpisodeExample:     episode("standardEpisodeFormat", "standard", "The.Series.Title's!.S01E01.1080p.WEBDL.x264-EVOLVE", episodes[:1]),
		MultiEpisodeExample:      episode("standardEpisodeFormat", "standard", "The.Series.Title's!.S01E01-E03.1080p.WEBDL.x264-EVOLVE", episodes),
		DailyEpisodeExample:      episode("dailyEpisodeFormat", "daily", "The.Series.Title's!.2013.10.30.1080p.WEBDL.x264-EVOLVE", episodes[:1]),
		AnimeEpisodeExample:      episode("animeEpisodeFormat", "anime", "[RlsGroup] The Series Title's! - 001 [1080P]", episodes[:1]),
		AnimeMultiEpisodeExample: episode("animeEpisodeFormat", "anime", "[RlsGroup] The Series Title's! - 001 - 103 [1080p]", episodes),
		SeriesFolderExample:      named("seriesFolderFormat", func() string { return c.SeriesFolder(series("standard")) }),
		SeasonFolderExample:      named("seasonFolderFormat", func() string { return c.SeasonFolder(series("standard"), 1) }),
		SpecialsFolderExample:    named("specialsFolderFormat", func() string { return c.SeasonFolder(series("standard"), 0) }),
		MovieExample:             named("standardMovieFormat", func() string { return on.MovieFileName(movie, movieFile) }),
		MovieFolderExample:       named("movieFolderFormat", func() string { return c.MovieFolder(movie) }),
	}
}
