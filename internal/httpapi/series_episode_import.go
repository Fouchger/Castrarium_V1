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
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

var errEpisodeTitleUnknown = errors.New("the episode has no title yet")

var errFileHoldsOtherEpisodes = errors.New("the file it would replace also holds episodes which this one does not")

var errUnknownQualityFile = errors.New("a file of unknown quality is replaced only by a release picked by hand")

// importEpisode imports the file of a download which holds an episode, and
// returns where it went. The files it replaces are removed. byHand says the
// user picked the release, which alone may replace a file of unknown quality.
func (s *Server) importEpisode(ctx context.Context, series models.SeriesLibraryEntry, episodeID int, contentPath, quality, release string, byHand bool) (string, error) {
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
	// Checked before anything is written. Ported from Sonarr (GPL-3.0), commit
	// f8e9c8e: src/NzbDrone.Core/MediaFiles/EpisodeImport/Specifications/
	// SameEpisodesImportSpecification.cs.
	if !coversReplacedFiles(episodes, held) {
		return "", errFileHoldsOtherEpisodes
	}
	if !byHand && slices.ContainsFunc(held, func(e models.SeriesEpisode) bool {
		return e.Path != "" && !models.QualityKnown(e.Quality)
	}) {
		return "", errUnknownQualityFile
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
			// The caller marks the episode grabbed; the file's others have the
			// same quality.
			if e.ID != episodeID {
				if err := db.MarkEpisodeImported(ctx, s.DB, e.ID, quality); err != nil {
					applog.Warnf("Series", "marking episode %d imported: %v", e.ID, err)
				}
			}
		}
		s.publishEpisodeImported(ctx, series, held, contentPath, dest, quality, info.Size())
	}
	return dest, nil
}

// coversReplacedFiles reports whether every episode of each file held has is
// among held, so that replacing those files loses no episode (#626).
func coversReplacedFiles(episodes, held []models.SeriesEpisode) bool {
	replaced := map[string]bool{}
	covered := map[int]bool{}
	for _, e := range held {
		covered[e.ID] = true
		if e.Path != "" {
			replaced[e.Path] = true
		}
	}
	return !slices.ContainsFunc(episodes, func(e models.SeriesEpisode) bool {
		return replaced[e.Path] && !covered[e.ID]
	})
}

// publishEpisodeImported reports the files an import replaced, then the
// import.
func (s *Server) publishEpisodeImported(ctx context.Context, series models.SeriesLibraryEntry, held []models.SeriesEpisode, source, dest, quality string, size int64) {
	dir := seriesDir(series)
	var old []connect.File
	seen := map[string]bool{}
	for _, e := range held {
		if e.Path == "" || seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		file := connectFile(dir, e.Path, e.Quality, e.Size)
		old = append(old, file)
		publishEpisodeFileDeleted(ctx, s.DB, series, held, file, true)
	}
	episodes := connectEpisodes(held)
	event := importEvent(connect.Media{Title: series.Title, Type: series.SeriesType}, connect.Series, episodes, quality)
	event.Files, event.DeletedFiles, event.IsUpgrade = []connect.File{connectFile(dir, dest, quality, size)}, old, len(old) > 0
	event.SourcePath = source
	publishSeries(ctx, s.DB, series, event)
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
			if path, _ = s.findEpisodeFile(ctx, series, e.ID); path == "" {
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
	var files []connect.File
	defer func() {
		if len(files) > 0 {
			publishSeries(ctx, s.DB, series, connect.Event{Trigger: connect.OnRename, Files: files, Title: "Episode Files Renamed", Message: series.Title})
		}
	}()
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
		file := connectFile(root, r.renamed, "", 0)
		file.PreviousPath = r.existing
		files = append(files, file)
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
	}
	return renamed, failed
}
