// Command server is Castrarium's entrypoint: it connects to Postgres, runs
// migrations, and serves the API plus a reverse proxy to the Next.js
// frontend, all on a single port.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/hibiken/asynq"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/config"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/httpapi"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/nextjs"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/version"
)

// stopRetryingIfPermanent wraps a grab error asynq won't get anywhere
// retrying on its own schedule — the movie/episode is already mid-download
// (ErrDuplicateGrab) or the VPN tunnel is down (ErrVPNTunnelDown) — in
// asynq.SkipRetry, so the task is archived instead of retried with
// asynq's own backoff; the next hourly auto-search pass (or a manual
// "Search" click) naturally retries it anyway once the real condition
// changes (#289: previously, neither error was distinguished from a
// transient one, so a down VPN alone could pile up many slow, pointless
// retries of the same task).
func stopRetryingIfPermanent(err error) error {
	if errors.Is(err, httpapi.ErrDuplicateGrab) || errors.Is(err, httpapi.ErrVPNTunnelDown) {
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	return err
}

// plexScanJobID is the Jobs table's one registered scheduled job for now
// (see internal/jobs) — a periodic re-run of the same library scan the
// Plex settings page can already trigger manually.
// The checks behind Connect's Health Issue trigger (#543).
const healthCheckJobID = "health-check"
const healthCheckInterval = 15 * time.Minute

const plexScanJobID = "plex-library-scan"

// plexScanInterval is fixed for now; Settings > Jobs & Cache doesn't yet
// offer changing it (see internal/jobs.Job — no persisted schedule
// override exists), only triggering an immediate Run Now.
const plexScanInterval = 6 * time.Hour

// downloadMonitorJobID periodically checks qbittorrent for grabbed torrents
// that have finished, marking the matching library movie as having a file
// (see internal/httpapi.CheckCompletedDownloads).
// movieDiskScanJobID and collectionSyncJobID are Radarr's daily movie disk
// scan and collection refresh.
const movieDiskScanJobID = "movie-disk-scan"
const movieDiskScanInterval = 24 * time.Hour
const collectionSyncJobID = "movie-collection-sync"
const collectionSyncInterval = 24 * time.Hour

const downloadMonitorJobID = "download-monitor"
const downloadMonitorInterval = 2 * time.Minute

// episodeDownloadMonitorJobID is downloadMonitorJobID's episode-level
// counterpart (see issue #252 and internal/httpapi.CheckCompletedEpisodeDownloads).
const episodeDownloadMonitorJobID = "episode-download-monitor"
const episodeDownloadMonitorInterval = 2 * time.Minute

// movieAutoSearchJobID periodically enqueues a #246 search+grab task (see
// internal/autosearch) for every monitored movie still missing a file, and
// every movie that has a file below its quality profile's cutoff (#263) —
// the automatic counterpart to the Wanted page's manual "Search" button,
// which enqueues the same task on demand for either list. Fixed for now,
// same as the other jobs above; no persisted schedule override exists yet.
const movieAutoSearchJobID = "movie-auto-search"
const movieAutoSearchInterval = 1 * time.Hour

// seriesAutoSearchJobID is movieAutoSearchJobID's episode-level counterpart
// (see issue #252), enqueueing a search+grab task per monitored episode
// still missing a file or below its cutoff (#263).
const seriesAutoSearchJobID = "series-auto-search"
const seriesAutoSearchInterval = 1 * time.Hour

// seriesRefreshJobID picks up episodes announced after a series was added.
const seriesRefreshJobID = "series-refresh"
const seriesRefreshInterval = 12 * time.Hour

// movieRefreshJobID re-reads release dates and ratings, Radarr's Refresh Movie.
const movieRefreshJobID = "movie-refresh"
const movieRefreshInterval = 24 * time.Hour

func main() {
	cfg := config.Load()
	ctx := context.Background()

	if err := applog.Init(httpapi.LogFilePath()); err != nil {
		// Not fatal: Settings > Logs just won't have history to show, but
		// the app itself still runs and still logs to stdout.
		applog.Warnf("Server", "applog: %v", err)
	}

	pool, err := db.Connect(ctx, cfg.PostgresDSN())
	if err != nil {
		applog.Fatalf("Database", "connection failed: %v", err)
	}
	defer pool.Close()

	backups := backup.New(pool)
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		if err := restore(ctx, pool, backups, os.Args[2:]); err != nil {
			applog.Fatalf("Backup", "restore failed: %v", err)
		}
		applog.Infof("Backup", "restored; start the app again")
		return
	}
	if err := backupBeforeUpdate(ctx, pool, backups); err != nil {
		applog.Fatalf("Database", "not migrating: %v", err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		applog.Fatalf("Database", "migration failed: %v", err)
	}
	if err := db.LoadMediaManagement(ctx, pool); err != nil {
		applog.Warnf("Settings", "loading media management settings: %v", err)
	}

	if err := db.BootstrapDiscoverSliders(ctx, pool); err != nil {
		applog.Fatalf("Database", "discover slider bootstrap failed: %v", err)
	}

	// Regenerate docker-compose.override.yml from external_mount's current
	// rows so it's always correct even if the file itself was lost (e.g. a
	// fresh container filesystem) — this alone doesn't recreate any
	// container; whatever's already running keeps running with whichever
	// mounts it was last created with until the next explicit change or
	// restart.
	if mounts, err := db.ListExternalMounts(ctx, pool); err != nil {
		applog.Warnf("External Folders", "listing mappings: %v", err)
	} else {
		ctlMounts := make([]dockerctl.Mount, len(mounts))
		for i, m := range mounts {
			ctlMounts[i] = dockerctl.Mount{
				Name:             m.Name,
				HostPath:         m.HostPath,
				MountApp:         m.MountApp,
				MountQbittorrent: m.MountQbittorrent,
			}
		}
		if err := dockerctl.WriteMountsOverride(ctlMounts); err != nil {
			applog.Warnf("External Folders", "regenerating docker-compose.override.yml: %v", err)
		}
	}

	// Re-authenticate with Docker Hub on every startup: the docker CLI's own
	// credential store lives in this container's filesystem, which isn't
	// persisted across an image rebuild, so a saved login (see
	// internal/downloaders.DockerHubSettings) would otherwise silently stop
	// applying to image pulls after the next redeploy.
	go func() {
		creds, err := downloaders.GetDockerHubSettings()
		if err != nil || creds.Username == "" || creds.Password == "" {
			return
		}
		if err := dockerctl.Login(ctx, creds.Username, creds.Password); err != nil {
			applog.Warnf("Docker Hub", "auto-login failed: %v", err)
		} else {
			applog.Infof("Docker Hub", "auto-login succeeded for %s", creds.Username)
		}
	}()

	// Redis-backed fan-out queue (#244), and #246's automatic movie
	// search+grab registered against it: created and wired before
	// jobs.StartAll below, since the periodic auto-search scan enqueues
	// onto this same Queue.
	queue := jobqueue.New(cfg.RedisAddr)
	defer queue.Close()
	queue.RegisterSmokeTestHandler()
	autosearch.RegisterHandler(queue, autosearch.MovieSearcher{
		Pool: pool, Search: httpapi.SearchMovieIndexer(pool), Queued: httpapi.QueuedMovieGrab(pool),
		Grab: func(ctx context.Context, movieID int, grab models.ReleaseGrab) error {
			return stopRetryingIfPermanent(httpapi.GrabMovieRelease(ctx, pool, movieID, grab))
		},
	})
	// Episode searches. SearchFunc has no pool param of its own (autosearch.go's own doc
	// comment: this file stays free of an internal/httpapi import), so
	// indexer-proxy resolution (#349/#211) is threaded through by closing
	// over pool here instead.
	searchIndexer := func(ctx context.Context, ix db.Indexer, query string, categories []int) ([]indexers.Release, error) {
		return httpapi.SearchIndexer(ctx, pool, ix, query, categories, indexers.SearchParams{})
	}
	autosearch.RegisterEpisodeHandler(queue, pool, searchIndexer, func(ctx context.Context, episodeID int, downloadURL, title, indexerName string) error {
		return stopRetryingIfPermanent(httpapi.GrabEpisodeRelease(ctx, pool, episodeID, downloadURL, title, indexerName))
	})
	if err := queue.Start(ctx); err != nil {
		applog.Fatalf("JobQueue", "starting worker: %v", err)
	}
	if err := jobqueue.RunSmokeTest(queue); err != nil {
		applog.Warnf("JobQueue", "smoke test enqueue failed: %v", err)
	}

	jobs.Register(plexScanJobID, "Plex Library Scan", plexScanInterval, func(ctx context.Context) {
		owner, err := db.GetUserByID(ctx, pool, 1)
		if err != nil || owner.PlexToken == "" {
			return
		}
		settings, err := settingsapi.Get(ctx, pool)
		if err != nil || len(settings.Plex.Libraries) == 0 {
			return
		}
		if err := plexsync.Start(pool, owner.PlexToken, settings.Plex); err != nil {
			return
		}
		for plexsync.Get().Running {
			time.Sleep(2 * time.Second)
		}
	})
	jobs.Register(downloadMonitorJobID, "Download Monitor", downloadMonitorInterval, func(ctx context.Context) {
		httpapi.CheckCompletedDownloads(ctx, pool)
	})
	httpapi.PublishApplicationUpdate(ctx, pool, version.CommitSHA)
	jobs.Register(healthCheckJobID, "Health Check", healthCheckInterval, func(ctx context.Context) {
		httpapi.CheckHealth(ctx, pool)
	})
	jobs.Register(episodeDownloadMonitorJobID, "Episode Download Monitor", episodeDownloadMonitorInterval, func(ctx context.Context) {
		httpapi.CheckCompletedEpisodeDownloads(ctx, pool)
	})
	jobs.Register(movieDiskScanJobID, "Movie Disk Scan", movieDiskScanInterval, func(ctx context.Context) {
		if _, err := httpapi.ScanMovieDisk(ctx, pool); err != nil {
			applog.Warnf("DiskScan", "scheduled scan: %v", err)
		}
	})
	jobs.Register(collectionSyncJobID, "Refresh Collections", collectionSyncInterval, func(ctx context.Context) {
		httpapi.SyncMonitoredCollections(ctx, pool)
	})
	jobs.Register(movieRefreshJobID, "Refresh Movies", movieRefreshInterval, func(ctx context.Context) {
		httpapi.RefreshMovies(ctx, pool, false)
	})
	jobs.Register(movieAutoSearchJobID, "Movie Auto Search", movieAutoSearchInterval, func(ctx context.Context) {
		movies, err := db.ListMissingMovies(ctx, pool)
		if err != nil {
			applog.Warnf("AutoSearch", "listing missing movies: %v", err)
			return
		}
		unmet, err := db.ListCutoffUnmetMovies(ctx, pool)
		if err != nil {
			applog.Warnf("AutoSearch", "listing cutoff-unmet movies: %v", err)
		} else {
			movies = append(movies, unmet...)
		}
		for _, m := range movies {
			if err := autosearch.EnqueueMovie(queue, m.ID); err != nil {
				applog.Warnf("AutoSearch", "enqueueing %q: %v", m.Title, err)
			}
		}
	})
	jobs.Register(seriesAutoSearchJobID, "Series Auto Search", seriesAutoSearchInterval, func(ctx context.Context) {
		episodes, err := db.ListMissingEpisodes(ctx, pool)
		if err != nil {
			applog.Warnf("AutoSearch", "listing missing episodes: %v", err)
			return
		}
		unmet, err := db.ListCutoffUnmetEpisodes(ctx, pool)
		if err != nil {
			applog.Warnf("AutoSearch", "listing cutoff-unmet episodes: %v", err)
		} else {
			episodes = append(episodes, unmet...)
		}
		for _, e := range episodes {
			if err := autosearch.EnqueueEpisode(queue, e.ID); err != nil {
				applog.Warnf("AutoSearch", "enqueueing %s S%02dE%02d: %v", e.SeriesTitle, e.SeasonNumber, e.EpisodeNumber, err)
			}
		}
	})
	jobs.Register("recycle-bin-cleanup", "Clean Up Recycle Bin", 24*time.Hour, func(ctx context.Context) {
		httpapi.CleanRecycleBin(ctx, pool)
	})
	jobs.Register(seriesRefreshJobID, "Series Refresh", seriesRefreshInterval, func(ctx context.Context) {
		httpapi.RefreshMonitoredSeries(ctx, pool)
	})
	runBackup := func(ctx context.Context) {
		if err := backups.RunScheduled(ctx); err != nil {
			applog.Errorf("Backup", "scheduled backup: %v", err)
		}
	}
	jobs.Register("backup", "Backup", time.Hour, runBackup)
	go runBackup(ctx)
	jobs.StartAll(ctx)
	go httpapi.RefreshUnrefreshedSeries(ctx, pool)
	go httpapi.RefreshMovies(ctx, pool, true)

	const nextPort = "3000"
	nextURL := cfg.NextDevURL
	if nextURL == "" {
		// In the production image, the Next.js standalone build sits next to
		// this binary at /app/web; spawn it as a child process on nextPort.
		if cmd, err := nextjs.Start("/app/web", nextPort); err != nil {
			applog.Fatalf("Next.js", "failed to start frontend: %v", err)
		} else if cmd != nil {
			defer cmd.Process.Kill()
		}
		nextURL = "http://127.0.0.1:" + nextPort
	}
	parsedNextURL, err := url.Parse(nextURL)
	if err != nil {
		applog.Fatalf("Server", "invalid frontend URL %q: %v", nextURL, err)
	}

	// Whoever claims an unclaimed install has to be able to read its log (#586).
	if count, err := db.CountUsers(ctx, pool); err == nil && count == 0 {
		applog.Infof("Setup", "setup token: %s", httpapi.SetupToken())
	}

	handler := httpapi.New(pool, os.Getenv("API_KEY"), cfg.OMDbAPIKey, parsedNextURL, queue)

	applog.Infof("Server", "Castrarium listening on :%s (frontend at %s)", cfg.Port, parsedNextURL)
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		// Generous: image pulls and library imports answer on the request.
		WriteTimeout: 30 * time.Minute,
		IdleTimeout:  2 * time.Minute,
	}
	if err := server.ListenAndServe(); err != nil {
		applog.Fatalf("Server", "server stopped: %v", err)
	}
}
