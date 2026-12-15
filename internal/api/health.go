// Package api holds Castrarium's REST API handlers, consumed by web/. One file/subpackage per
// resource area as the domains in internal/ grow; this file is just the health check.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// HealthChecker reports whether Castrarium's dependencies are reachable.
type HealthChecker struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
}

type healthResponse struct {
	Status   string `json:"status"`
	Postgres string `json:"postgres"`
	Redis    string `json:"redis"`
}

// ServeHTTP responds 200 with per-dependency status when everything is reachable, 503 otherwise.
func (h *HealthChecker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := healthResponse{Status: "ok", Postgres: "ok", Redis: "ok"}
	healthy := true

	if err := h.DB.Ping(ctx); err != nil {
		resp.Postgres = err.Error()
		healthy = false
	}
	if err := h.Redis.Ping(ctx).Err(); err != nil {
		resp.Redis = err.Error()
		healthy = false
	}

	if !healthy {
		resp.Status = "unavailable"
		w.WriteHeader(http.StatusServiceUnavailable)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
