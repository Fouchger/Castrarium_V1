// Ported from Sonarr's RescanSeries command (GPL-3.0),
// https://github.com/Sonarr/Sonarr (commit f8e9c8e):
// src/NzbDrone.Core/MediaFiles/DiskScanService.cs.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
)

var (
	scanExcludedSubFolders = regexp.MustCompile(`(?i)(?:/|^)(?:@eadir|\.@__thumb|plex versions|\.[^/]+)/`)
	scanExtrasSubFolders   = regexp.MustCompile(`(?i)(?:/|^)(?:extras|extrafanart|behind the scenes|deleted scenes|featurettes|interviews|other|scenes|samples|shorts|trailers|theme[-_. ]music|backdrops)/`)
	scanExtraFiles         = regexp.MustCompile(`(?i)-(?:trailer|other|behindthescenes|deleted|featurette|interview|scene|short)\.[^.]+$`)
	scanExcludedFiles      = regexp.MustCompile(`(?i)^\.(?:_|unmanic|DS_Store$)|^Thumbs\.db$`)

	// S01E02, and the further episodes of S01E02E03 or S01E02-E03.
	scanEpisodePattern = regexp.MustCompile(`(?i)s(\d{1,2})[ ._-]?e(\d{1,3})((?:-?e\d{1,3})*)`)
	scanExtraEpisode   = regexp.MustCompile(`(?i)e(\d{1,3})`)
	scanAirDate        = regexp.MustCompile(`((?:19|20)\d{2})[ ._-](\d{2})[ ._-](\d{2})`)
)

// seriesVideoFiles returns the video files under folder that Sonarr would
// consider: not hidden, not extras.
func seriesVideoFiles(folder string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !mediamanage.IsVideo(d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if scanExcludedSubFolders.MatchString(rel) || scanExtrasSubFolders.MatchString(rel) ||
			scanExtraFiles.MatchString(d.Name()) || scanExcludedFiles.MatchString(d.Name()) {
			return nil
		}
		out = append(out, path)
		return nil
	})
	return out, err
}

// episodeNumbers reads the season and episode numbers from a file name.
func episodeNumbers(name string) (season int, episodes []int, ok bool) {
	m := scanEpisodePattern.FindStringSubmatch(name)
	if m == nil {
		return 0, nil, false
	}
	season, _ = strconv.Atoi(m[1])
	first, _ := strconv.Atoi(m[2])
	episodes = []int{first}
	for _, extra := range scanExtraEpisode.FindAllStringSubmatch(m[3], -1) {
		n, _ := strconv.Atoi(extra[1])
		episodes = append(episodes, n)
	}
	return season, episodes, true
}

func dirIsEmpty(path string) bool {
	entries, err := os.ReadDir(path)
	return err != nil || len(entries) == 0
}

// scanSeries brings a series' episodes in line with what is on disk.
func (s *Server) scanSeries(ctx context.Context, series models.SeriesLibraryEntry) {
	dir := seriesDir(series)
	found := map[int]string{} // episode id -> quality
	sizes := map[int]int64{}
	paths := map[int]string{}
	if mediamanage.Current().CreateEmptySeriesFolders {
		createEmptyFolder(series.RootFolder, dir)
	}
	if _, err := os.Stat(dir); err != nil {
		// Sonarr skips when the root folder is gone or empty, so an
		// unmounted drive doesn't mark everything missing. A series with no
		// recorded folder is skipped too: its folder may be named otherwise.
		if !os.IsNotExist(err) || series.FolderPath == "" || dirIsEmpty(series.RootFolder) {
			applog.Warnf("LibraryScan", "Skipping %s: folder %s is not available", series.Title, dir)
			return
		}
	} else {
		files, err := seriesVideoFiles(dir)
		if err != nil {
			applog.Warnf("LibraryScan", "Skipping %s: %v", series.Title, err)
			return
		}
		recorded, err := db.ListEpisodeFiles(ctx, s.DB, series.ID)
		if err != nil {
			applog.Warnf("LibraryScan", "Skipping %s: %v", series.Title, err)
			return
		}
		known := knownFiles(files, recorded)
		record := func(file string, ids []int) {
			var size int64
			if info, err := os.Stat(file); err == nil {
				size = info.Size()
			}
			for _, id := range ids {
				found[id] = models.ParseQuality(filepath.Base(file))
				sizes[id] = size
				paths[id] = file
			}
		}
		// Only a file which is not recorded yet is matched by its name, as in Sonarr's DiskScanService: the numbers in
		// a name may no longer be the episode's, and a file may have been assigned by hand. Recorded files come last so
		// that another file of the same numbers does not take their place.
		for _, file := range files {
			if known[file] == nil {
				record(file, s.matchEpisodes(ctx, series, filepath.Base(file)))
			}
		}
		for _, file := range files {
			record(file, known[file])
		}
	}

	existing, err := db.ListEpisodesWithFilesForSeries(ctx, s.DB, series.ID)
	if err != nil {
		applog.Warnf("LibraryScan", "Listing episodes of %s: %v", series.Title, err)
		return
	}
	had := map[int]bool{}
	for _, ep := range existing {
		had[ep.ID] = true
		if _, ok := found[ep.ID]; !ok {
			if err := db.ClearEpisodeFile(ctx, s.DB, ep.ID); err != nil {
				applog.Warnf("LibraryScan", "Clearing episode %d: %v", ep.ID, err)
			} else if mediamanage.Current().UnmonitorDeletedEpisodes {
				if err := db.SetEpisodesMonitored(ctx, s.DB, []int{ep.ID}, false); err != nil {
					applog.Warnf("LibraryScan", "Unmonitoring episode %d: %v", ep.ID, err)
				}
			}
		}
	}
	added := 0
	for id, quality := range found {
		if had[id] {
			continue
		}
		if err := db.MarkEpisodeImported(ctx, s.DB, id, quality); err != nil {
			applog.Warnf("LibraryScan", "Marking episode %d: %v", id, err)
			continue
		}
		added++
	}
	for id, size := range sizes {
		if err := db.SetEpisodeFile(ctx, s.DB, id, paths[id], size); err != nil {
			applog.Warnf("LibraryScan", "Recording the file of episode %d: %v", id, err)
		}
	}
	// "Change File Date" on rescan.
	if mediamanage.Current().FileDate != "none" {
		if episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID); err == nil {
			for _, e := range episodes {
				if path, ok := paths[e.ID]; ok {
					setEpisodeFileDate(path, e.AirDate)
				}
			}
		}
	}
	if added > 0 {
		plexsync.CompleteAndNotify(ctx, s.DB, "tv", series.TmdbID, false)
	}
}

// knownFiles returns the episodes of each file on disk which is already recorded. A recorded path which is gone is
// taken to be the one file of its name, so that a moved series folder keeps its files.
func knownFiles(files []string, recorded map[string][]int) map[string][]int {
	known := map[string][]int{}
	present, named := map[string]bool{}, map[string][]string{}
	for _, file := range files {
		present[file] = true
		named[filepath.Base(file)] = append(named[filepath.Base(file)], file)
	}
	for path, ids := range recorded {
		if !present[path] {
			same := named[filepath.Base(path)]
			if len(same) != 1 {
				continue
			}
			path = same[0]
		}
		known[path] = append(known[path], ids...)
	}
	return known
}

// matchEpisodes returns the ids of the episodes a file holds.
func (s *Server) matchEpisodes(ctx context.Context, series models.SeriesLibraryEntry, name string) []int {
	if season, numbers, ok := episodeNumbers(name); ok {
		var ids []int
		for _, n := range numbers {
			if ep, err := db.FindEpisode(ctx, s.DB, series.ID, season, n); err == nil {
				ids = append(ids, ep.ID)
			}
		}
		return ids
	}
	if series.SeriesType == "daily" {
		if m := scanAirDate.FindStringSubmatch(name); m != nil {
			ids, err := db.FindEpisodeIDsByAirDate(ctx, s.DB, series.ID, m[1]+"-"+m[2]+"-"+m[3])
			if err == nil {
				return ids
			}
		}
	}
	return nil
}

type seriesScanStatus struct {
	Running bool   `json:"running"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current"`
}

var seriesScan struct {
	sync.Mutex
	status seriesScanStatus
}

func currentSeriesScan() seriesScanStatus {
	seriesScan.Lock()
	defer seriesScan.Unlock()
	return seriesScan.status
}

// handleStartSeriesScan implements POST /api/v1/libraryimport/series/scan:
// rescans every series in the library, as Sonarr's RescanSeries command does.
// A scan already running is left to finish.
func (s *Server) handleStartSeriesScan(w http.ResponseWriter, r *http.Request) {
	library, err := db.ListSeriesLibrary(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the series library.")
		return
	}
	seriesScan.Lock()
	if !seriesScan.status.Running {
		seriesScan.status = seriesScanStatus{Running: true, Total: len(library)}
		go s.runSeriesScan(context.Background(), library)
	}
	status := seriesScan.status
	seriesScan.Unlock()
	writeJSON(w, http.StatusAccepted, status)
}

func (s *Server) runSeriesScan(ctx context.Context, library []models.SeriesLibraryEntry) {
	defer func() {
		seriesScan.Lock()
		seriesScan.status.Running = false
		seriesScan.status.Current = ""
		seriesScan.Unlock()
	}()
	for _, series := range library {
		seriesScan.Lock()
		seriesScan.status.Current = series.Title
		seriesScan.Unlock()
		s.scanSeries(ctx, series)
		seriesScan.Lock()
		seriesScan.status.Done++
		seriesScan.Unlock()
	}
}

// handleGetSeriesScan implements GET /api/v1/libraryimport/series/scan.
func (s *Server) handleGetSeriesScan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentSeriesScan())
}
