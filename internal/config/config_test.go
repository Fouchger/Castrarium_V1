package config

import "testing"

func TestLoad_Defaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.HTTPAddr != ":6949" {
		t.Errorf("HTTPAddr default = %q, want :6949", cfg.HTTPAddr)
	}
	if cfg.RedisDB != 0 {
		t.Errorf("RedisDB default = %d, want 0", cfg.RedisDB)
	}
	if cfg.BackupDir != "./appdata/backup" {
		t.Errorf("BackupDir default = %q, want ./appdata/backup", cfg.BackupDir)
	}
	if cfg.PlexMachineID != "" {
		t.Errorf("PlexMachineID default = %q, want empty", cfg.PlexMachineID)
	}
	if cfg.SSOAutoCreateAccounts {
		t.Error("SSOAutoCreateAccounts default = true, want false")
	}
	if cfg.DefaultSSOPermissions != 0 {
		t.Errorf("DefaultSSOPermissions default = %d, want 0", cfg.DefaultSSOPermissions)
	}
	if cfg.JellyfinHostname != "" {
		t.Errorf("JellyfinHostname default = %q, want empty", cfg.JellyfinHostname)
	}
	if cfg.JellyfinPort != 8096 {
		t.Errorf("JellyfinPort default = %d, want 8096", cfg.JellyfinPort)
	}
	if cfg.JellyfinUseSSL {
		t.Error("JellyfinUseSSL default = true, want false")
	}
	if cfg.JellyfinIsEmby {
		t.Error("JellyfinIsEmby default = true, want false")
	}
	if cfg.PlexServerHostname != "" {
		t.Errorf("PlexServerHostname default = %q, want empty", cfg.PlexServerHostname)
	}
	if cfg.PlexServerPort != 32400 {
		t.Errorf("PlexServerPort default = %d, want 32400", cfg.PlexServerPort)
	}
	if cfg.PlexServerUseSSL {
		t.Error("PlexServerUseSSL default = true, want false")
	}
	if cfg.PlexServerToken != "" {
		t.Errorf("PlexServerToken default = %q, want empty", cfg.PlexServerToken)
	}
	if cfg.AppURL != "" {
		t.Errorf("AppURL default = %q, want empty", cfg.AppURL)
	}
	if cfg.SMTPHost != "" {
		t.Errorf("SMTPHost default = %q, want empty", cfg.SMTPHost)
	}
	if cfg.SMTPPort != 587 {
		t.Errorf("SMTPPort default = %d, want 587", cfg.SMTPPort)
	}
	if cfg.TMDBAPIKey != "" {
		t.Errorf("TMDBAPIKey default = %q, want empty -- must never default to a hardcoded key", cfg.TMDBAPIKey)
	}
	if cfg.OMDBAPIKey != "" {
		t.Errorf("OMDBAPIKey default = %q, want empty -- unset means the ratings fallback scrapers, not an OMDB call with a blank key", cfg.OMDBAPIKey)
	}
	if cfg.RequestQuotaMovieLimit != 0 || cfg.RequestQuotaTVLimit != 0 {
		t.Errorf("RequestQuota*Limit defaults = %d/%d, want 0/0 (unlimited)", cfg.RequestQuotaMovieLimit, cfg.RequestQuotaTVLimit)
	}
	if cfg.RequestQuotaMovieDays != 7 || cfg.RequestQuotaTVDays != 7 {
		t.Errorf("RequestQuota*Days defaults = %d/%d, want 7/7", cfg.RequestQuotaMovieDays, cfg.RequestQuotaTVDays)
	}
}

func TestLoad_EnvOverrides(t *testing.T) {
	t.Setenv("CASTRARIUM_HTTP_ADDR", ":9090")
	t.Setenv("CASTRARIUM_DATABASE_URL", "postgres://example/db")
	t.Setenv("CASTRARIUM_REDIS_ADDR", "redis.example:6379")
	t.Setenv("CASTRARIUM_REDIS_DB", "3")
	t.Setenv("CASTRARIUM_BACKUP_DIR", "/appbackup")
	t.Setenv("CASTRARIUM_PLEX_MACHINE_ID", "abc123")
	t.Setenv("CASTRARIUM_SSO_AUTO_CREATE_ACCOUNTS", "true")
	t.Setenv("CASTRARIUM_DEFAULT_SSO_PERMISSIONS", "4")
	t.Setenv("CASTRARIUM_JELLYFIN_HOSTNAME", "jellyfin.example")
	t.Setenv("CASTRARIUM_JELLYFIN_PORT", "9999")
	t.Setenv("CASTRARIUM_JELLYFIN_URL_BASE", "/jf")
	t.Setenv("CASTRARIUM_JELLYFIN_USE_SSL", "true")
	t.Setenv("CASTRARIUM_JELLYFIN_IS_EMBY", "true")
	t.Setenv("CASTRARIUM_PLEX_SERVER_HOSTNAME", "plex.example")
	t.Setenv("CASTRARIUM_PLEX_SERVER_PORT", "32401")
	t.Setenv("CASTRARIUM_PLEX_SERVER_USE_SSL", "true")
	t.Setenv("CASTRARIUM_PLEX_SERVER_TOKEN", "server-token")
	t.Setenv("CASTRARIUM_APP_URL", "https://castrarium.example")
	t.Setenv("CASTRARIUM_SMTP_HOST", "smtp.example.com")
	t.Setenv("CASTRARIUM_SMTP_PORT", "2525")
	t.Setenv("CASTRARIUM_SMTP_USERNAME", "smtpuser")
	t.Setenv("CASTRARIUM_SMTP_PASSWORD", "smtppass")
	t.Setenv("CASTRARIUM_SMTP_FROM", "noreply@castrarium.example")
	t.Setenv("CASTRARIUM_TMDB_API_KEY", "test-tmdb-key")
	t.Setenv("CASTRARIUM_OMDB_API_KEY", "test-omdb-key")
	t.Setenv("CASTRARIUM_REQUEST_QUOTA_MOVIE_LIMIT", "5")
	t.Setenv("CASTRARIUM_REQUEST_QUOTA_MOVIE_DAYS", "14")
	t.Setenv("CASTRARIUM_REQUEST_QUOTA_TV_LIMIT", "3")
	t.Setenv("CASTRARIUM_REQUEST_QUOTA_TV_DAYS", "30")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.HTTPAddr != ":9090" {
		t.Errorf("HTTPAddr = %q, want :9090", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "postgres://example/db" {
		t.Errorf("DatabaseURL = %q, want postgres://example/db", cfg.DatabaseURL)
	}
	if cfg.BackupDir != "/appbackup" {
		t.Errorf("BackupDir = %q, want /appbackup", cfg.BackupDir)
	}
	if cfg.RedisAddr != "redis.example:6379" {
		t.Errorf("RedisAddr = %q, want redis.example:6379", cfg.RedisAddr)
	}
	if cfg.RedisDB != 3 {
		t.Errorf("RedisDB = %d, want 3", cfg.RedisDB)
	}
	if cfg.PlexMachineID != "abc123" {
		t.Errorf("PlexMachineID = %q, want abc123", cfg.PlexMachineID)
	}
	if !cfg.SSOAutoCreateAccounts {
		t.Error("SSOAutoCreateAccounts = false, want true")
	}
	if cfg.DefaultSSOPermissions != 4 {
		t.Errorf("DefaultSSOPermissions = %d, want 4", cfg.DefaultSSOPermissions)
	}
	if cfg.JellyfinHostname != "jellyfin.example" {
		t.Errorf("JellyfinHostname = %q, want jellyfin.example", cfg.JellyfinHostname)
	}
	if cfg.JellyfinPort != 9999 {
		t.Errorf("JellyfinPort = %d, want 9999", cfg.JellyfinPort)
	}
	if cfg.JellyfinURLBase != "/jf" {
		t.Errorf("JellyfinURLBase = %q, want /jf", cfg.JellyfinURLBase)
	}
	if !cfg.JellyfinUseSSL {
		t.Error("JellyfinUseSSL = false, want true")
	}
	if !cfg.JellyfinIsEmby {
		t.Error("JellyfinIsEmby = false, want true")
	}
	if cfg.PlexServerHostname != "plex.example" {
		t.Errorf("PlexServerHostname = %q, want plex.example", cfg.PlexServerHostname)
	}
	if cfg.PlexServerPort != 32401 {
		t.Errorf("PlexServerPort = %d, want 32401", cfg.PlexServerPort)
	}
	if !cfg.PlexServerUseSSL {
		t.Error("PlexServerUseSSL = false, want true")
	}
	if cfg.PlexServerToken != "server-token" {
		t.Errorf("PlexServerToken = %q, want server-token", cfg.PlexServerToken)
	}
	if cfg.AppURL != "https://castrarium.example" {
		t.Errorf("AppURL = %q, want https://castrarium.example", cfg.AppURL)
	}
	if cfg.SMTPHost != "smtp.example.com" {
		t.Errorf("SMTPHost = %q, want smtp.example.com", cfg.SMTPHost)
	}
	if cfg.SMTPPort != 2525 {
		t.Errorf("SMTPPort = %d, want 2525", cfg.SMTPPort)
	}
	if cfg.SMTPUsername != "smtpuser" {
		t.Errorf("SMTPUsername = %q, want smtpuser", cfg.SMTPUsername)
	}
	if cfg.SMTPPassword != "smtppass" {
		t.Errorf("SMTPPassword = %q, want smtppass", cfg.SMTPPassword)
	}
	if cfg.SMTPFrom != "noreply@castrarium.example" {
		t.Errorf("SMTPFrom = %q, want noreply@castrarium.example", cfg.SMTPFrom)
	}
	if cfg.TMDBAPIKey != "test-tmdb-key" {
		t.Errorf("TMDBAPIKey = %q, want test-tmdb-key", cfg.TMDBAPIKey)
	}
	if cfg.OMDBAPIKey != "test-omdb-key" {
		t.Errorf("OMDBAPIKey = %q, want test-omdb-key", cfg.OMDBAPIKey)
	}
	if cfg.RequestQuotaMovieLimit != 5 || cfg.RequestQuotaMovieDays != 14 {
		t.Errorf("RequestQuotaMovie = %d/%d days, want 5/14", cfg.RequestQuotaMovieLimit, cfg.RequestQuotaMovieDays)
	}
	if cfg.RequestQuotaTVLimit != 3 || cfg.RequestQuotaTVDays != 30 {
		t.Errorf("RequestQuotaTV = %d/%d days, want 3/30", cfg.RequestQuotaTVLimit, cfg.RequestQuotaTVDays)
	}
}

func TestLoad_InvalidRedisDB(t *testing.T) {
	t.Setenv("CASTRARIUM_REDIS_DB", "not-a-number")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with invalid CASTRARIUM_REDIS_DB: expected error, got nil")
	}
}

func TestLoad_InvalidSSOAutoCreateAccounts(t *testing.T) {
	t.Setenv("CASTRARIUM_SSO_AUTO_CREATE_ACCOUNTS", "not-a-bool")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with invalid CASTRARIUM_SSO_AUTO_CREATE_ACCOUNTS: expected error, got nil")
	}
}

func TestLoad_InvalidDefaultSSOPermissions(t *testing.T) {
	t.Setenv("CASTRARIUM_DEFAULT_SSO_PERMISSIONS", "not-a-number")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with invalid CASTRARIUM_DEFAULT_SSO_PERMISSIONS: expected error, got nil")
	}
}
