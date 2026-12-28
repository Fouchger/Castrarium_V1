// Importing and renaming episode files under the names of Settings > Media
// Management.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/MediaFiles. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

var errEpisodeTitleUnknown = errors.New("the episode has no title yet")

// importEpisode imports the file of a download which holds an episode, and
// returns where it went. The files it replaces are removed.
func (s *Server) importEpisode(ctx context.Context, series models.SeriesLibraryEntry, episodeID int, contentPath, quality, release string) (string, error) {
	episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(episodes, func(e models.SeriesEpisode) bool { return e.ID == episodeID })
	if at < 0 {
		return "", db.ErrNotFound
	}
	held := []models.SeriesEpisode{episodes[at]}
	// A file may hold further episodes of the season.
	if season, numbers, ok := episodeNumbers(filepath.Base(contentPath)); ok && season == held[0].SeasonNumber &&
		slices.Contains(numbers, held[0].EpisodeNumber) {
		for _, e := range episodes {
			if e.ID != episodeID && e.SeasonNumber == season && slices.Contains(numbers, e.EpisodeNumber) {
				held = append(held, e)
			}
		}
	}
	var named []naming.Episode
	var replaced []string
	for _, e := range held {
		if episodeTitleMissing(series.SeriesType, e, bulkSeason(episodes, e), time.Now()) {
			return "", errEpisodeTitleUnknown
		}
		named = append(named, namingEpisode(e))
		if e.Path != "" {
			replaced = append(replaced, e.Path)
		}
	}
	file := importedFile(ctx, contentPath, quality, release, series.Title,
		naming.Current().EpisodeFormat(series.SeriesType, held[0].SeasonNumber))
	dest, err := mediaimport.EpisodeInto(contentPath, seriesDir(series), namingSeries(series), named, file, series.SeasonFolder)
	if err != nil {
		return "", err
	}
	if err := mediaimport.RemoveReplaced(dest, replaced...); err != nil {
		applog.Warnf("Series", "removing the replaced file of episode %d: %v", episodeID, err)
	}
	setEpisodeFileDate(dest, held[0].AirDate)
	if info, err := os.Stat(dest); err == nil {
		for _, e := range held {
			if err := db.SetEpisodeFile(ctx, s.DB, e.ID, dest, info.Size()); err != nil {
				applog.Warnf("Series", "recording the file of episode %d: %v", e.ID, err)
			}
		}
	}
	return dest, nil
}

// episodeRename is one file whose name is not what the naming gives it.
type episodeRename struct {
	episodes          []models.SeriesEpisode
	existing, renamed string
}

// episodeRenames lists the files of a series which "Organize" would rename,
// optionally those of one season or holding one episode.
func (s *Server) episodeRenames(ctx context.Context, series models.SeriesLibraryEntry, season *int, episodeID int) ([]episodeRename, error) {
	episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		return nil, err
	}
	// A file holding several episodes is renamed once.
	var paths []string
	held := map[string][]models.SeriesEpisode{}
	for _, e := range episodes {
		if !e.HasFile {
			continue
		}
		path := e.Path
		if info, err := os.Stat(path); path == "" || err != nil || info.IsDir() {
			if path = s.findEpisodeFile(ctx, series, e.ID); path == "" {
				continue
			}
		}
		if held[path] == nil {
			paths = append(paths, path)
		}
		held[path] = append(held[path], e)
	}
	var out []episodeRename
	for _, path := range paths {
		list := held[path]
		if season != nil && list[0].SeasonNumber != *season {
			continue
		}
		if episodeID != 0 && !slices.ContainsFunc(list, func(e models.SeriesEpisode) bool { return e.ID == episodeID }) {
			continue
		}
		var named []naming.Episode
		for _, e := range list {
			named = append(named, namingEpisode(e))
		}
		file := episodeRecordFile(ctx, path, list[0].Quality, series.Title, list[0].SeasonNumber, series.SeriesType)
		renamed := mediaimport.EpisodeRenamePath(path, seriesDir(series), namingSeries(series), named, file, series.SeasonFolder)
		if renamed != path {
			out = append(out, episodeRename{list, path, renamed})
		}
	}
	return out, nil
}

// renameEpisodeFiles carries out episodeRenames. It returns how many files
// were renamed, and what stopped the others.
func (s *Server) renameEpisodeFiles(ctx context.Context, series models.SeriesLibraryEntry, plan []episodeRename) (int, error) {
	renamed := 0
	var failed error
	root := seriesDir(series)
	for _, r := range plan {
		if !within(root, r.existing) || !within(root, r.renamed) {
			continue
		}
		if err := mediaimport.Rename(r.existing, r.renamed); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		renamed++
		renameSidecars(r.existing, r.renamed)
		for _, e := range r.episodes {
			if err := db.SetEpisodeFile(ctx, s.DB, e.ID, r.renamed, e.Size); err != nil {
				applog.Warnf("Series", "recording the new name of episode %d: %v", e.ID, err)
			}
		}
		// The folder a rename leaves empty goes too.
		if dir := filepath.Dir(r.existing); dir != root && within(root, dir) {
			_ = os.Remove(dir) // fails unless empty
		}
		if history, err := db.FindLatestEpisodeGrab(ctx, s.DB, r.episodes[0].ID); err == nil {
			relocateTorrentIfGrabbed(ctx, history.TorrentHash, r.existing, r.renamed)
		}
	}
	return renamed, failed
}
