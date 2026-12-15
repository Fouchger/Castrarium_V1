package config

import "testing"

func TestLoad_Defaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr default = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.RedisDB != 0 {
		t.Errorf("RedisDB default = %d, want 0", cfg.RedisDB)
	}
}

func TestLoad_EnvOverrides(t *testing.T) {
	t.Setenv("CASTRARIUM_HTTP_ADDR", ":9090")
	t.Setenv("CASTRARIUM_DATABASE_URL", "postgres://example/db")
	t.Setenv("CASTRARIUM_REDIS_ADDR", "redis.example:6379")
	t.Setenv("CASTRARIUM_REDIS_DB", "3")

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
	if cfg.RedisAddr != "redis.example:6379" {
		t.Errorf("RedisAddr = %q, want redis.example:6379", cfg.RedisAddr)
	}
	if cfg.RedisDB != 3 {
		t.Errorf("RedisDB = %d, want 3", cfg.RedisDB)
	}
}

func TestLoad_InvalidRedisDB(t *testing.T) {
	t.Setenv("CASTRARIUM_REDIS_DB", "not-a-number")

	if _, err := Load(); err == nil {
		t.Fatal("Load() with invalid CASTRARIUM_REDIS_DB: expected error, got nil")
	}
}
