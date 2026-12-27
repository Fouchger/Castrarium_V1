package mediaimport

import "path/filepath"

// EpisodeRenamePath is where RenameEpisode would put existingPath.
func EpisodeRenamePath(existingPath, seriesDir, seriesTitle string, year, season, episode int, seasonFolder bool) string {
	dir, baseName := episodePath(seriesDir, seriesTitle, year, season, episode, seasonFolder)
	return filepath.Join(dir, baseName+filepath.Ext(existingPath))
}
