// Package config loads Castrarium's configuration from environment variables. No other package
// reads os.Getenv directly.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds every setting Castrarium needs at startup.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
	RedisAddr   string
	RedisDB     int
	// BackupDir is where #199's Settings -> Backup reads/writes pg_dump archives -- the
	// production compose profile bind-mounts this to ./appdata/backup on the host (the
	// castrarium container's first persistent volume, #32/#114 established the pattern for
	// Postgres/Redis); the local-dev default below points at the same appdata/ tree used there,
	// for a bare `go run` with no container involved.
	BackupDir string

	// PlexMachineID identifies "the" Plex server whose sharing list gates SSO login access --
	// equivalent to upstream's settings.plex.machineId. Empty means Plex SSO isn't configured.
	PlexMachineID string
	// SSOAutoCreateAccounts gates auto-creating a Castrarium account for anyone who has matching
	// Plex/Jellyfin server access but no existing account -- equivalent to upstream's
	// newPlexLogin toggle, which it deliberately reuses for both providers; Castrarium does too.
	// This is a stopgap env-var setting until a real runtime settings feature exists (Admin
	// milestone) -- it can't be changed without a restart.
	SSOAutoCreateAccounts bool
	// DefaultSSOPermissions is the permission bitmask granted to an account auto-created via SSO.
	DefaultSSOPermissions int64

	// Jellyfin/Emby server connection, configured here rather than accepted per-login-request
	// (which is what upstream does) -- a deliberate simplification: this machine's single
	// configured server comes from Castrarium's own config, the same stopgap as PlexMachineID,
	// rather than trusting a login request to say which host to contact. Revisit once a real
	// settings feature exists for an admin to configure this through the UI instead.
	JellyfinHostname string
	JellyfinPort     int
	JellyfinURLBase  string
	JellyfinUseSSL   bool
	// JellyfinIsEmby selects Emby's known quirks (a hardcoded auth-header Version string) --
	// equivalent to upstream's settings.main.mediaServerType check.
	JellyfinIsEmby bool

	// Plex server connection for "Recently Added" (#123) -- a live, on-demand call to this
	// server's own REST API per Discover page load (same architecture as #48's watchlist sync:
	// no local caching/background job, since this is a read-mostly, occasionally-viewed row, not
	// a hot path), not Seerr's own heavier scan-and-persist-to-a-local-database approach. The
	// token is a secret, so it stays env-var-only even once a real settings UI exists for the
	// rest of this (#125) -- same policy as CASTRARIUM_TMDB_API_KEY and the SMTP credentials
	// above (migration 0007's own comment states this explicitly). Same stopgap-until-#125
	// posture as JellyfinHostname etc. above. Empty hostname means the row is simply omitted,
	// not an error -- same "no token, empty result" posture watchlist.Service already has.
	PlexServerHostname string
	PlexServerPort     int
	PlexServerUseSSL   bool
	PlexServerToken    string

	// AppURL, if set, is used to build a clickable password-reset link. Empty means the reset
	// email contains the raw token instead of a link -- still functional, just less convenient.
	AppURL string
	// SMTP* configure outbound email (currently used only for password reset, #28). Empty
	// SMTPHost means email is logged instead of sent -- fine for local dev, not for production.
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	// TMDBAPIKey is Castrarium's own TMDB v3 API key (free to register). Deliberately never
	// defaults to Seerr's embedded key -- see internal/metadata/tmdb.go's doc comment for why.
	// Empty means search (#19) will fail at call time; there is no startup validation yet.
	TMDBAPIKey string

	// OMDBAPIKey (#124's rating badges), if set, is used for the official, documented OMDB API
	// (omdbapi.com; a free key, same posture as TMDBAPIKey). Empty falls back to a Go port of
	// real Seerr's own best-effort RT/IMDb scrapers instead -- see internal/ratings.NewService's
	// own doc comment for why that's a construction-time either/or choice, not a per-call one.
	OMDBAPIKey string

	// RequestQuotaMovieLimit/RequestQuotaDays and the TV equivalents configure #44's per-user
	// request quota -- 0 limit means unlimited. A stopgap env-var setting, like
	// SSOAutoCreateAccounts above, until #49's real settings subsystem exists; upstream makes
	// this a per-user, admin-editable value (UserSettings), which this instance-wide default
	// does not yet replicate.
	RequestQuotaMovieLimit int
	RequestQuotaMovieDays  int
	RequestQuotaTVLimit    int
	RequestQuotaTVDays     int
}

// Load reads Config from the environment, applying local-dev defaults for anything unset.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr: getEnv("CASTRARIUM_HTTP_ADDR", ":6949"),
		// Ports 5433/6380, not the Postgres/Redis defaults: this machine may run other
		// Castrarium-family projects' own Postgres/Redis on the standard ports (see
		// deploy/docker/docker-compose.dev.yml) -- never change these back to 5432/6379
		// without checking that's actually safe on the machine running them.
		DatabaseURL: getEnv("CASTRARIUM_DATABASE_URL", "postgres://castrarium:castrarium@localhost:5433/castrarium?sslmode=disable"),
		RedisAddr:   getEnv("CASTRARIUM_REDIS_ADDR", "localhost:6380"),
		BackupDir:   getEnv("CASTRARIUM_BACKUP_DIR", "./appdata/backup"),

		PlexMachineID: getEnv("CASTRARIUM_PLEX_MACHINE_ID", ""),

		JellyfinHostname: getEnv("CASTRARIUM_JELLYFIN_HOSTNAME", ""),
		JellyfinURLBase:  getEnv("CASTRARIUM_JELLYFIN_URL_BASE", ""),

		PlexServerHostname: getEnv("CASTRARIUM_PLEX_SERVER_HOSTNAME", ""),
		PlexServerToken:    getEnv("CASTRARIUM_PLEX_SERVER_TOKEN", ""),

		AppURL:       getEnv("CASTRARIUM_APP_URL", ""),
		SMTPHost:     getEnv("CASTRARIUM_SMTP_HOST", ""),
		SMTPUsername: getEnv("CASTRARIUM_SMTP_USERNAME", ""),
		SMTPPassword: getEnv("CASTRARIUM_SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("CASTRARIUM_SMTP_FROM", "castrarium@localhost"),

		TMDBAPIKey: getEnv("CASTRARIUM_TMDB_API_KEY", ""),
		OMDBAPIKey: getEnv("CASTRARIUM_OMDB_API_KEY", ""),
	}

	redisDB, err := getEnvInt("CASTRARIUM_REDIS_DB", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.RedisDB = redisDB

	jellyfinPort, err := getEnvInt("CASTRARIUM_JELLYFIN_PORT", 8096)
	if err != nil {
		return Config{}, err
	}
	cfg.JellyfinPort = jellyfinPort

	jellyfinUseSSL, err := getEnvBool("CASTRARIUM_JELLYFIN_USE_SSL", false)
	if err != nil {
		return Config{}, err
	}
	cfg.JellyfinUseSSL = jellyfinUseSSL

	jellyfinIsEmby, err := getEnvBool("CASTRARIUM_JELLYFIN_IS_EMBY", false)
	if err != nil {
		return Config{}, err
	}
	cfg.JellyfinIsEmby = jellyfinIsEmby

	plexServerPort, err := getEnvInt("CASTRARIUM_PLEX_SERVER_PORT", 32400)
	if err != nil {
		return Config{}, err
	}
	cfg.PlexServerPort = plexServerPort

	plexServerUseSSL, err := getEnvBool("CASTRARIUM_PLEX_SERVER_USE_SSL", false)
	if err != nil {
		return Config{}, err
	}
	cfg.PlexServerUseSSL = plexServerUseSSL

	smtpPort, err := getEnvInt("CASTRARIUM_SMTP_PORT", 587)
	if err != nil {
		return Config{}, err
	}
	cfg.SMTPPort = smtpPort

	autoCreate, err := getEnvBool("CASTRARIUM_SSO_AUTO_CREATE_ACCOUNTS", false)
	if err != nil {
		return Config{}, err
	}
	cfg.SSOAutoCreateAccounts = autoCreate

	defaultPermissions, err := getEnvInt64("CASTRARIUM_DEFAULT_SSO_PERMISSIONS", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.DefaultSSOPermissions = defaultPermissions

	requestQuotaMovieLimit, err := getEnvInt("CASTRARIUM_REQUEST_QUOTA_MOVIE_LIMIT", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.RequestQuotaMovieLimit = requestQuotaMovieLimit

	requestQuotaMovieDays, err := getEnvInt("CASTRARIUM_REQUEST_QUOTA_MOVIE_DAYS", 7)
	if err != nil {
		return Config{}, err
	}
	cfg.RequestQuotaMovieDays = requestQuotaMovieDays

	requestQuotaTVLimit, err := getEnvInt("CASTRARIUM_REQUEST_QUOTA_TV_LIMIT", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.RequestQuotaTVLimit = requestQuotaTVLimit

	requestQuotaTVDays, err := getEnvInt("CASTRARIUM_REQUEST_QUOTA_TV_DAYS", 7)
	if err != nil {
		return Config{}, err
	}
	cfg.RequestQuotaTVDays = requestQuotaTVDays

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("parsing %s as int: %w", key, err)
	}
	return n, nil
}

func getEnvInt64(key string, fallback int64) (int64, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parsing %s as int64: %w", key, err)
	}
	return n, nil
}

func getEnvBool(key string, fallback bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("parsing %s as bool: %w", key, err)
	}
	return b, nil
}
