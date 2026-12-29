// Package httpapi wires up the Go HTTP API and proxies everything else to
// the Next.js frontend, so the whole app is served on one port.
package httpapi

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	DB         *pgxpool.Pool
	APIKey     string
	OMDbAPIKey string
	NextProxy  *httputil.ReverseProxy
	// Queue is #244's job queue, used here only to enqueue #246's
	// automatic search (handleAutoSearchMovie) — nil is handled the same
	// as any other dependency not being ready yet.
	Queue   *jobqueue.Queue
	Backups *backup.Service
	limits  authLimits
}

func New(pool *pgxpool.Pool, apiKey, omdbAPIKey string, nextURL *url.URL, queue *jobqueue.Queue) http.Handler {
	s := &Server{
		DB:         pool,
		APIKey:     apiKey,
		OMDbAPIKey: omdbAPIKey,
		NextProxy:  httputil.NewSingleHostReverseProxy(nextURL),
		Queue:      queue,
		Backups:    backup.New(pool),
		limits:     newAuthLimits(),
	}

	r := chi.NewRouter()
	r.Use(auth.WithUser(pool, apiKey))

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(limitBody)

		r.Get("/status", s.handleStatus)
		r.Get("/settings/public", s.handlePublicSettings)
		r.Get("/backdrops", s.handleBackdrops)

		r.With(auth.RequirePermission(0)).Get("/settings/discover", s.handleListDiscoverSliders)

		r.Route("/settings", func(r chi.Router) {
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/connect", s.handleListConnections)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/connect", s.handleCreateConnection)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/connect/schema", s.handleConnectionSchema)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/connect/test", s.handleTestConnection)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/connect/auth/start", s.handleStartConnectionAuth)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/connect/auth/finish", s.handleFinishConnectionAuth)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/connect/plex/servers", s.handleConnectionPlexServers)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/connect/{id}", s.handleUpdateConnection)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/connect/{id}", s.handleDeleteConnection)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/main", s.handleGetMainSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/main", s.handleSaveMainSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/users", s.handleSaveUsersSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/main/regenerate", s.handleRegenerateAPIKey)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/tautulli", s.handleGetTautulliSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/tautulli", s.handleSaveTautulliSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/ui", s.handleGetUISettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/ui", s.handleSaveUISettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/initialize", s.handleInitializeSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/discover", s.handleSaveDiscoverSliders)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/discover/add", s.handleAddDiscoverSlider)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/discover/reset", s.handleResetDiscoverSliders)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/discover/{sliderId}", s.handleUpdateDiscoverSlider)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/discover/{sliderId}", s.handleDeleteDiscoverSlider)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/plex/devices/servers", s.handleGetPlexDeviceServers)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/plex", s.handleGetPlexSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/plex", s.handleSavePlexSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/plex/library/sync", s.handleSyncPlexLibraries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/plex/library/{libraryId}", s.handleUpdatePlexLibrary)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/plex/sync", s.handleGetPlexSyncStatus)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/plex/sync", s.handlePlexSyncControl)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/jellyfin", s.handleGetJellyfinSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/jellyfin", s.handleSaveJellyfinSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/jellyfin/library/sync", s.handleSyncJellyfinLibraries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/jellyfin/library/{libraryId}", s.handleUpdateJellyfinLibrary)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/jellyfin/sync", s.handleGetJellyfinSyncStatus)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/jellyfin/sync", s.handleJellyfinSyncControl)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/emby", s.handleGetEmbySettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/emby", s.handleSaveEmbySettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/emby/library/sync", s.handleSyncEmbyLibraries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/emby/library/{libraryId}", s.handleUpdateEmbyLibrary)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/emby/sync", s.handleGetEmbySyncStatus)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/emby/sync", s.handleEmbySyncControl)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/metadatas", s.handleGetMetadataSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/metadatas", s.handleSaveMetadataSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/metadatas/test", s.handleTestMetadataProviders)

			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/about", s.handleAbout)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/logs", s.handleGetLogs)

			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/jobs", s.handleGetJobs)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/jobs/{jobId}/run", s.handleRunJob)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/jobs/{jobId}/schedule", s.handleSetJobSchedule)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/cache", s.handleGetCaches)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/cache/{cacheId}/flush", s.handleFlushCache)

			// Settings > Docker: every container's status/actions, app and
			// postgres included — not just gluetun/qbittorrent below, which
			// these routes also cover (so DownloaderControls keeps working
			// unchanged against the same /gluetun, /qbittorrent paths).
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/containers/update-all", s.handleUpdateAllContainers)
			for _, svc := range dockerctl.AllServices {
				r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/"+string(svc)+"/status", handleDownloaderStatus(svc))
				r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/"+string(svc)+"/{action}", handleDownloaderAction(svc))
			}

			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/grabber/torznab", s.handleGetGrabberTorznabSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/grabber/crossseed", s.handleListCrossSeedMatches)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/grabber/irc", s.handleListIrcDefinitions)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/grabber/irc", s.handleCreateIrcDefinition)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/grabber/irc/{id}", s.handleDeleteIrcDefinition)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/grabber/irc/{id}/filters", s.handleListIrcFilters)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/grabber/irc/{id}/filters", s.handleCreateIrcFilter)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/grabber/irc/{id}/filters/{filterId}", s.handleDeleteIrcFilter)

			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/gluetun", s.handleGetGluetunSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/gluetun", s.handleSaveGluetunSettings)

			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/qbittorrent", s.handleGetQbittorrentSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/qbittorrent", s.handleSaveQbittorrentSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/qbittorrent/advanced", s.handleGetQbittorrentAdvancedSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/qbittorrent/advanced", s.handleSaveQbittorrentAdvancedSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/qbittorrent/categories", s.handleGetQbittorrentCategories)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/qbittorrent/categories", s.handleSaveQbittorrentCategories)

			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/dockerhub", s.handleGetDockerHubSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/dockerhub", s.handleSaveDockerHubSettings)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/dockerhub/device-login", s.handleStartDockerHubDeviceLogin)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/dockerhub/device-login", s.handleGetDockerHubDeviceLoginStatus)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/dockerhub/device-login", s.handleCancelDockerHubDeviceLogin)

			r.Route("/filesystem", func(r chi.Router) {
				r.Use(auth.RequirePermission(models.PermissionAdmin))
				r.Get("/browse", s.handleBrowseFilesystem)
				r.Post("/mkdir", s.handleMakeDirectory)
			})

			r.Route("/externalmounts", func(r chi.Router) {
				r.Use(auth.RequirePermission(models.PermissionAdmin))
				r.Get("/", s.handleListExternalMounts)
				r.Post("/", s.handleAddExternalMount)
				r.Patch("/{id}", s.handleUpdateExternalMount)
				r.Delete("/{id}", s.handleRemoveExternalMount)
			})
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/folders", s.handleListFolders)
			r.Route("/mediamanagement", func(r chi.Router) {
				r.Use(auth.RequirePermission(models.PermissionAdmin))
				r.Get("/", s.handleGetMediaManagement)
				r.Put("/", s.handleSaveMediaManagement)
			})
			r.Route("/naming", func(r chi.Router) {
				r.Use(auth.RequirePermission(models.PermissionAdmin))
				r.Get("/", s.handleGetNaming)
				r.Put("/", s.handleSaveNaming)
				r.Get("/examples", s.handleNamingExamples)
			})

			r.Route("/notifications", func(r chi.Router) {
				r.Use(auth.RequirePermission(models.PermissionAdmin))
				s.registerNotificationRoutes(r)
			})
		})

		// System > Backup.
		r.Route("/system/backup", func(r chi.Router) {
			r.Use(auth.RequirePermission(models.PermissionAdmin))
			r.Get("/", s.handleListBackups)
			r.Post("/", s.handleCreateBackup)
			r.Get("/{type}/{name}", s.handleDownloadBackup)
			r.Delete("/{type}/{name}", s.handleDeleteBackup)
			r.Post("/restore/{type}/{name}", s.handleRestoreBackup)
		})

		r.Route("/auth", func(r chi.Router) {
			r.Post("/local", s.handleLocalLogin)
			r.Post("/plex", s.handlePlexLogin)
			r.Post("/jellyfin", s.handleJellyfinLogin)
			r.Post("/emby", s.handleEmbyLogin)
			r.Post("/logout", s.handleLogout)
			r.With(auth.RequirePermission(0)).Get("/me", s.handleMe)
			// Backing the frontend's /resetpassword pages (#292).
			r.Post("/reset-password", s.handleRequestPasswordReset)
			r.Post("/reset-password/{guid}", s.handleConfirmPasswordReset)
		})

		r.Route("/user", func(r chi.Router) {
			r.With(auth.RequirePermission(models.PermissionManageUsers)).Get("/", s.handleListUsers)
			r.With(auth.RequirePermission(models.PermissionManageUsers)).Post("/", s.handleCreateUser)
			r.With(auth.RequirePermission(0)).Get("/{id}", s.handleGetUser)
			r.With(auth.RequirePermission(models.PermissionManageUsers)).Delete("/{id}", s.handleDeleteUser)
			r.With(auth.RequirePermission(0)).Get("/{id}/requests", s.handleUserRequests)
			r.Route("/{id}/settings", func(r chi.Router) {
				r.With(auth.RequirePermission(0)).Get("/main", s.handleGetUserSettings)
				r.With(auth.RequirePermission(0)).Post("/main", s.handleUpdateUserSettings)
				r.With(auth.RequirePermission(0)).Get("/password", s.handleGetUserPasswordStatus)
				r.With(auth.RequirePermission(0)).Post("/password", s.handleUpdateUserPassword)
				r.With(auth.RequirePermission(models.PermissionManageUsers)).Get("/permissions", s.handleGetUserPermissions)
				r.With(auth.RequirePermission(models.PermissionManageUsers)).Post("/permissions", s.handleUpdateUserPermissions)
				r.With(auth.RequirePermission(0)).Get("/notifications", s.handleGetUserNotificationSettings)
				r.With(auth.RequirePermission(0)).Post("/notifications", s.handleUpdateUserNotificationSettings)
			})
		})

		// The catalogue needs a session, as upstream's does.
		r.Group(func(r chi.Router) {
		r.Use(auth.RequirePermission(0))

		r.Get("/movie/{id}", s.handleMovieDetails)
		r.Get("/movie/{id}/recommendations", s.handleMovieRecommendations)
		r.Get("/movie/{id}/similar", s.handleMovieSimilar)
		r.Get("/movie/{id}/ratingscombined", s.handleMovieRatingsCombined)
		r.Get("/tv/{id}", s.handleTvDetails)
		r.Get("/tv/{id}/recommendations", s.handleTvRecommendations)
		r.Get("/tv/{id}/similar", s.handleTvSimilar)
		r.Get("/tv/{id}/ratingscombined", s.handleTvRatingsCombined)
		r.Get("/tv/{id}/season/{seasonNumber}", s.handleTvSeasonDetails)

		r.Get("/person/{id}", s.handlePersonDetails)
		r.Get("/person/{id}/combined_credits", s.handlePersonCombinedCredits)
		r.Get("/collection/{id}", s.handleCollectionDetails)

		r.Get("/genres/movie", s.handleGenres("movie"))
		r.Get("/genres/tv", s.handleGenres("tv"))

		r.With(auth.RequirePermission(0)).Get("/regions", s.handleRegions)
		r.With(auth.RequirePermission(0)).Get("/languages", s.handleLanguages)
		r.Get("/studio/{id}", s.handleStudioByID)
		r.Get("/keyword/{keywordId}", s.handleKeywordByID)
		r.Get("/watchproviders/regions", s.handleWatchProviderRegions)
		r.Get("/watchproviders/movies", s.handleMovieWatchProviders)
		r.Get("/watchproviders/tv", s.handleTvWatchProviders)

		r.Route("/search", func(r chi.Router) {
			// handleSearch nested here, rather than a second top-level
			// r.Get("/search", ...), is the fix for #226: that duplicate
			// registration shadowed the bare GET /api/v1/search, which
			// fell through to the Next.js proxy fallback and got
			// redirected to /login instead of ever reaching this handler.
			r.Get("/", s.handleSearch)
			r.Get("/keyword", s.handleSearchKeyword)
			r.Get("/company", s.handleSearchCompany)
		})

		r.Route("/discover", func(r chi.Router) {
			r.Get("/movies", s.handleDiscoverMovies)
			r.Get("/tv", s.handleDiscoverTv)
			r.Get("/trending", s.handleDiscoverTrending)
			r.Get("/genreslider/movie", s.handleGenreSlider("movie"))
			r.Get("/genreslider/tv", s.handleGenreSlider("tv"))
			r.Get("/movies/studio/{studioId}", s.handleDiscoverMoviesByStudio)
			r.Get("/tv/network/{networkId}", s.handleDiscoverTvByNetwork)
			r.With(auth.RequirePermission(0)).Get("/watchlist", s.handleWatchlist)
		})
		})

		r.With(auth.RequirePermission(0)).Get("/media", s.handleListMedia)
		// #292: the frontend's ErrorCard "Clear Data" button already called
		// this route; it just didn't exist, so the delete silently 404'd.
		r.With(auth.RequirePermission(models.PermissionManageRequests)).Delete("/media/{id}", s.handleDeleteMedia)

		r.Route("/watchlist", func(r chi.Router) {
			r.With(auth.RequirePermission(0)).Post("/", s.handleAddWatchlist)
			r.With(auth.RequirePermission(0)).Delete("/{tmdbId}", s.handleDeleteWatchlist)
		})

		r.Route("/request", func(r chi.Router) {
			r.With(auth.RequirePermission(0)).Get("/count", s.handleRequestCount)
			r.With(auth.RequirePermission(0)).Get("/", s.handleListRequests)
			r.With(auth.RequirePermission(0)).Post("/", s.handleCreateRequest)
			r.With(auth.RequirePermission(0)).Delete("/{requestId}", s.handleDeleteRequest)
			r.With(auth.RequirePermission(0)).Post("/{requestId}/approve", s.handleUpdateRequestStatus(models.RequestStatusApproved))
			r.With(auth.RequirePermission(0)).Post("/{requestId}/decline", s.handleUpdateRequestStatus(models.RequestStatusDeclined))
		})

		r.Route("/blocklist", func(r chi.Router) {
			r.With(auth.RequireAnyPermission(models.PermissionManageBlocklist, models.PermissionViewBlocklist)).Get("/", s.handleListBlocklist)
			r.With(auth.RequirePermission(models.PermissionManageBlocklist)).Post("/collection/{id}", s.handleAddCollectionBlocklist)
			r.With(auth.RequirePermission(models.PermissionManageBlocklist)).Delete("/collection/{id}", s.handleRemoveCollectionBlocklist)
			r.With(auth.RequirePermission(models.PermissionManageBlocklist)).Get("/{tmdbId}", s.handleGetBlocklistEntry)
			r.With(auth.RequirePermission(models.PermissionManageBlocklist)).Post("/", s.handleAddBlocklist)
			r.With(auth.RequirePermission(models.PermissionManageBlocklist)).Delete("/{tmdbId}", s.handleRemoveBlocklist)
		})

		r.Route("/movies", func(r chi.Router) {
			r.With(auth.RequirePermission(0)).Get("/", s.handleListMovieLibrary)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/", s.handleAddMovie)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/editor", s.handleEditMovies)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/editor", s.handleDeleteMoviesBulk)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/commands", s.handleListMovieCommands)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/commands", s.handleMovieCommand)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/commands/status", s.handleMovieCommandStatus)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/fileoptions", s.handleMovieFileOptions)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/rename", s.handlePreviewMovieRename)
			r.With(auth.RequirePermission(0)).Get("/{id}", s.handleGetMovie)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/files", s.handleListMovieFiles)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/folder", s.handleMovieFolderName)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/moviefiles", s.handleListMovieFileRecords)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/{id}/moviefiles", s.handleEditMovieFiles)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/{id}/moviefiles", s.handleDeleteMovieFiles)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/manualimport", s.handleListManualImport)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/manualimport", s.handleManualImport)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/history", s.handleMovieHistory)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/releases", s.handleSearchMovieReleases)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/releases", s.handleGrabFoundRelease)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/{id}/monitor", s.handleSetMovieMonitored)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/{id}/qualityprofile", s.handleSetMovieQualityProfile)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/grab", s.handleGrabMovieRelease)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/search", s.handleAutoSearchMovie)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/rename", s.handleRenameMovie)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/{id}", s.handleRemoveMovie)
		})
		s.profileRoutes(r)
		r.Route("/wanted", func(r chi.Router) {
			r.With(auth.RequirePermission(0)).Get("/missing", s.handleListMissingMovies)
			r.With(auth.RequirePermission(0)).Get("/cutoffunmet", s.handleListCutoffUnmetMovies)
			r.With(auth.RequirePermission(0)).Get("/episodes/missing", s.handleListMissingEpisodes)
			r.With(auth.RequirePermission(0)).Get("/episodes/cutoffunmet", s.handleListCutoffUnmetEpisodes)
		})
		r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/queue", s.handleListQueue)
		r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/history", s.handleListDownloadHistory)
		r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/history/failed/{id}", s.handleMarkHistoryFailed)
		r.With(auth.RequirePermission(0)).Get("/calendar", s.handleGetCalendar)
		r.With(auth.RequirePermission(0)).Get("/collections", s.handleListCollections)
		r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/collections/{id}/monitor", s.handleSetCollectionMonitored)
		r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/collections", s.handleUpdateCollections)
		r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/collections/{id}", s.handleUpdateCollection)
		r.Route("/rootfolder", func(r chi.Router) {
			r.Use(auth.RequirePermission(models.PermissionAdmin))
			r.Get("/", s.handleListRootFolders)
			r.Post("/", s.handleAddRootFolder)
			r.Patch("/{id}", s.handleUpdateRootFolder)
			r.Delete("/{id}", s.handleRemoveRootFolder)
		})
		r.Route("/libraryimport", func(r chi.Router) {
			r.Use(auth.RequirePermission(models.PermissionAdmin))
			r.Get("/folders", s.handleListLibraryImportFolders)
			r.Get("/lookup", s.handleLookupLibraryImport)
			r.Post("/rescan", s.handleScanMovieDisk)
			r.Post("/copies", s.handleListMovieCopies)
			r.Delete("/copies", s.handleDeleteMovieCopy)
			r.Post("/", s.handleRunLibraryImport)
			r.Get("/series/folders", s.handleListSeriesImportFolders)
			r.Get("/series/lookup", s.handleLookupSeriesImport)
			r.Get("/series/scan", s.handleGetSeriesScan)
			r.Post("/series/scan", s.handleStartSeriesScan)
			r.Post("/series", s.handleRunSeriesLibraryImport)
		})

		r.With(auth.RequirePermission(0)).Get("/tag", s.handleListTags)
		r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/tag", s.handleAddTag)
		r.Route("/series", func(r chi.Router) {
			r.With(auth.RequirePermission(0)).Get("/", s.handleListSeriesLibrary)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/", s.handleAddSeries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/editor", s.handleEditSeries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/editor", s.handleDeleteSeriesBulk)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/monitor", s.handleMonitorSeries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/commands", s.handleListSeriesCommands)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/commands", s.handleSeriesCommand)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/rename", s.handlePreviewSeriesRename)
			r.With(auth.RequirePermission(0)).Get("/{id}", s.handleGetSeries)
			r.With(auth.RequirePermission(0)).Get("/{id}/episodes", s.handleListSeriesEpisodes)
			r.With(auth.RequirePermission(0)).Get("/{id}/episodes/{episodeId}/file", s.handleGetEpisodeFile)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/history", s.handleSeriesHistory)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/{id}/season/{season}/monitor", s.handleSetSeasonMonitored)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/{id}/episodefiles", s.handleDeleteEpisodeFiles)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/episodes/monitor", s.handleSetEpisodesMonitored)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/{id}/monitor", s.handleSetSeriesMonitored)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Put("/{id}/qualityprofile", s.handleSetSeriesQualityProfile)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Delete("/{id}", s.handleRemoveSeries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/rename", s.handleRenameSeries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/renumber", s.handlePreviewRenumber)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/{id}/renumber", s.handleRenumberSeries)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Get("/{id}/releases", s.handleSearchEpisodeReleases)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/episodes/{id}/grab", s.handleGrabEpisodeRelease)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/episodes/{id}/search", s.handleAutoSearchEpisode)
			r.With(auth.RequirePermission(models.PermissionAdmin)).Post("/episodes/{id}/rename", s.handleRenameEpisode)
		})

		r.Route("/indexer", func(r chi.Router) {
			// The per-indexer Torznab/Newznab feed: what other apps and RSS
			// readers call, so it takes ?apikey= instead of a session.
			r.Get("/{id}/newznab", s.handleIndexerFeed)
			r.Get("/{id}/newznab/api", s.handleIndexerFeed)

			r.Group(func(r chi.Router) {
				r.Use(auth.RequirePermission(models.PermissionAdmin))
				r.Get("/", s.handleListIndexers)
				r.Post("/", s.handleCreateIndexer)
				r.Get("/search", s.handleSearchIndexers)
				r.Post("/search/grab", s.handleGrabIndexerRelease)
				r.Get("/history", s.handleListIndexerHistory)
				r.Delete("/history", s.handleClearIndexerHistory)
				r.Get("/stats", s.handleIndexerStats)
				r.Get("/catalog", s.handleListIndexerCatalog)
				r.Get("/categories", s.handleListIndexerCategories)
				r.Post("/test", s.handleTestIndexerSettings)
				r.Post("/testall", s.handleTestAllIndexers)
				// Add Indexer's "add every public indexer that passes a
				// test" action (#465) -- a background job, polled for
				// progress, since testing ~28 sites in sequence would make
				// a single blocking request time out.
				r.Post("/bulk-add/start", s.handleStartBulkAddIndexers)
				r.Get("/bulk-add/{jobId}", s.handleGetBulkAddIndexersJob)
				r.Put("/editor", s.handleBulkEditIndexers)
				r.Delete("/editor", s.handleBulkDeleteIndexers)
				r.Get("/{id}", s.handleGetIndexer)
				r.Put("/{id}", s.handleUpdateIndexer)
				r.Delete("/{id}", s.handleDeleteIndexer)
				r.Post("/{id}/test", s.handleTestIndexer)

				// Human-solved CAPTCHA login (#481/#439): a remote-controlled
				// browser session the Edit/Add Indexer modal drives instead
				// of the user pasting a cookie by hand.
				r.Post("/interactive-login/start", s.handleStartInteractiveLogin)
				r.Get("/interactive-login/{sessionId}/ws", s.handleInteractiveLoginStream)
				r.Post("/interactive-login/{sessionId}/finish", s.handleFinishInteractiveLogin)
				r.Delete("/interactive-login/{sessionId}", s.handleCancelInteractiveLogin)
			})
		})

		// Indexer Proxies (#349/#211): Prowlarr's Settings > Indexers >
		// Proxies, a named proxy an indexer opts into by sharing a tag.
		r.Route("/indexerproxy", func(r chi.Router) {
			r.Use(auth.RequirePermission(models.PermissionAdmin))
			r.Get("/", s.handleListIndexerProxies)
			r.Post("/", s.handleCreateIndexerProxy)
			r.Get("/{id}", s.handleGetIndexerProxy)
			r.Put("/{id}", s.handleUpdateIndexerProxy)
			r.Delete("/{id}", s.handleDeleteIndexerProxy)
		})
	})

	// The frontend's CachedImage component rewrites TMDB/TVDB poster URLs to
	// same-origin /imageproxy/... URLs whenever Settings > cacheImages is
	// on, so this route has to exist outside /api/v1 or every poster 404s
	// (#292).
	r.Get("/imageproxy/{provider}/*", s.handleImageProxy)

	// qbittorrent's own WebUI, for admins (#327).
	r.Route(webuiPrefix, func(r chi.Router) {
		r.Use(auth.RequirePermission(models.PermissionAdmin))
		// The trailing slash matters: its page loads everything relative to it.
		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			if !strings.HasSuffix(req.URL.Path, "/") {
				http.Redirect(w, req, webuiPrefix+"/", http.StatusMovedPermanently)
				return
			}
			s.handleQbittorrentWebUI(w, req)
		})
		r.HandleFunc("/*", s.handleQbittorrentWebUI)
	})

	// Everything that isn't /api/v1/* is a frontend route: hand it to Next.
	r.NotFound(s.proxyToNext)

	return r
}

func (s *Server) proxyToNext(w http.ResponseWriter, r *http.Request) {
	s.NextProxy.ServeHTTP(w, r)
}
