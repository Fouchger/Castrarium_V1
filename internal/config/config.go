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
}

// Load reads Config from the environment, applying local-dev defaults for anything unset.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr: getEnv("CASTRARIUM_HTTP_ADDR", ":8080"),
		// Ports 5433/6380, not the Postgres/Redis defaults: this machine may run other
		// Castrarium-family projects' own Postgres/Redis on the standard ports (see
		// deploy/docker/docker-compose.dev.yml) -- never change these back to 5432/6379
		// without checking that's actually safe on the machine running them.
		DatabaseURL: getEnv("CASTRARIUM_DATABASE_URL", "postgres://castrarium:castrarium@localhost:5433/castrarium?sslmode=disable"),
		RedisAddr:   getEnv("CASTRARIUM_REDIS_ADDR", "localhost:6380"),
	}

	redisDB, err := getEnvInt("CASTRARIUM_REDIS_DB", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.RedisDB = redisDB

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
