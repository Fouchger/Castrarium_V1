package naming

import (
	"errors"
	"strings"
)

var excludedFolderNames = []string{"extras", "extrafanart", "behind the scenes", "deleted scenes", "featurettes",
	"interviews", "other", "scenes", "samples", "shorts", "trailers", "theme music", "backdrops", "@eadir", "plex versions"}

// Validate returns what is wrong with a naming, by field.
func (c Config) Validate() map[string]string {
	out := map[string]string{}
	check := func(field, value string, ok bool, message string) {
		switch {
		case strings.TrimSpace(value) == "":
			out[field] = "Must not be empty"
		case strings.ContainsRune(value, 0):
			out[field] = "Contains illegal characters"
		case !ok:
			out[field] = message
		}
	}
	numbered := func(v string) bool {
		return seasonEpisodePattern.MatchString(v) || (seasonPattern.MatchString(v) && episodePattern.MatchString(v)) || originalToken.MatchString(v)
	}
	// No ".." part: a format must not lead out of its folder.
	for field, value := range map[string]string{"standardEpisodeFormat": c.StandardEpisodeFormat,
		"dailyEpisodeFormat": c.DailyEpisodeFormat, "animeEpisodeFormat": c.AnimeEpisodeFormat} {
		ok, message := numbered(value), "Must contain season and episode numbers OR Original Title"
		switch field {
		case "dailyEpisodeFormat":
			ok, message = ok || airDatePattern.MatchString(value), "Must contain Air Date OR Season and Episode OR Original Title"
		case "animeEpisodeFormat":
			ok, message = ok || absolutePattern.MatchString(value), "Must contain Absolute Episode number OR Season and Episode OR Original Title"
		}
		check(field, value, ok, message)
	}
	check("seriesFolderFormat", c.SeriesFolderFormat, seriesTitleToken.MatchString(c.SeriesFolderFormat), "Must contain series title")
	check("seasonFolderFormat", c.SeasonFolderFormat, seasonPattern.MatchString(c.SeasonFolderFormat), "Must contain season number")
	specials := strings.ToLower(strings.TrimSpace(c.SpecialsFolderFormat))
	excluded := strings.HasPrefix(specials, ".")
	for _, name := range excludedFolderNames {
		excluded = excluded || specials == name
	}
	check("specialsFolderFormat", c.SpecialsFolderFormat, !excluded, "Matches excluded subfolder pattern")
	movieTitle := func(v string) bool {
		key := tokenKey(v)
		return strings.Contains(key, "movietitle") || strings.Contains(key, "moviecleantitle") ||
			strings.Contains(key, "movieoriginaltitle") || strings.Contains(key, "moviecleanoriginaltitle")
	}
	check("standardMovieFormat", c.StandardMovieFormat, movieTitle(c.StandardMovieFormat) || originalToken.MatchString(c.StandardMovieFormat),
		"Must contain movie title OR Original Title")
	check("movieFolderFormat", c.MovieFolderFormat, movieTitle(c.MovieFolderFormat), "Must contain movie title")
	for field, value := range map[string]string{"seriesFolderFormat": c.SeriesFolderFormat, "seasonFolderFormat": c.SeasonFolderFormat,
		"movieFolderFormat": c.MovieFolderFormat, "specialsFolderFormat": c.SpecialsFolderFormat, "standardMovieFormat": c.StandardMovieFormat} {
		if strings.ContainsAny(value, `/\`) {
			out[field] = "Contains illegal characters: / \\"
		}
	}
	for _, value := range []string{c.StandardEpisodeFormat, c.DailyEpisodeFormat, c.AnimeEpisodeFormat} {
		for _, part := range strings.Split(strings.ReplaceAll(value, `\`, "/"), "/") {
			if strings.TrimSpace(part) == ".." {
				out["standardEpisodeFormat"] = "Contains illegal characters: .."
			}
		}
	}
	if strings.ContainsAny(c.CustomColonReplacementFormat, strings.Join(badCharacters, "")+":\x00") {
		out["customColonReplacementFormat"] = "Contains illegal characters"
	}
	return out
}

// Check is Validate as one error.
func (c Config) Check() error {
	for field, message := range c.Validate() {
		return errors.New(field + ": " + message)
	}
	return nil
}
