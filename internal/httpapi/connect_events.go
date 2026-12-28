// What the rest of the app tells Settings > Connect (#543). The events and
// their wording are Sonarr's and Radarr's, from NotificationService.cs.
// See THIRD_PARTY_LICENSES.

package httpapi

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const downloadClientName = "qBittorrent"

func tagLabels(ctx context.Context, pool *pgxpool.Pool, ids []int) []string {
	tags, err := db.ListTags(ctx, pool)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, t := range tags {
		if slices.Contains(ids, t.ID) {
			out = append(out, t.Label)
		}
	}
	return out
}

func connectMovie(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry) *connect.Media {
	tags, err := db.MovieTagIDs(ctx, pool, movie.ID)
	if err != nil {
		applog.Warnf("Connect", "reading the tags of %q: %v", movie.Title, err)
	}
	return &connect.Media{
		ID: movie.ID, Title: movie.Title, Year: movie.Year, TmdbID: movie.TmdbID, Path: movieDir(movie),
		PosterURL: connect.PosterURL(movie.PosterPath), Tags: tags, TagLabels: tagLabels(ctx, pool, tags),
	}
}

func connectSeries(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry) *connect.Media {
	tags, err := db.SeriesTagIDs(ctx, pool, series.ID)
	if err != nil {
		applog.Warnf("Connect", "reading the tags of %q: %v", series.Title, err)
	}
	return &connect.Media{
		ID: series.ID, Title: series.Title, Year: series.Year, TmdbID: series.TmdbID, Path: seriesDir(series),
		PosterURL: connect.PosterURL(series.PosterPath), Genres: series.Genres, Type: series.SeriesType,
		Tags: tags, TagLabels: tagLabels(ctx, pool, tags),
	}
}

func connectEpisodes(episodes []models.SeriesEpisode) []connect.Episode {
	out := make([]connect.Episode, len(episodes))
	for i, e := range episodes {
		out[i] = connect.Episode{ID: e.ID, Number: e.EpisodeNumber, Season: e.SeasonNumber, Title: e.Title, AirDate: e.AirDate}
	}
	return out
}

func connectFile(dir, path, quality string, size int64) connect.File {
	relative, err := filepath.Rel(dir, path)
	if err != nil {
		relative = filepath.Base(path)
	}
	return connect.File{
		Path: path, RelativePath: filepath.ToSlash(relative), Quality: quality, Size: size,
		ReleaseGroup: models.ParseReleaseGroup(filepath.Base(path)),
	}
}

func publishMovie(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, e connect.Event) {
	e.Kind, e.Media = connect.Movie, connectMovie(ctx, pool, movie)
	connect.Publish(pool, e)
}

func publishSeries(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry, e connect.Event) {
	e.Kind, e.Media = connect.Series, connectSeries(ctx, pool, series)
	connect.Publish(pool, e)
}

func publishMovieAdded(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry) {
	publishMovie(ctx, pool, movie, connect.Event{Trigger: connect.OnMovieAdded, Title: "Movie Added", Message: movie.Title + " added to library"})
}

func publishSeriesAdded(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry) {
	publishSeries(ctx, pool, series, connect.Event{Trigger: connect.OnSeriesAdd, Title: "Series Added", Message: series.Title + " added to library"})
}

// deletedMessage is what Sonarr and Radarr say of a deleted title.
func deletedMessage(title string, files bool) string {
	if files {
		return title + " and all files removed from library"
	}
	return title + " removed from library, files were not deleted"
}

func publishMovieDeleted(media *connect.Media, pool *pgxpool.Pool, files bool) {
	connect.Publish(pool, connect.Event{
		Trigger: connect.OnMovieDelete, Kind: connect.Movie, Media: media, DeletedFromDisk: files,
		Title: "Movie Deleted", Message: deletedMessage(media.Title, files),
	})
}

func publishSeriesDeleted(media *connect.Media, pool *pgxpool.Pool, files bool) {
	connect.Publish(pool, connect.Event{
		Trigger: connect.OnSeriesDelete, Kind: connect.Series, Media: media, DeletedFromDisk: files,
		Title: "Series Deleted", Message: deletedMessage(media.Title, files),
	})
}

// publishMovieFileDeleted reports one file gone, for an upgrade or not.
func publishMovieFileDeleted(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, file connect.File, upgrade bool) {
	reason := "manual"
	if upgrade {
		reason = "upgrade"
	}
	publishMovie(ctx, pool, movie, connect.Event{
		Trigger: connect.OnMovieFileDelete, ForUpgrade: upgrade, DeleteReason: reason, Files: []connect.File{file},
		Title: "Movie File Deleted", Message: connect.GrabMessage(connect.Media{Title: movie.Title, Year: movie.Year}, connect.Movie, nil, file.Quality),
	})
}

func publishEpisodeFileDeleted(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry, episodes []models.SeriesEpisode, file connect.File, upgrade bool) {
	reason := "manual"
	if upgrade {
		reason = "upgrade"
	}
	held := connectEpisodes(episodes)
	publishSeries(ctx, pool, series, connect.Event{
		Trigger: connect.OnEpisodeFileDelete, ForUpgrade: upgrade, DeleteReason: reason, Episodes: held, Files: []connect.File{file},
		Title: "Episode Deleted", Message: connect.EpisodeMessage(connect.Media{Title: series.Title, Type: series.SeriesType}, held, file.Quality),
	})
}

// deletedEpisodeFiles reports each of the files of a series which is no
// longer on disk, given the episodes as they were before deleting.
func (s *Server) deletedEpisodeFiles(ctx context.Context, series models.SeriesLibraryEntry, before []models.SeriesEpisode, gone func(path string) bool) {
	var paths []string
	held := map[string][]models.SeriesEpisode{}
	for _, e := range before {
		if e.Path == "" || !gone(e.Path) {
			continue
		}
		if held[e.Path] == nil {
			paths = append(paths, e.Path)
		}
		held[e.Path] = append(held[e.Path], e)
	}
	for _, path := range paths {
		first := held[path][0]
		publishEpisodeFileDeleted(ctx, s.DB, series, held[path], connectFile(seriesDir(series), path, first.Quality, first.Size), false)
	}
}

// publishMovieGrab and publishEpisodeGrab report a release sent to the
// download client.
func publishMovieGrab(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, release connect.Release, hash string) {
	publishMovie(ctx, pool, movie, connect.Event{
		Trigger: connect.OnGrab, Release: &release, DownloadClient: downloadClientName, DownloadID: hash,
		Title: "Movie Grabbed", Message: connect.GrabMessage(connect.Media{Title: movie.Title, Year: movie.Year}, connect.Movie, nil, release.Quality),
	})
}

func publishEpisodeGrab(ctx context.Context, pool *pgxpool.Pool, episode models.Episode, release connect.Release, hash string) {
	series, err := db.GetSeriesLibraryEntry(ctx, pool, episode.SeriesID)
	if err != nil {
		applog.Warnf("Connect", "reading series %d: %v", episode.SeriesID, err)
		return
	}
	held := []connect.Episode{{ID: episode.ID, Number: episode.EpisodeNumber, Season: episode.SeasonNumber, Title: episode.Title, AirDate: episode.AirDate}}
	publishSeries(ctx, pool, series, connect.Event{
		Trigger: connect.OnGrab, Episodes: held, Release: &release, DownloadClient: downloadClientName, DownloadID: hash,
		Title: "Episode Grabbed", Message: connect.EpisodeMessage(connect.Media{Title: series.Title, Type: series.SeriesType}, held, release.Quality),
	})
}

// importFailures are the downloads already reported as needing a person, as
// the import is retried until it works.
var importFailures sync.Map

// publishImportFailed reports a finished download which could not be
// imported, once.
func publishImportFailed(ctx context.Context, pool *pgxpool.Pool, hash, release string, media *connect.Media, kind string) {
	if _, told := importFailures.LoadOrStore(hash, true); told {
		return
	}
	connect.Publish(pool, connect.Event{
		Trigger: connect.OnManualInteractionRequired, Kind: kind, Media: media,
		Title: "Manual Interaction", Message: release, Release: &connect.Release{Title: release},
		DownloadClient: downloadClientName, DownloadID: hash,
	})
}

// importEvent is the event of one finished import.
func importEvent(media connect.Media, kind string, episodes []connect.Episode, quality string) connect.Event {
	title := "Movie Downloaded"
	if kind == connect.Series {
		title = "Episode Downloaded"
	}
	return connect.Event{
		Trigger: connect.OnDownload, Kind: kind, Episodes: episodes, DownloadClient: downloadClientName,
		Title: title, Message: connect.GrabMessage(media, kind, episodes, quality),
	}
}

// publishImportComplete reports a series download whose files are all in:
// the episodes whose file is not what it was before.
func publishImportComplete(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry, before []models.SeriesEpisode, sourcePath, quality, hash string) {
	all, err := db.ListSeriesEpisodes(ctx, pool, series.ID)
	if err != nil {
		applog.Warnf("Connect", "listing the episodes of %q: %v", series.Title, err)
		return
	}
	old := map[int]models.SeriesEpisode{}
	for _, e := range before {
		old[e.ID] = e
	}
	var imported []models.SeriesEpisode
	var files []connect.File
	seen := map[string]bool{}
	for _, e := range all {
		if was := old[e.ID]; e.Path == "" || was.Path == e.Path && was.Size == e.Size {
			continue
		}
		imported = append(imported, e)
		if !seen[e.Path] {
			seen[e.Path] = true
			files = append(files, connectFile(seriesDir(series), e.Path, e.Quality, e.Size))
		}
	}
	if len(imported) == 0 {
		return
	}
	held := connectEpisodes(imported)
	publishSeries(ctx, pool, series, connect.Event{
		Trigger: connect.OnImportComplete, Episodes: held, Files: files, SourcePath: sourcePath,
		DestinationDir: filepath.Dir(files[0].Path), DownloadClient: downloadClientName, DownloadID: hash,
		Title: "Import Complete", Message: connect.EpisodeMessage(connect.Media{Title: series.Title, Type: series.SeriesType}, held, quality),
	})
}

// PublishApplicationUpdate reports, once, that the app now runs a new build.
func PublishApplicationUpdate(ctx context.Context, pool *pgxpool.Pool, commit string) {
	if commit == "" || commit == "local" {
		return
	}
	var previous string
	err := pool.QueryRow(ctx, `SELECT commit FROM app_version`).Scan(&previous)
	if previous == commit {
		return
	}
	if _, saveErr := pool.Exec(ctx, `INSERT INTO app_version (commit) VALUES ($1)
		ON CONFLICT (id) DO UPDATE SET commit = excluded.commit`, commit); saveErr != nil {
		applog.Warnf("Connect", "recording the version: %v", saveErr)
		return
	}
	if err != nil {
		return // the first run is not an update
	}
	short := func(c string) string { return c[:min(len(c), 7)] }
	connect.Publish(pool, connect.Event{
		Trigger: connect.OnApplicationUpdate, Title: "Application Updated",
		Message:         "Castrarium updated from " + short(previous) + " to " + short(commit) + " at " + time.Now().Format(time.DateTime),
		PreviousVersion: short(previous), Version: short(commit),
	})
}
