// Package mediamanage holds the settings of Settings > Media Management and
// does what they say to files.
// Ported from Sonarr and Radarr (both GPL-3.0),
// https://github.com/Sonarr/Sonarr and https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Configuration/ConfigService.cs and
// src/NzbDrone.Core/MediaFiles. See THIRD_PARTY_LICENSES.
package mediamanage

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// Settings are the media management options. The options both apps have are
// held once.
type Settings struct {
	CreateEmptySeriesFolders bool `json:"createEmptySeriesFolders"`
	CreateEmptyMovieFolders  bool `json:"createEmptyMovieFolders"`
	DeleteEmptyFolders       bool `json:"deleteEmptyFolders"`

	// EpisodeTitleRequired is "always", "bulkSeasonReleases" or "never".
	EpisodeTitleRequired            string  `json:"episodeTitleRequired"`
	SkipFreeSpaceCheckWhenGrabbing  bool    `json:"skipFreeSpaceCheckWhenGrabbing"`
	SkipFreeSpaceCheckWhenImporting bool    `json:"skipFreeSpaceCheckWhenImporting"`
	MinimumFreeSpaceWhenImporting   int     `json:"minimumFreeSpaceWhenImporting"`
	CopyUsingHardlinks              bool    `json:"copyUsingHardlinks"`
	UseScriptImport                 bool    `json:"useScriptImport"`
	ScriptImportPath                string  `json:"scriptImportPath"`
	ImportExtraFiles                bool    `json:"importExtraFiles"`
	ExtraFileExtensions             string  `json:"extraFileExtensions"`
	UserRejectedExtensions          string  `json:"userRejectedExtensions"`
	SeasonPackUpgrade               string  `json:"seasonPackUpgrade"`
	SeasonPackUpgradeThreshold      float64 `json:"seasonPackUpgradeThreshold"`

	UnmonitorDeletedEpisodes bool `json:"autoUnmonitorPreviouslyDownloadedEpisodes"`
	UnmonitorDeletedMovies   bool `json:"autoUnmonitorPreviouslyDownloadedMovies"`
	// DownloadPropersAndRepacks is "preferAndUpgrade", "doNotUpgrade" or
	// "doNotPrefer".
	DownloadPropersAndRepacks string `json:"downloadPropersAndRepacks"`
	EnableMediaInfo           bool   `json:"enableMediaInfo"`
	// RescanAfterRefresh is "always", "afterManual" or "never".
	RescanAfterRefresh string `json:"rescanAfterRefresh"`
	// FileDate is for episodes, MovieFileDate for movies.
	FileDate              string `json:"fileDate"`
	MovieFileDate         string `json:"movieFileDate"`
	RecycleBin            string `json:"recycleBin"`
	RecycleBinCleanupDays int    `json:"recycleBinCleanupDays"`

	SetPermissionsLinux bool   `json:"setPermissionsLinux"`
	ChmodFolder         string `json:"chmodFolder"`
	ChownGroup          string `json:"chownGroup"`
}

// Default is the apps' defaults.
func Default() Settings {
	return Settings{
		EpisodeTitleRequired:          "always",
		MinimumFreeSpaceWhenImporting: 100,
		CopyUsingHardlinks:            true,
		ExtraFileExtensions:           "srt",
		SeasonPackUpgrade:             "all",
		SeasonPackUpgradeThreshold:    100,
		DownloadPropersAndRepacks:     "preferAndUpgrade",
		EnableMediaInfo:               true,
		RescanAfterRefresh:            "always",
		FileDate:                      "none",
		MovieFileDate:                 "none",
		RecycleBinCleanupDays:         7,
		ChmodFolder:                   "755",
	}
}

var current atomic.Pointer[Settings]

// Current is the saved settings.
func Current() Settings {
	if s := current.Load(); s != nil {
		return *s
	}
	return Default()
}

// Set makes s the settings in use.
func Set(s Settings) { current.Store(&s) }

// Extensions splits a "srt, nfo" list into ".srt", ".nfo".
func Extensions(list string) []string {
	var out []string
	for _, e := range strings.Split(list, ",") {
		if e = strings.ToLower(strings.TrimLeft(strings.TrimSpace(e), "*.")); e != "" {
			out = append(out, "."+e)
		}
	}
	return out
}

// Under reports whether path is dir or inside it.
func Under(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Validate returns what is wrong, by field. rootFolders are the library
// folders, which a recycle bin must be apart from: it is emptied by age.
func (s Settings) Validate(rootFolders []string) map[string]string {
	out := map[string]string{}
	oneOf := func(field, value string, allowed ...string) {
		if !slices.Contains(allowed, value) {
			out[field] = "Invalid value"
		}
	}
	oneOf("episodeTitleRequired", s.EpisodeTitleRequired, "always", "bulkSeasonReleases", "never")
	oneOf("seasonPackUpgrade", s.SeasonPackUpgrade, "all", "threshold", "any")
	oneOf("downloadPropersAndRepacks", s.DownloadPropersAndRepacks, "preferAndUpgrade", "doNotUpgrade", "doNotPrefer")
	oneOf("rescanAfterRefresh", s.RescanAfterRefresh, "always", "afterManual", "never")
	oneOf("fileDate", s.FileDate, "none", "localAirDate", "utcAirDate")
	oneOf("movieFileDate", s.MovieFileDate, "none", "cinemas", "release")
	if s.SeasonPackUpgradeThreshold < 0 || s.SeasonPackUpgradeThreshold > 100 {
		out["seasonPackUpgradeThreshold"] = "Must be between 0 and 100"
	}
	if s.MinimumFreeSpaceWhenImporting < 0 {
		out["minimumFreeSpaceWhenImporting"] = "Must not be negative"
	}
	if s.RecycleBinCleanupDays < 0 {
		out["recycleBinCleanupDays"] = "Must not be negative"
	}
	if s.RecycleBin != "" {
		if problem := RecycleBinProblem(s.RecycleBin, rootFolders); problem != "" {
			out["recycleBin"] = problem
		}
	}
	if s.UseScriptImport && !filepath.IsAbs(s.ScriptImportPath) {
		out["scriptImportPath"] = "Must be the full path of a script"
	}
	if s.SetPermissionsLinux {
		if mode, err := strconv.ParseUint(s.ChmodFolder, 8, 32); err != nil || mode > 0o7777 || mode&0o700 != 0o700 {
			out["chmodFolder"] = "Must be an octal mode which lets the owner read, write and open folders"
		}
	}
	return out
}

// RecycleBinProblem is why a folder cannot be the recycle bin, or "".
func RecycleBinProblem(bin string, rootFolders []string) string {
	if !filepath.IsAbs(bin) || filepath.Dir(filepath.Clean(bin)) == filepath.Clean(bin) {
		return "Must be a full path to a folder of its own"
	}
	for _, root := range rootFolders {
		if Under(root, bin) || Under(bin, root) {
			return "Must not be, contain or be inside a root folder: " + root
		}
	}
	return ""
}
