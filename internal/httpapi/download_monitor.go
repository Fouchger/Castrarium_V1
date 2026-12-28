package httpapi

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pointTorrentAtImportedFile is #392's fix for qbittorrent otherwise only
// ever knowing about a finished download's *original* download-folder
// file: once internal/mediaimport has hardlinked/copied it into the
// library as destPath, this renames qbittorrent's own tracked file to
// match (RenameTorrentFile, while still at its current location) and
// moves its save path to the library folder (SetTorrentLocation), so it
// seeds from there -- see those two methods' own doc comments for why
// this is safe regardless of whether a hardlink or a cross-filesystem
// copy was used. Single-file torrents only, matching mediaimport's own
// assumption; a failure here is logged and otherwise ignored, since the
// import itself has already succeeded.
func pointTorrentAtImportedFile(ctx context.Context, client *qbittorrent.Client, hash, originalContentPath, destPath string) {
	oldName := filepath.Base(originalContentPath)
	newName := filepath.Base(destPath)
	if oldName != newName {
		if err := client.RenameTorrentFile(ctx, hash, oldName, newName); err != nil {
			applog.Warnf("Grabber", "pointTorrentAtImportedFile: renaming torrent file for %s: %v", hash, err)
			return
		}
	}
	if err := client.SetTorrentLocation(ctx, hash, filepath.Dir(destPath)); err != nil {
		applog.Warnf("Grabber", "pointTorrentAtImportedFile: setting torrent location for %s: %v", hash, err)
	}
}

// qbittorrent's own "finished" states — any state ending in "UP" means it's
// done downloading and is now seeding/queued-to-seed/paused-after-seeding.
// qBittorrent 5 renamed "pausedUP" to "stoppedUP" (keeping "pausedUP" as a
// deprecated alias in some builds); without it listed here too, a finished
// torrent on qBittorrent 5 is never recognized as complete and never
// imports (#289).
var completedTorrentStates = map[string]bool{
	"uploading":  true,
	"stalledUP":  true,
	"pausedUP":   true,
	"stoppedUP":  true,
	"queuedUP":   true,
	"forcedUP":   true,
	"checkingUP": true,
}

// CheckCompletedDownloads is this app's own, much smaller equivalent of
// Radarr's import pipeline: it notices a grabbed torrent has finished,
// hardlinks (or, across filesystems, copies) its file into the movie's root
// folder using a fixed naming convention (see internal/mediaimport — issue
// #260; the file no longer merely stays wherever qbittorrent's
// radarr-download category save path put it), asks the configured media
// server to rescan just that folder right away rather than waiting on its
// own periodic/manual scan (see refreshMediaServerPath — issue #264), marks the movie
// as having a file (quality guessed from the original release title),
// logs an "imported" History event, and recategorizes the torrent to
// radarr-complete so it drops out of the Activity > Queue view. A season
// pack's multi-file content_path is left alone -- see
// CheckCompletedEpisodeDownloads' own note on that limitation -- and the
// torrent is retried next run rather than marked imported. Registered as a
// scheduled job in cmd/server/main.go, where the Server struct (and its
// qbittorrent settings) don't exist yet, so this takes pool directly rather
// than being a Server method.
func CheckCompletedDownloads(ctx context.Context, pool *pgxpool.Pool) {
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return // qbittorrent not reachable right now; try again next run
	}
	torrents, err := client.ListTorrents(ctx, radarrDownloadCategory)
	if err != nil {
		applog.Warnf("Movies", "CheckCompletedDownloads: listing torrents: %v", err)
		return
	}

	for _, t := range torrents {
		if t.Progress < 1 || !completedTorrentStates[t.State] {
			continue
		}

		history, err := db.FindGrabbedHistoryByHash(ctx, pool, t.Hash)
		if err != nil || history.MovieID == 0 {
			continue // not a release this app grabbed (or already imported and recategorized)
		}

		movie, err := db.GetMovieLibraryEntry(ctx, pool, history.MovieID)
		if err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: looking up movie %d: %v", history.MovieID, err)
			continue
		}
		// Import into the movie's own folder, as Radarr does; it may have been
		// edited or found under another name.
		named := db.MovieNaming(ctx, pool, movie)
		folder := movie.FolderPath
		if folder == "" {
			folder = mediaimport.MovieFolder(movie.RootFolder, named)
		}
		var replaced []string
		var old []connect.File
		if records, err := db.ListMovieFiles(ctx, pool, movie.ID); err == nil {
			for _, f := range records {
				old = append(old, connectFile(folder, relativeVideoPath(folder, f), f.Quality, f.Size))
				replaced = append(replaced, relativeVideoPath(folder, f))
			}
		}
		file := importedFile(ctx, t.ContentPath, history.Quality, history.SourceTitle, movie.Title, naming.Current().StandardMovieFormat)
		destPath, err := mediaimport.MovieInto(t.ContentPath, folder, named, file)
		if err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: importing %q for movie %d: %v", t.ContentPath, history.MovieID, err)
			publishImportFailed(ctx, pool, t.Hash, history.SourceTitle, connectMovie(ctx, pool, movie), connect.Movie)
			continue // left in radarr-download, retried next run
		}
		if err := mediaimport.RemoveReplaced(destPath, replaced...); err != nil {
			applog.Warnf("Movies", "removing the replaced file of movie %d: %v", history.MovieID, err)
		}
		setMovieFileDate(ctx, pool, movie.ID, destPath)
		// Plex's partial-scan API rescans a directory, not a single file
		// (#289) -- RefreshPath's own doc comment already says "folder".
		movie.FolderPath = filepath.Dir(destPath)
		event := importEvent(connect.Media{Title: movie.Title, Year: movie.Year}, connect.Movie, nil, history.Quality)
		event.SourcePath, event.DownloadID, event.DeletedFiles, event.IsUpgrade = t.ContentPath, t.Hash, old, len(old) > 0
		event.Media, event.Release = connectMovie(ctx, pool, movie), &connect.Release{Title: history.SourceTitle, Quality: history.Quality, Indexer: history.IndexerName}
		refreshUnlessConnected(ctx, pool, "movie", filepath.Dir(destPath), event)
		pointTorrentAtImportedFile(ctx, client, t.Hash, t.ContentPath, destPath)
		if err := db.SetMovieFolderPath(ctx, pool, history.MovieID, filepath.Dir(destPath)); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: recording the folder of movie %d: %v", history.MovieID, err)
		}

		if err := db.MarkMovieImported(ctx, pool, history.MovieID, history.Quality); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: marking movie %d imported: %v", history.MovieID, err)
			continue
		}
		if err := recordImportedFile(ctx, pool, movie, destPath, history.Quality, history.SourceTitle, history.Data); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: recording the file of movie %d: %v", history.MovieID, err)
		}
		importFailures.Delete(t.Hash)
		for _, f := range old {
			publishMovieFileDeleted(ctx, pool, movie, f, true)
		}
		var size int64
		if info, err := os.Stat(destPath); err == nil {
			size = info.Size()
		}
		event.Files = []connect.File{connectFile(movie.FolderPath, destPath, history.Quality, size)}
		connect.Publish(pool, event)
		plexsync.CompleteAndNotify(ctx, pool, "movie", movie.TmdbID, false)
		data := history.Data
		data.DroppedPath, data.ImportedPath = t.ContentPath, destPath
		if info, err := os.Stat(destPath); err == nil {
			data.Size = info.Size()
		}
		if err := db.AddMovieHistory(ctx, pool, history.MovieID, models.DownloadEventImported, history.SourceTitle, history.Quality, t.Hash, history.IndexerName, data); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: recording import history: %v", err)
		}
		if err := client.SetTorrentCategory(ctx, t.Hash, radarrCompleteCategory); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: recategorizing torrent %s: %v", t.Hash, err)
		}
	}
}

// CheckCompletedEpisodeDownloads is CheckCompletedDownloads' episode-level
// counterpart (see issue #252): same noticing-a-finished-torrent,
// hardlink-import and media-server-refresh logic (internal/mediaimport,
// refreshMediaServerPath), against
// sonarr-download/sonarr-complete rather than radarr's pair, and
// MarkEpisodeImported rather than MarkMovieImported. A season-pack
// release grabbed by GrabEpisodeRelease only marks the one episode it was
// grabbed for as imported -- this phase doesn't extract individual files
// out of a multi-file torrent, so a season pack's directory content_path is
// left for a future pass (mediaimport.ErrMultiFileTorrent) rather than
// imported or marked.
func CheckCompletedEpisodeDownloads(ctx context.Context, pool *pgxpool.Pool) {
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return // qbittorrent not reachable right now; try again next run
	}
	torrents, err := client.ListTorrents(ctx, sonarrDownloadCategory)
	if err != nil {
		applog.Warnf("Series", "CheckCompletedEpisodeDownloads: listing torrents: %v", err)
		return
	}

	for _, t := range torrents {
		if t.Progress < 1 || !completedTorrentStates[t.State] {
			continue
		}

		history, err := db.FindGrabbedHistoryByHash(ctx, pool, t.Hash)
		if err != nil || history.EpisodeID == 0 {
			continue // not a release this app grabbed (or already imported and recategorized)
		}

		episode, err := db.GetEpisodeByID(ctx, pool, history.EpisodeID)
		if err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: looking up episode %d: %v", history.EpisodeID, err)
			continue
		}
		series, err := db.GetSeriesLibraryEntry(ctx, pool, episode.SeriesID)
		if err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: looking up series %d: %v", episode.SeriesID, err)
			continue
		}
		// A season pack is a folder: import each episode in it.
		s := &Server{DB: pool}
		before, err := db.ListSeriesEpisodes(ctx, pool, series.ID)
		if err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: listing the episodes of %d: %v", series.ID, err)
			continue
		}
		if handled, failed := s.importSeasonPack(ctx, series, t.ContentPath, history.Quality, history.SourceTitle); handled {
			if failed {
				publishImportFailed(ctx, pool, t.Hash, history.SourceTitle, connectSeries(ctx, pool, series), connect.Series)
				continue // left in sonarr-download, retried next run
			}
			importFailures.Delete(t.Hash)
			refreshUnlessConnected(ctx, pool, "tv", seriesDir(series), seriesImportRefresh(ctx, pool, series))
			publishImportComplete(ctx, pool, series, before, t.ContentPath, history.Quality, t.Hash)
			plexsync.CompleteAndNotify(ctx, pool, "tv", series.TmdbID, false)
			if err := db.AddEpisodeDownloadHistory(ctx, pool, history.EpisodeID, models.DownloadEventImported, history.SourceTitle, history.Quality, t.Hash, history.IndexerName); err != nil {
				applog.Warnf("Series", "CheckCompletedEpisodeDownloads: recording import history: %v", err)
			}
			if err := client.SetTorrentCategory(ctx, t.Hash, sonarrCompleteCategory); err != nil {
				applog.Warnf("Series", "CheckCompletedEpisodeDownloads: recategorizing torrent %s: %v", t.Hash, err)
			}
			continue
		}
		destPath, err := s.importEpisode(ctx, series, episode.ID, t.ContentPath, history.Quality, history.SourceTitle)
		if err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: importing %q for episode %d: %v", t.ContentPath, history.EpisodeID, err)
			publishImportFailed(ctx, pool, t.Hash, history.SourceTitle, connectSeries(ctx, pool, series), connect.Series)
			continue // left in sonarr-download, retried next run
		}
		// See CheckCompletedDownloads' own note: RefreshPath wants a
		// directory, not a single file (#289).
		importFailures.Delete(t.Hash)
		refreshUnlessConnected(ctx, pool, "tv", filepath.Dir(destPath), seriesImportRefresh(ctx, pool, series))
		publishImportComplete(ctx, pool, series, before, t.ContentPath, history.Quality, t.Hash)
		pointTorrentAtImportedFile(ctx, client, t.Hash, t.ContentPath, destPath)

		if err := db.MarkEpisodeImported(ctx, pool, history.EpisodeID, history.Quality); err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: marking episode %d imported: %v", history.EpisodeID, err)
			continue
		}
		plexsync.CompleteAndNotify(ctx, pool, "tv", series.TmdbID, false)
		if err := db.AddEpisodeDownloadHistory(ctx, pool, history.EpisodeID, models.DownloadEventImported, history.SourceTitle, history.Quality, t.Hash, history.IndexerName); err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: recording import history: %v", err)
		}
		if err := client.SetTorrentCategory(ctx, t.Hash, sonarrCompleteCategory); err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: recategorizing torrent %s: %v", t.Hash, err)
		}
	}
}
