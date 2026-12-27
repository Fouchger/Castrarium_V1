// Indexer Proxies (#349/#211): Prowlarr's Settings > Indexers > Proxies.
// A proxy is named and opts in an indexer by sharing one of its tags
// (indexers.tags, the same tagging an indexer already has) -- for an
// indexer whose Cloudflare IP-reputation score blocks every datacenter
// egress IP regardless of browser-fingerprint stealth (#211), pointing it
// at a residential/mobile-carrier-reputation proxy is the only fix, same
// as upstream Prowlarr and Jackett.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexerproxy"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// indexerProxyBody is the request shape for creating/updating a proxy --
// the same fields as db.IndexerProxy, minus the server-assigned id and
// timestamps.
type indexerProxyBody struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	Tags     []string `json:"tags"`
}

func (b indexerProxyBody) validate() string {
	if strings.TrimSpace(b.Name) == "" {
		return "A name is required."
	}
	switch indexerproxy.Type(b.Type) {
	case indexerproxy.TypeHTTP, indexerproxy.TypeSocks5:
	default:
		return "Type must be http or socks5."
	}
	if strings.TrimSpace(b.Host) == "" {
		return "A host is required."
	}
	if b.Port <= 0 || b.Port > 65535 {
		return "Port must be between 1 and 65535."
	}
	return ""
}

func (b indexerProxyBody) toProxy() db.IndexerProxy {
	return db.IndexerProxy{
		Name: b.Name, Type: b.Type, Host: b.Host, Port: b.Port,
		Username: b.Username, Password: b.Password, Tags: b.Tags,
	}
}

// handleListIndexerProxies implements GET /api/v1/indexerproxy.
func (s *Server) handleListIndexerProxies(w http.ResponseWriter, r *http.Request) {
	proxies, err := db.ListIndexerProxies(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to list indexer proxies.")
		return
	}
	writeJSON(w, http.StatusOK, proxies)
}

// handleGetIndexerProxy implements GET /api/v1/indexerproxy/{id}.
func (s *Server) handleGetIndexerProxy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid proxy id.")
		return
	}
	p, err := db.GetIndexerProxy(r.Context(), s.DB, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer proxy not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to load indexer proxy.")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// handleCreateIndexerProxy implements POST /api/v1/indexerproxy.
func (s *Server) handleCreateIndexerProxy(w http.ResponseWriter, r *http.Request) {
	var body indexerProxyBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	p, err := db.CreateIndexerProxy(r.Context(), s.DB, body.toProxy())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create indexer proxy.")
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// handleUpdateIndexerProxy implements PUT /api/v1/indexerproxy/{id}.
func (s *Server) handleUpdateIndexerProxy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid proxy id.")
		return
	}
	var body indexerProxyBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	p, err := db.UpdateIndexerProxy(r.Context(), s.DB, id, body.toProxy())
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer proxy not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to update indexer proxy.")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// handleDeleteIndexerProxy implements DELETE /api/v1/indexerproxy/{id}.
func (s *Server) handleDeleteIndexerProxy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid proxy id.")
		return
	}
	if err := db.DeleteIndexerProxy(r.Context(), s.DB, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer proxy not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete indexer proxy.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resolveIndexerProxy is db.ResolveIndexerProxyConfig, named to match this
// package's other resolve*/handle* helpers.
func resolveIndexerProxy(ctx context.Context, pool *pgxpool.Pool, ix db.Indexer) (*indexerproxy.Config, error) {
	return db.ResolveIndexerProxyConfig(ctx, pool, ix)
}

// proxiedClient builds the *http.Client Search/SearchWithLogin take,
// routed through proxy -- or nil (meaning "default, direct client") when
// proxy is nil, matching their own existing nil-client behavior from
// before #349.
func proxiedClient(proxy *indexerproxy.Config) (*http.Client, error) {
	if proxy == nil {
		return nil, nil
	}
	transport, err := proxy.Transport()
	if err != nil {
		return nil, err
	}
	return &http.Client{Timeout: cardigann.DefaultTimeout, Transport: transport}, nil
}
