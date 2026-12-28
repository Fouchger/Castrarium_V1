// Where the Media Management settings meet the library: what names are made
// from, and what happens to files after they are imported or deleted.
// Ported from Sonarr and Radarr (both GPL-3.0). See THIRD_PARTY_LICENSES.

package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

func namingSeries(s models.SeriesLibraryEntry) naming.Series {
	return naming.Series{Title: s.Title, Year: s.Year, TmdbID: s.TmdbID, TvdbID: s.TvdbID, ImdbID: s.ImdbID,
		Type: s.SeriesType}
}

func namingEpisode(e models.SeriesEpisode) naming.Episode {
	return naming.Episode{Season: e.SeasonNumber, Number: e.EpisodeNumber, Title: e.Title, AirDate: e.AirDate}
}

// importedFile is what a name may say about a download about to be imported.
// The file is only read when the format names something only it knows.
func importedFile(ctx context.Context, path, quality, release, title, format string) naming.File {
	tags := models.ReleaseTags(release, title)
	if release == "" {
		tags = models.ReleaseTags(filepath.Base(path), title)
	}
	f := naming.File{Quality: quality, SceneName: release, Path: path,
		ReleaseGroup: models.ParseReleaseGroup(tags), Edition: models.ParseEdition(tags)}
	f.Proper, f.Real = models.ParseRevision(tags)
	if naming.NeedsMediaInfo(format) {
		f.MediaInfo = readMedia(ctx, path)
	}
	return f
}

// movieRecordFile is what a name may say about a recorded movie file.
func movieRecordFile(f models.MovieFile) naming.File {
	return naming.File{Quality: f.Quality, Proper: f.Proper, Real: f.Real, ReleaseGroup: f.ReleaseGroup,
		Edition: f.Edition, MediaInfo: f.MediaInfo}
}

// episodeRecordFile is what a name may say about an episode file in the
// library, from what is recorded and from its current name.
func episodeRecordFile(ctx context.Context, path, quality, title string, season int, seriesType string) naming.File {
	tags := models.ReleaseTags(filepath.Base(path), title)
	f := naming.File{Quality: quality, ReleaseGroup: releaseGroup(path)}
	f.Proper, f.Real = models.ParseRevision(tags)
	if naming.NeedsMediaInfo(naming.Current().EpisodeFormat(seriesType, season)) {
		f.MediaInfo = readMedia(ctx, path)
	}
	return f
}

// unmonitorDeletedMovie follows "Unmonitor Deleted Movies".
func unmonitorDeletedMovie(ctx context.Context, pool *pgxpool.Pool, movieID int) {
	if !mediamanage.Current().UnmonitorDeletedMovies {
		return
	}
	if err := db.SetMovieMonitored(ctx, pool, movieID, false); err != nil {
		applog.Warnf("Movies", "unmonitoring movie %d: %v", movieID, err)
	}
}

// markMovieFileMissing records that a movie's file is gone.
func markMovieFileMissing(ctx context.Context, pool *pgxpool.Pool, movieID int) error {
	if err := db.MarkMovieFileMissing(ctx, pool, movieID); err != nil {
		return err
	}
	unmonitorDeletedMovie(ctx, pool, movieID)
	return nil
}

// setMovieFileDate follows "Change File Date".
func setMovieFileDate(ctx context.Context, pool *pgxpool.Pool, movieID int, path string) {
	choice := mediamanage.Current().MovieFileDate
	if choice == "none" {
		return
	}
	cinemas, release, err := db.MovieReleaseDates(ctx, pool, movieID)
	if choice == "release" {
		cinemas = release
	}
	if err == nil {
		err = mediamanage.SetFileDate(path, mediamanage.DateOf(cinemas, false))
	}
	if err != nil {
		applog.Warnf("Movies", "changing the date of %s: %v", path, err)
	}
}

func setEpisodeFileDate(path, airDate string) {
	choice := mediamanage.Current().FileDate
	if choice == "none" {
		return
	}
	if err := mediamanage.SetFileDate(path, mediamanage.DateOf(airDate, choice == "localAirDate")); err != nil {
		applog.Warnf("Series", "changing the date of %s: %v", path, err)
	}
}

// createEmptyFolder makes a title's folder before there is anything in it. A
// root folder that is missing or empty may be an unmounted drive, and is left
// alone.
func createEmptyFolder(root, dir string) {
	if root == "" || dirIsEmpty(root) || isDir(dir) || !mediamanage.Under(root, dir) {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err == nil {
		err = mediamanage.Current().ApplyPermissions(dir)
		if err != nil {
			applog.Warnf("LibraryScan", "permissions of %s: %v", dir, err)
		}
	} else {
		applog.Warnf("LibraryScan", "creating %s: %v", dir, err)
	}
}

// episodeTitleMissing is Sonarr's EpisodeTitleSpecification: an episode aired
// in the last two days whose title is not known yet waits for it, when the
// name would use it. bulk marks a season released at once.
func episodeTitleMissing(seriesType string, e models.SeriesEpisode, bulk bool, now time.Time) bool {
	required := mediamanage.Current().EpisodeTitleRequired
	if required == "never" || (required == "bulkSeasonReleases" && !bulk) ||
		!naming.Current().RequiresEpisodeTitle(seriesType, e.SeasonNumber) {
		return false
	}
	if t := strings.TrimSpace(e.Title); t != "" && !strings.EqualFold(t, "TBA") {
		return false
	}
	aired, err := time.Parse("2006-01-02", e.AirDate)
	return err == nil && now.Sub(aired) < 48*time.Hour
}

// bulkSeason reports whether four or more episodes of a season aired on the
// same day as e.
func bulkSeason(episodes []models.SeriesEpisode, e models.SeriesEpisode) bool {
	n := 0
	for _, other := range episodes {
		if other.SeasonNumber == e.SeasonNumber && other.AirDate == e.AirDate {
			n++
		}
	}
	return n >= 4
}

// CleanRecycleBin is the scheduled "Clean Up Recycle Bin".
func CleanRecycleBin(ctx context.Context, pool *pgxpool.Pool) {
	s := &Server{DB: pool}
	roots, err := s.rootFolderPaths(ctx)
	if err == nil {
		err = mediamanage.Current().CleanRecycleBin(roots, time.Now())
	}
	if err != nil {
		applog.Warnf("RecycleBin", "%v", err)
	}
}
