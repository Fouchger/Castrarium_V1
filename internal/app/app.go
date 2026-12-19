// Package app wires config, the database, the cache, and the HTTP server together. Called from
// cmd/castrarium; no business logic lives here.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/blocklist"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/config"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/discover"
	"github.com/Fouchger/Castrarium/internal/firstrun"
	"github.com/Fouchger/Castrarium/internal/issues"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/Fouchger/Castrarium/internal/media"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
	"github.com/Fouchger/Castrarium/internal/mediasync"
	"github.com/Fouchger/Castrarium/internal/metadata"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/ratings"
	"github.com/Fouchger/Castrarium/internal/requests"
	"github.com/Fouchger/Castrarium/internal/server"
	"github.com/Fouchger/Castrarium/internal/watchhistory"
	"github.com/Fouchger/Castrarium/internal/watchlist"
	"github.com/Fouchger/Castrarium/internal/watchlistsync"
	"github.com/Fouchger/Castrarium/internal/webui"
)

// App holds every long-lived dependency Castrarium needs, so Close can release them cleanly.
type App struct {
	Config    config.Config
	DB        *pgxpool.Pool
	Redis     *redis.Client
	Server    *http.Server
	Scheduler *jobs.Scheduler
	logger    *slog.Logger
}

// New loads config, connects to Postgres and Redis, runs migrations, and builds the HTTP server.
// It does not start listening — call Server.ListenAndServe (or app.ListenAndServe) for that.
func New(ctx context.Context, logger *slog.Logger, version string) (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connecting to postgres: %w", err)
	}

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		pool.Close()
		return nil, fmt.Errorf("running migrations: %w", err)
	}

	redisClient, err := cache.Connect(ctx, cfg.RedisAddr, cfg.RedisDB)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("connecting to redis: %w", err)
	}

	// Mirrors every log record from here on into Redis (#133's Logs settings tab), in addition
	// to stdout -- reassigning logger means every dependency built below (and App.logger itself)
	// picks this up automatically. Bootstrap logging before this point (config/Postgres/Redis
	// connection) can't flow through it -- the Logs tab itself needs Redis to already be up.
	logStore := cache.NewLogStore(redisClient, 1000)
	logger = slog.New(cache.NewLogHandler(logger.Handler(), logStore))

	emailSender := newEmailSender(cfg, logger)

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, cache.DefaultSessionTTL)
	loginLimiter := cache.NewLoginRateLimiter(redisClient)
	// Constructed here (not down with the other /settings/general wiring below) so authService
	// can read the configured default-permissions setting (#125's Users settings tab) for
	// admin-created/imported accounts.
	generalSettings := db.NewGeneralSettingsRepository(pool)
	authService := auth.NewService(users, sessions,
		auth.WithEmailSender(emailSender),
		auth.WithAppURL(cfg.AppURL),
		auth.WithLoginRateLimiter(loginLimiter),
		auth.WithGeneralSettings(generalSettings),
	)
	authHandler := &api.AuthHandler{
		Auth: authService,
		// #307: mirrors newEmailSender's own condition below -- true only when SMTP and the
		// app's own public URL are both set, i.e. password-reset emails can actually be sent
		// and the link inside them actually resolves.
		EmailConfigured: cfg.SMTPHost != "" && cfg.AppURL != "",
		PlexLogin: auth.PlexLoginConfig{
			MachineID: cfg.PlexMachineID,
			// AutoCreateAccounts here is only the error-path fallback LoginJellyfin's own doc
			// comment describes -- #152 moved the real, live value to GeneralSettings.NewSSOLogin,
			// read fresh on every call in internal/api/auth.go/jellyfin.go.
			DefaultPermissions: cfg.DefaultSSOPermissions,
		},
		JellyfinServer: auth.JellyfinServerConfig{
			Hostname: cfg.JellyfinHostname,
			Port:     cfg.JellyfinPort,
			URLBase:  cfg.JellyfinURLBase,
			UseSSL:   cfg.JellyfinUseSSL,
			IsEmby:   cfg.JellyfinIsEmby,
		},
		JellyfinLogin: auth.JellyfinLoginConfig{
			DefaultPermissions: cfg.DefaultSSOPermissions,
		},
		Settings: generalSettings,
	}

	tmdbClient := metadata.NewTMDBClient(cfg.TMDBAPIKey)
	searchHandler := &api.SearchHandler{TMDB: tmdbClient}

	userHandler := &api.UserHandler{
		Auth:           authService,
		PlexLogin:      authHandler.PlexLogin,
		JellyfinServer: authHandler.JellyfinServer,
	}

	mux := http.NewServeMux()
	health := &api.HealthChecker{DB: pool, Redis: redisClient}
	mux.Handle("GET /healthz", health)
	mux.HandleFunc("GET /search", api.RequireAuth(authService, searchHandler.Search))

	// Shared by the discover wiring below (#123's Recently Added) and the Plex settings tab
	// (#125) -- one client per configured server, not reconstructed per use.
	var plexServerClient *auth.PlexServerClient
	if cfg.PlexServerHostname != "" && cfg.PlexServerToken != "" {
		plexServerBaseURL := mediaservers.ServerConfig{Hostname: cfg.PlexServerHostname, Port: cfg.PlexServerPort, UseSSL: cfg.PlexServerUseSSL}.BaseURL()
		plexServerClient = auth.NewPlexServerClient(plexServerBaseURL, cfg.PlexServerToken)
	}
	discoverOpts := []discover.Option{discover.WithGeneralSettings(generalSettings)}
	if plexServerClient != nil {
		discoverOpts = append(discoverOpts, discover.WithPlexServerClient(plexServerClient))
	}
	discoverService := discover.NewService(tmdbClient, db.NewMediaRepository(pool), discoverOpts...)
	discoverHandler := &api.DiscoverHandler{Discover: discoverService}
	// Public and unauthenticated (#310) -- the login page's backdrop fader needs this before any
	// session exists, same posture as /auth/setup-status below.
	mux.HandleFunc("GET /backdrops", discoverHandler.Backdrops)
	mux.HandleFunc("GET /discover/movies", api.RequireAuth(authService, discoverHandler.Movies))
	mux.HandleFunc("GET /discover/tv", api.RequireAuth(authService, discoverHandler.TV))
	mux.HandleFunc("GET /discover/trending", api.RequireAuth(authService, discoverHandler.Trending))
	mux.HandleFunc("GET /discover/movies/upcoming", api.RequireAuth(authService, discoverHandler.UpcomingMovies))
	mux.HandleFunc("GET /discover/tv/upcoming", api.RequireAuth(authService, discoverHandler.UpcomingTV))
	mux.HandleFunc("GET /discover/genres/movie", api.RequireAuth(authService, discoverHandler.MovieGenres))
	mux.HandleFunc("GET /discover/genres/tv", api.RequireAuth(authService, discoverHandler.TVGenres))
	mux.HandleFunc("GET /discover/recently-added", api.RequireAuth(authService, api.RequirePermission(discoverHandler.RecentlyAdded, auth.PermissionRecentView)))

	mediaDetailService := media.NewService(tmdbClient, db.NewMediaRepository(pool), db.NewRequestRepository(pool), generalSettings,
		media.WithRatings(ratings.NewService(cfg.OMDBAPIKey)),
		media.WithPlexDeepLink(plexServerClient, cfg.PlexMachineID))
	mediaDetailHandler := &api.MediaDetailHandler{Service: mediaDetailService}
	mux.HandleFunc("GET /movie/{id}", api.RequireAuth(authService, mediaDetailHandler.Movie))
	mux.HandleFunc("GET /tv/{id}", api.RequireAuth(authService, mediaDetailHandler.TV))
	mux.HandleFunc("GET /media/status", api.RequireAuth(authService, mediaDetailHandler.Status))
	mux.HandleFunc("GET /media/{id}", api.RequireAuth(authService, mediaDetailHandler.Media))

	issueService := issues.NewService(db.NewIssueRepository(pool), db.NewMediaRepository(pool), users, tmdbClient)
	issueHandler := &api.IssueHandler{Issues: issueService}
	mux.HandleFunc("POST /issue", api.RequireAuth(authService, issueHandler.Create))
	mux.HandleFunc("GET /issue", api.RequireAuth(authService, issueHandler.List))
	mux.HandleFunc("GET /issue/{id}", api.RequireAuth(authService, issueHandler.Get))
	mux.HandleFunc("PUT /issue/{id}/resolve", api.RequireAuth(authService, issueHandler.Resolve))
	mux.HandleFunc("PUT /issue/{id}/reopen", api.RequireAuth(authService, issueHandler.Reopen))
	mux.HandleFunc("POST /issue/{id}/comment", api.RequireAuth(authService, issueHandler.AddComment))
	mux.HandleFunc("GET /issue/{id}/comment", api.RequireAuth(authService, issueHandler.ListComments))
	mux.HandleFunc("PUT /issuecomment/{id}", api.RequireAuth(authService, issueHandler.EditComment))
	mux.HandleFunc("DELETE /issuecomment/{id}", api.RequireAuth(authService, issueHandler.DeleteComment))

	watchlistService := watchlist.NewService(db.NewMediaRepository(pool))
	watchlistHandler := &api.WatchlistHandler{Watchlist: watchlistService, Auth: authService}
	mux.HandleFunc("GET /watchlist", api.RequireAuth(authService, watchlistHandler.Get))

	mux.HandleFunc("POST /auth/local", authHandler.Login)
	mux.HandleFunc("POST /auth/register", authHandler.Register)
	mux.HandleFunc("GET /auth/setup-status", authHandler.SetupStatus)
	mux.HandleFunc("POST /auth/plex", authHandler.LoginPlex)
	mux.HandleFunc("POST /auth/jellyfin", authHandler.LoginJellyfin)
	mux.HandleFunc("POST /auth/jellyfin/quickconnect/initiate", authHandler.QuickConnectInitiate)
	mux.HandleFunc("GET /auth/jellyfin/quickconnect/check", authHandler.QuickConnectCheck)
	mux.HandleFunc("POST /auth/jellyfin/quickconnect/authenticate", authHandler.QuickConnectAuthenticate)
	mux.HandleFunc("GET /auth/me", api.RequireAuth(authService, authHandler.Me))
	mux.HandleFunc("POST /auth/logout", authHandler.Logout)
	mux.HandleFunc("POST /auth/reset-password", authHandler.RequestPasswordReset)
	mux.HandleFunc("POST /auth/reset-password/{token}", authHandler.CompletePasswordReset)

	manageUsers := func(next http.HandlerFunc) http.HandlerFunc {
		return api.RequireAuth(authService, api.RequirePermission(next, auth.PermissionManageUsers))
	}
	mux.HandleFunc("GET /user", manageUsers(userHandler.List))
	mux.HandleFunc("POST /user", manageUsers(userHandler.Create))
	mux.HandleFunc("PUT /user", manageUsers(userHandler.UpdateBulk))
	mux.HandleFunc("PUT /user/{id}", manageUsers(userHandler.Update))
	mux.HandleFunc("DELETE /user/{id}", manageUsers(userHandler.Delete))
	mux.HandleFunc("POST /user/import-from-plex", manageUsers(userHandler.ImportFromPlex))
	mux.HandleFunc("POST /user/import-from-jellyfin", manageUsers(userHandler.ImportFromJellyfin))
	mux.HandleFunc("GET /user/{id}/watchlist", api.RequireAuth(authService, api.RequirePermission(watchlistHandler.GetForUser, auth.PermissionManageUsers, auth.PermissionWatchlistView)))

	mediaServers := db.NewMediaServerRepository(pool)
	mediaServerHandler := &api.MediaServerHandler{Servers: mediaServers}
	manageSettings := func(next http.HandlerFunc) http.HandlerFunc {
		return api.RequireAuth(authService, api.RequirePermission(next, auth.PermissionManageSettings))
	}
	mux.HandleFunc("GET /settings/radarr", manageSettings(mediaServerHandler.ListRadarrServers))
	mux.HandleFunc("POST /settings/radarr", manageSettings(mediaServerHandler.CreateRadarrServer))
	mux.HandleFunc("DELETE /settings/radarr/{id}", manageSettings(mediaServerHandler.DeleteRadarrServer))
	mux.HandleFunc("POST /settings/radarr/test", manageSettings(mediaServerHandler.TestRadarrConnection))
	mux.HandleFunc("GET /settings/sonarr", manageSettings(mediaServerHandler.ListSonarrServers))
	mux.HandleFunc("POST /settings/sonarr", manageSettings(mediaServerHandler.CreateSonarrServer))
	mux.HandleFunc("DELETE /settings/sonarr/{id}", manageSettings(mediaServerHandler.DeleteSonarrServer))
	mux.HandleFunc("POST /settings/sonarr/test", manageSettings(mediaServerHandler.TestSonarrConnection))

	generalSettingsHandler := &api.GeneralSettingsHandler{Settings: generalSettings}
	mux.HandleFunc("GET /settings/general", manageSettings(generalSettingsHandler.Get))
	mux.HandleFunc("PUT /settings/general", manageSettings(generalSettingsHandler.Update))

	// #143: the handful of GeneralSettings fields every signed-in user needs (not just an
	// admin) -- deliberately RequireAuth only, no PermissionManageSettings requirement.
	publicConfigHandler := &api.PublicConfigHandler{Settings: generalSettings}
	mux.HandleFunc("GET /config", api.RequireAuth(authService, publicConfigHandler.Get))

	notificationAgents := db.NewNotificationAgentRepository(pool)
	notificationManager := notifications.NewManager(notificationAgents, logger)
	notificationAgentHandler := &api.NotificationAgentHandler{Agents: notificationAgents, Notifier: notificationManager}
	mux.HandleFunc("GET /settings/notifications/{type}", manageSettings(notificationAgentHandler.Get))
	mux.HandleFunc("PUT /settings/notifications/{type}", manageSettings(notificationAgentHandler.Update))
	mux.HandleFunc("POST /settings/notifications/{type}/test", manageSettings(notificationAgentHandler.Test))

	aboutHandler := &api.AboutHandler{Version: version, Media: db.NewMediaRepository(pool), Reqs: db.NewRequestRepository(pool)}
	mux.HandleFunc("GET /settings/about", manageSettings(aboutHandler.Get))

	statusHandler := &api.StatusHandler{Version: version, Settings: generalSettings}
	mux.HandleFunc("GET /settings/status", manageSettings(statusHandler.Get))

	metadataProvidersHandler := &api.MetadataProvidersHandler{TMDBConfigured: cfg.TMDBAPIKey != ""}
	mux.HandleFunc("GET /settings/metadata-providers", manageSettings(metadataProvidersHandler.Get))

	// #201: first-run wizard. Each step's Completed check reuses an existing read path rather
	// than tracking its own state -- it's always accurate even if the underlying config changed
	// outside the wizard (e.g. an admin adds a Radarr server from the Services tab directly).
	//
	// Deliberately NOT registering a "metadata provider" step, despite that issue's own first
	// draft asking for one -- checked deploy/docker/install.sh and docker-compose.yml directly:
	// install.sh's guided setup makes a TMDB key mandatory (a required whiptail prompt, no way
	// to finish setup without one), and the compose file's own
	// `${CASTRARIUM_TMDB_API_KEY:?set CASTRARIUM_TMDB_API_KEY in .env}` makes the container
	// refuse to even start without it. In the one real deployment path this app has, cfg.
	// TMDBAPIKey is never empty by the time anyone reaches a login screen -- a first-run step
	// checking it could structurally never show as incomplete, pure dead weight repeating what
	// install.sh already enforces. Media Server Connection is the one step genuinely left to the
	// in-app wizard, since neither install.sh nor the compose file configures Radarr/Sonarr at
	// all.
	firstRunSteps := firstrun.NewRegistry()
	firstRunSteps.Register(firstrun.Step{
		ID:          "media-server",
		Title:       "Media Server Connection",
		Description: "Connect at least one Radarr or Sonarr instance so approved requests can actually be fulfilled.",
		Completed: func(ctx context.Context) (bool, error) {
			radarrs, err := mediaServers.ListRadarrServers(ctx)
			if err != nil {
				return false, err
			}
			if len(radarrs) > 0 {
				return true, nil
			}
			sonarrs, err := mediaServers.ListSonarrServers(ctx)
			if err != nil {
				return false, err
			}
			return len(sonarrs) > 0, nil
		},
	})
	firstRunHandler := &api.FirstRunHandler{Steps: firstRunSteps, Settings: generalSettings}
	mux.HandleFunc("GET /firstrun/status", api.RequireAuth(authService, firstRunHandler.Status))
	mux.HandleFunc("POST /firstrun/complete", manageSettings(firstRunHandler.Complete))

	plexSettingsHandler := &api.PlexSettingsHandler{Client: plexServerClient}
	mux.HandleFunc("GET /settings/plex", manageSettings(plexSettingsHandler.Get))

	tautulliSettings := db.NewTautulliSettingsRepository(pool)
	tautulliSettingsHandler := &api.TautulliSettingsHandler{Settings: tautulliSettings}
	mux.HandleFunc("GET /settings/tautulli", manageSettings(tautulliSettingsHandler.Get))
	mux.HandleFunc("PUT /settings/tautulli", manageSettings(tautulliSettingsHandler.Update))
	mux.HandleFunc("POST /settings/tautulli/test", manageSettings(tautulliSettingsHandler.Test))

	networkSettingsHandler := &api.NetworkSettingsHandler{HTTPAddr: cfg.HTTPAddr, AppURL: cfg.AppURL}
	mux.HandleFunc("GET /settings/network", manageSettings(networkSettingsHandler.Get))

	jobScheduler := jobs.NewScheduler(db.NewScheduledJobRepository(pool), logger)

	// #199: Settings -> Backup's scheduled job -- #133's first real registered job (previously
	// none existed; see that issue's own tracking note). Default weekly (matches the 7-day
	// interval confirmed as the Servarr-family default); an admin adjusts cadence via this same
	// Jobs tab's existing Reschedule action rather than a second, General-tab-only interval
	// setting -- see migration 0013's own comment for why that'd be two controls for one thing.
	// Register before Start: the scheduler doesn't support registering after.
	backupService := &backup.Service{Dir: cfg.BackupDir, DatabaseURL: cfg.DatabaseURL, Version: version}
	if err := jobScheduler.Register(ctx, jobs.Job{
		ID:              "config-backup",
		Name:            "Scheduled Backup",
		DefaultSchedule: "0 3 * * 0",
		Run: func(ctx context.Context) error {
			if _, err := backupService.Create(ctx); err != nil {
				return fmt.Errorf("scheduled backup: %w", err)
			}
			settings, err := generalSettings.GetGeneralSettings(ctx)
			if err != nil {
				return fmt.Errorf("loading backup retention setting: %w", err)
			}
			cutoff := time.Now().AddDate(0, 0, -settings.BackupRetentionDays)
			if err := backupService.DeleteOlderThan(cutoff); err != nil {
				return fmt.Errorf("backup retention cleanup: %w", err)
			}
			return nil
		},
	}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("registering backup job: %w", err)
	}

	jobsSettingsHandler := &api.JobsSettingsHandler{Scheduler: jobScheduler}
	mux.HandleFunc("GET /settings/jobs", manageSettings(jobsSettingsHandler.List))
	mux.HandleFunc("POST /settings/jobs/{id}/run", manageSettings(jobsSettingsHandler.Run))
	mux.HandleFunc("POST /settings/jobs/{id}/cancel", manageSettings(jobsSettingsHandler.Cancel))
	mux.HandleFunc("POST /settings/jobs/{id}/schedule", manageSettings(jobsSettingsHandler.Reschedule))

	logsSettingsHandler := &api.LogsSettingsHandler{Logs: logStore}
	mux.HandleFunc("GET /settings/logs", manageSettings(logsSettingsHandler.Get))

	cacheSettingsHandler := &api.CacheSettingsHandler{Redis: redisClient}
	mux.HandleFunc("GET /settings/cache", manageSettings(cacheSettingsHandler.Get))
	mux.HandleFunc("POST /settings/cache/{id}/flush", manageSettings(cacheSettingsHandler.Flush))

	backupHandler := &api.BackupHandler{Backups: backupService, Pool: pool}
	mux.HandleFunc("GET /settings/backup", manageSettings(backupHandler.List))
	mux.HandleFunc("POST /settings/backup", manageSettings(backupHandler.Create))
	mux.HandleFunc("GET /settings/backup/{filename}/download", manageSettings(backupHandler.Download))
	mux.HandleFunc("DELETE /settings/backup/{filename}", manageSettings(backupHandler.Delete))
	mux.HandleFunc("POST /settings/backup/{filename}/restore", manageSettings(backupHandler.Restore))
	mux.HandleFunc("POST /settings/backup/upload", manageSettings(backupHandler.RestoreUpload))

	mediaRepo := db.NewMediaRepository(pool)

	watchHistoryService := watchhistory.NewService(tautulliSettings, plexServerClient, mediaRepo)
	watchHistoryHandler := &api.WatchHistoryHandler{WatchHistory: watchHistoryService, Auth: authService}
	mux.HandleFunc("GET /user/{id}/watch-history", api.RequireAuth(authService, watchHistoryHandler.Get))

	requestRepo := db.NewRequestRepository(pool)
	requestService := requests.NewService(mediaRepo, requestRepo, users, mediaServers, tmdbClient, generalSettings, notificationManager)
	requestHandler := &api.RequestHandler{Requests: requestService, Auth: authService}
	mux.HandleFunc("POST /request", api.RequireAuth(authService, api.RequirePermission(requestHandler.Create, auth.PermissionRequest, auth.PermissionRequestMovie, auth.PermissionRequestTV, auth.PermissionRequest4K, auth.PermissionRequest4KMovie, auth.PermissionRequest4KTV)))
	mux.HandleFunc("GET /request", api.RequireAuth(authService, requestHandler.List))
	mux.HandleFunc("GET /user/{id}/quota", api.RequireAuth(authService, requestHandler.Quota))
	manageRequests := func(next http.HandlerFunc) http.HandlerFunc {
		return api.RequireAuth(authService, api.RequirePermission(next, auth.PermissionManageRequests))
	}
	mux.HandleFunc("PUT /request/{id}/approve", manageRequests(requestHandler.Approve))
	mux.HandleFunc("PUT /request/{id}/decline", manageRequests(requestHandler.Decline))
	// Auth only, not manageRequests: Delete's own permission check (#361) also allows the
	// request's own author to cancel it while Pending, not just ManageRequests.
	mux.HandleFunc("DELETE /request/{id}", api.RequireAuth(authService, requestHandler.Delete))
	mux.HandleFunc("DELETE /request/{id}/service", manageRequests(requestHandler.RemoveFromService))

	watchlistSyncService := watchlistsync.NewService(users, watchlistService, requestService, logger)
	watchlistSyncHandler := &api.WatchlistSyncHandler{Users: users}
	mux.HandleFunc("PUT /user/{id}/watchlist-sync", api.RequireAuth(authService, watchlistSyncHandler.Update))

	// #154's watchlist-sync job -- registered (and the scheduler started) only now that
	// requestService/watchlistService above exist; every other registered job only needed
	// things built earlier, so this is the first job registration to land after some of its own
	// dependencies. Register before Start: the scheduler doesn't support registering after.
	if err := jobScheduler.Register(ctx, jobs.Job{
		ID:   "watchlist-sync",
		Name: "Plex Watchlist Sync",
		// Matches upstream's own default exactly (server/lib/settings/index.ts's
		// 'plex-watchlist-sync' schedule '0 */3 * * * *' -- robfig/cron/v3's 5-field format has
		// no seconds field, so the equivalent is every 3 minutes on the minute).
		DefaultSchedule: "*/3 * * * *",
		Run:             watchlistSyncService.SyncAll,
	}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("registering watchlist-sync job: %w", err)
	}

	// #299's library sync -- see the scoping note on that issue for what this does and doesn't
	// cover yet. Default daily at 4am, the 5-field equivalent of Seerr's own '0 0 4 * * *'
	// default for its radarr-scan/sonarr-scan jobs.
	mediaSyncService := &mediasync.Service{Servers: mediaServers, Media: mediaRepo, Logger: logger}
	if err := jobScheduler.Register(ctx, jobs.Job{
		ID:              "radarr-scan",
		Name:            "Radarr Scan",
		DefaultSchedule: "0 4 * * *",
		Run:             mediaSyncService.SyncRadarr,
	}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("registering radarr-scan job: %w", err)
	}
	if err := jobScheduler.Register(ctx, jobs.Job{
		ID:              "sonarr-scan",
		Name:            "Sonarr Scan",
		DefaultSchedule: "0 4 * * *",
		Run:             mediaSyncService.SyncSonarr,
	}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("registering sonarr-scan job: %w", err)
	}
	jobScheduler.Start()

	blocklistService := blocklist.NewService(db.NewBlocklistRepository(pool), mediaRepo)
	blocklistHandler := &api.BlocklistHandler{Blocklist: blocklistService}
	mux.HandleFunc("POST /blocklist", api.RequireAuth(authService, api.RequirePermission(blocklistHandler.Create, auth.PermissionManageBlocklist)))
	mux.HandleFunc("GET /blocklist", api.RequireAuth(authService, api.RequirePermission(blocklistHandler.List, auth.PermissionManageBlocklist, auth.PermissionViewBlocklist)))
	mux.HandleFunc("DELETE /blocklist/{tmdbId}", api.RequireAuth(authService, api.RequirePermission(blocklistHandler.Delete, auth.PermissionManageBlocklist)))

	// Registered last and without a method restriction beyond GET, so every more specific route
	// above (GET /search, POST /auth/local, etc.) takes precedence -- Go's http.ServeMux routes
	// to the most specific matching pattern, not registration order.
	webHandler, err := webui.Handler()
	if err != nil {
		pool.Close()
		redisClient.Close()
		return nil, fmt.Errorf("building frontend handler: %w", err)
	}
	mux.Handle("GET /", webHandler)

	srv := server.New(cfg.HTTPAddr, mux, logger)

	return &App{
		Config:    cfg,
		DB:        pool,
		Redis:     redisClient,
		Server:    srv,
		Scheduler: jobScheduler,
		logger:    logger,
	}, nil
}

// newEmailSender builds the SMTP sender if configured, otherwise a sender that logs instead of
// sending -- fine for local development, not for production (see internal/notifications).
func newEmailSender(cfg config.Config, logger *slog.Logger) notifications.EmailSender {
	if cfg.SMTPHost == "" {
		return notifications.NewLogEmailSender(logger)
	}
	return notifications.NewSMTPEmailSender(notifications.SMTPConfig{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
	})
}

// Logger returns the logger New built -- mirroring records into the Logs settings tab's ring
// buffer (#133), unlike whatever *slog.Logger the caller originally passed in. cmd/castrarium
// should log through this one for everything after New returns, not its own original logger
// variable, or its own log lines (e.g. "listening", "shutting down") would silently never reach
// the Logs tab.
func (a *App) Logger() *slog.Logger { return a.logger }

// Close releases the database and cache connections. The HTTP server is shut down separately
// (see server.Shutdown) so callers can drain in-flight requests first.
func (a *App) Close() {
	a.Scheduler.Stop()
	a.DB.Close()
	if err := a.Redis.Close(); err != nil {
		a.logger.Error("closing redis client", "error", err)
	}
}
