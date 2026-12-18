// Original Castrarium work -- not a port. Shared HTTP plumbing for RadarrClient/SonarrClient
// (both talk to Radarr/Sonarr's near-identical v3 API conventions: an X-Api-Key header, JSON
// bodies) and the base-URL builder every caller uses to turn a configured server's connection
// fields into the URL these clients are constructed with.
package mediaservers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// ServerConfig identifies one external Radarr/Sonarr server's connection details -- the fields
// db.RadarrServer/db.SonarrServer persist, without this package needing to import internal/db
// (callers pass these in directly).
type ServerConfig struct {
	Hostname string
	Port     int
	UseSSL   bool
	URLBase  string
	APIKey   string
}

// BaseURL builds the scheme://host:port[/urlBase] RadarrClient/SonarrClient are constructed
// with.
func (c ServerConfig) BaseURL() string {
	scheme := "http"
	if c.UseSSL {
		scheme = "https"
	}
	u := fmt.Sprintf("%s://%s:%d", scheme, c.Hostname, c.Port)
	if trimmed := trimSlashes(c.URLBase); trimmed != "" {
		u += "/" + trimmed
	}
	return u
}

func trimSlashes(s string) string {
	for len(s) > 0 && s[0] == '/' {
		s = s[1:]
	}
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// httpDoer is the shared request/response plumbing RadarrClient and SonarrClient both use.
type httpDoer struct {
	client *http.Client
}

func newHTTPDoer() *httpDoer {
	return &httpDoer{client: http.DefaultClient}
}

func (d *httpDoer) get(ctx context.Context, baseURL, path, apiKey string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	return d.do(req, apiKey)
}

func (d *httpDoer) post(ctx context.Context, baseURL, path, apiKey string, payload any) ([]byte, error) {
	return d.send(ctx, http.MethodPost, baseURL, path, apiKey, payload)
}

func (d *httpDoer) put(ctx context.Context, baseURL, path, apiKey string, payload any) ([]byte, error) {
	return d.send(ctx, http.MethodPut, baseURL, path, apiKey, payload)
}

func (d *httpDoer) delete(ctx context.Context, baseURL, path, apiKey string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	_, err = d.do(req, apiKey)
	return err
}

func (d *httpDoer) send(ctx context.Context, method, baseURL, path, apiKey string, payload any) ([]byte, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encoding request body: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return d.do(req, apiKey)
}

func (d *httpDoer) do(req *http.Request, apiKey string) ([]byte, error) {
	req.Header.Set("X-Api-Key", apiKey)

	resp, err := d.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling server: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("server returned status %d", resp.StatusCode)
	}
	return body, nil
}
