package qbittorrent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client is a minimal qBittorrent WebUI API client: just enough to log in
// and read/write application preferences (see GetAdvancedSettings and
// ApplyAdvancedSettings). It is not a general-purpose qBittorrent client.
type Client struct {
	baseURL    string
	httpClient *http.Client
	sidName    string
	sid        string
}

// NewClient returns a Client talking to qbittorrent's WebUI at baseURL
// (e.g. "http://gluetun:8080" — see docker-compose.yml's network_mode:
// service:gluetun on the qbittorrent service).
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Login authenticates against qbittorrent's WebUI, storing the session
// cookie for subsequent calls. qbittorrent rejects a login whose Referer
// doesn't match its own host (CSRF protection), so every request this
// client makes sets it to baseURL.
func (c *Client) Login(ctx context.Context, username, password string) error {
	form := url.Values{"username": {username}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.baseURL)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	for _, cookie := range resp.Cookies() {
		// Older qbittorrent versions name this cookie plain "SID"; newer
		// ones (confirmed against a real, running 5.x instance) name it
		// "QBT_SID_<port>" instead, to tell multiple WebUI instances
		// apart. Accept either, and remember the exact name so later
		// requests send it back under the name qbittorrent actually set —
		// resending it as "SID" when it isn't would get silently ignored,
		// exactly like a login that never happened.
		if cookie.Name == "SID" || strings.HasPrefix(cookie.Name, "QBT_SID_") {
			c.sidName = cookie.Name
			c.sid = cookie.Value
		}
	}
	if c.sid == "" {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI login rejected (check the WebUI username/password): %s", strings.TrimSpace(string(body)))
	}
	return nil
}

// GetPreferences fetches qbittorrent's full live preferences object. Must be
// called after a successful Login.
func (c *Client) GetPreferences(ctx context.Context) (map[string]interface{}, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v2/app/preferences", nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qbittorrent WebUI returned %s reading preferences", resp.Status)
	}

	var prefs map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&prefs); err != nil {
		return nil, fmt.Errorf("parsing qbittorrent preferences: %w", err)
	}
	return prefs, nil
}

// SetPreferences merges prefs into qbittorrent's live preferences (any key
// not included is left unchanged). Must be called after a successful
// Login.
func (c *Client) SetPreferences(ctx context.Context, prefs map[string]interface{}) error {
	encoded, err := json.Marshal(prefs)
	if err != nil {
		return fmt.Errorf("encoding preferences: %w", err)
	}

	form := url.Values{"json": {string(encoded)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/app/setPreferences", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s setting preferences: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) setAuth(req *http.Request) {
	req.Header.Set("Referer", c.baseURL)
	req.AddCookie(&http.Cookie{Name: c.sidName, Value: c.sid})
}

// Torrent is one row of qbittorrent's GET /api/v2/torrents/info response,
// trimmed to what the Movies module's Queue page shows, plus ContentPath --
// the absolute on-disk path of the torrent's content once finished (the
// downloaded file itself for a single-file torrent, or its root directory
// for a multi-file one), used by internal/mediaimport to hardlink a
// completed download into its root folder (see download_monitor.go).
type Torrent struct {
	Hash        string  `json:"hash"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Size        int64   `json:"size"`
	Progress    float64 `json:"progress"` // 0..1
	State       string  `json:"state"`    // qbittorrent's own state string, e.g. "downloading", "uploading", "pausedUP"
	ETA         int64   `json:"eta"`      // seconds, or a very large number if unknown
	ContentPath string  `json:"content_path"`
	// Ratio and SeedingTime back the share-limit engine (#390): qbittorrent's
	// own uploaded/downloaded ratio and total seconds spent seeding. -1 for
	// Ratio means "no data yet" (qbittorrent's own convention), matching how
	// -2 already means "use the global default" for a limit value elsewhere
	// in this package (see categories.go's RatioLimit).
	Ratio       float64 `json:"ratio"`
	SeedingTime int64   `json:"seeding_time"`
}

// SeedLimits overrides qbittorrent's own default seed ratio/time limits
// for one added torrent (#349, Prowlarr's per-indexer Seed Ratio/Seed
// Time): a zero value applies no override, same as AddTorrent/
// AddTorrentFile's pre-#349 behavior.
type SeedLimits struct {
	Ratio *float64
	// Time is minutes, qbittorrent's own seedingTimeLimit unit.
	Time *int
}

func (l SeedLimits) applyTo(form url.Values) {
	if l.Ratio != nil {
		form.Set("ratioLimit", strconv.FormatFloat(*l.Ratio, 'f', -1, 64))
	}
	if l.Time != nil {
		form.Set("seedingTimeLimit", strconv.Itoa(*l.Time))
	}
}

// AddTorrent sends a magnet link or .torrent URL to qbittorrent (the Go
// equivalent of Radarr's own "Grab" action), tagged with category so it
// lands in the matching save path from categories.json and so ListTorrents
// can find it again. Must be called after a successful Login.
//
// qbittorrent fetches downloadURL itself, with no session of its own -- a
// release from a login-gated indexer needs AddTorrentFile instead (#384).
func (c *Client) AddTorrent(ctx context.Context, downloadURL, category string) error {
	return c.AddTorrentWithSeedLimits(ctx, downloadURL, category, SeedLimits{})
}

// AddTorrentWithSeedLimits is AddTorrent plus limits, applied as the
// same-named form fields qbittorrent's own add-torrent API takes.
func (c *Client) AddTorrentWithSeedLimits(ctx context.Context, downloadURL, category string, limits SeedLimits) error {
	form := url.Values{"urls": {downloadURL}, "category": {category}}
	limits.applyTo(form)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/add", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s adding torrent: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// AddTorrentFile is AddTorrent's counterpart for a .torrent file's raw
// bytes rather than a URL for qbittorrent to fetch itself -- the download
// proxy's own path for a login-gated Cardigann indexer (#384): Castrarium
// fetches the file over the tracker's authenticated session, then hands
// qbittorrent the bytes directly instead of a URL it has no session to
// fetch. filename only needs a plausible name/extension; qbittorrent
// doesn't use it beyond the multipart part itself.
func (c *Client) AddTorrentFile(ctx context.Context, filename string, data []byte, category string) error {
	return c.AddTorrentFileWithSeedLimits(ctx, filename, data, category, SeedLimits{})
}

// AddTorrentFileWithSeedLimits is AddTorrentFile plus limits, same as
// AddTorrentWithSeedLimits.
func (c *Client) AddTorrentFileWithSeedLimits(ctx context.Context, filename string, data []byte, category string, limits SeedLimits) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("torrents", filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := w.WriteField("category", category); err != nil {
		return err
	}
	extra := url.Values{}
	limits.applyTo(extra)
	for name, vals := range extra {
		if err := w.WriteField(name, vals[0]); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/add", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s adding torrent file: %s", resp.Status, strings.TrimSpace(string(respBody)))
	}
	return nil
}

// AddTorrentFileAtPath is AddTorrentFile's cross-seed counterpart (#389):
// savepath points qbittorrent at a release it already has data for on
// disk (another tracker's torrent of the same release) instead of its
// category's normal download path, with Automatic Torrent Management
// turned off for this add so qbittorrent doesn't override it. When the
// file(s) already present there match this torrent's own hash, qbittorrent
// verifies and seeds them immediately instead of downloading — the same
// "inject, don't re-download" behavior cross-seed itself relies on.
func (c *Client) AddTorrentFileAtPath(ctx context.Context, filename string, data []byte, category, savepath string) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("torrents", filename)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := w.WriteField("category", category); err != nil {
		return err
	}
	if err := w.WriteField("savepath", savepath); err != nil {
		return err
	}
	if err := w.WriteField("autoTMM", "false"); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/add", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s adding torrent file at path: %s", resp.Status, strings.TrimSpace(string(respBody)))
	}
	return nil
}

// AddTorrentAtPath is AddTorrentFileAtPath's counterpart for a magnet link
// or .torrent URL qbittorrent fetches itself, for cross-seeding against a
// plain Torznab indexer (no session needed, unlike a login-gated Cardigann
// one — see AddTorrentFileAtPath's own doc comment on why that one exists).
func (c *Client) AddTorrentAtPath(ctx context.Context, downloadURL, category, savepath string) error {
	form := url.Values{
		"urls":     {downloadURL},
		"category": {category},
		"savepath": {savepath},
		"autoTMM":  {"false"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/add", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s adding torrent at path: %s", resp.Status, strings.TrimSpace(string(respBody)))
	}
	return nil
}

// PauseTorrent pauses one torrent -- the share-limit engine's (#390) action
// for a tracker_rules row whose share_limit_action is "pause" once a
// torrent crosses its ratio/seeding-time limit. qbittorrent 5 renamed this
// action internally to "stop" (see download_monitor.go's own note on
// pausedUP/stoppedUP), but kept /api/v2/torrents/pause as a working alias,
// so this endpoint stays compatible with both.
func (c *Client) PauseTorrent(ctx context.Context, hash string) error {
	return c.torrentAction(ctx, "pause", hash)
}

// DeleteTorrent removes one torrent -- the share-limit engine's (#390)
// action for a tracker_rules row whose share_limit_action is "remove".
// deleteFiles also removes its data from disk; false leaves it in place
// (e.g. when a cross-seeded copy elsewhere still needs it -- see
// internal/grabber's own share-limit engine).
func (c *Client) DeleteTorrent(ctx context.Context, hash string, deleteFiles bool) error {
	form := url.Values{"hashes": {hash}, "deleteFiles": {strconv.FormatBool(deleteFiles)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/delete", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s deleting torrent: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) torrentAction(ctx context.Context, action, hash string) error {
	form := url.Values{"hashes": {hash}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/"+action, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s on torrents/%s: %s", resp.Status, action, strings.TrimSpace(string(body)))
	}
	return nil
}

// SetTorrentLocation moves a torrent's save path (POST
// /api/v2/torrents/setLocation) -- #392's way of pointing qbittorrent at
// the library folder a finished download (or a since-renamed file) was
// hardlinked/copied into, instead of leaving it watching the original
// download-folder path. qbittorrent verifies whatever it finds at the new
// location against the torrent's own hash; when the file already present
// there matches (as it does here -- see RenameTorrentFile's own doc
// comment on why), it adopts it in place with no re-download.
func (c *Client) SetTorrentLocation(ctx context.Context, hash, newPath string) error {
	form := url.Values{"hashes": {hash}, "location": {newPath}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/setLocation", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s setting torrent location: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// RenameTorrentFile renames one file within a torrent (POST
// /api/v2/torrents/renameFile) -- #392's other half of keeping qbittorrent
// pointed at the right file: oldPath/newPath are relative to the torrent's
// *current* save path (so call this before SetTorrentLocation, while the
// torrent is still at its original download-folder location). Safe to call
// even though internal/mediaimport has already placed an identically
// named copy in the library folder: this only renames qbittorrent's own
// tracked file in its current, still-separate location (a hardlink's
// sibling, or an independent copy -- either way, renaming one doesn't
// touch the other) -- it doesn't touch the library copy at all. Only
// meaningful for a single-file torrent; a season pack's multiple files
// are left alone, matching internal/mediaimport's own single-file
// assumption.
func (c *Client) RenameTorrentFile(ctx context.Context, hash, oldPath, newPath string) error {
	form := url.Values{"hash": {hash}, "oldPath": {oldPath}, "newPath": {newPath}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/renameFile", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s renaming torrent file: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// ListTorrents returns torrents in category (empty for all), the Go
// equivalent of Radarr's own Activity > Queue reading live from the
// download client rather than tracking its own copy of download state.
// Must be called after a successful Login.
func (c *Client) ListTorrents(ctx context.Context, category string) ([]Torrent, error) {
	q := url.Values{}
	if category != "" {
		q.Set("category", category)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v2/torrents/info?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qbittorrent WebUI returned %s listing torrents", resp.Status)
	}

	var torrents []Torrent
	if err := json.NewDecoder(resp.Body).Decode(&torrents); err != nil {
		return nil, fmt.Errorf("parsing qbittorrent torrent list: %w", err)
	}
	return torrents, nil
}

// SetTorrentCategory moves a torrent to a different category — used to move
// a grabbed torrent from its "-download" category to its "-complete" one
// once it finishes, the same category split categories.json already sets up
// separate save paths for. Must be called after a successful Login.
func (c *Client) SetTorrentCategory(ctx context.Context, hash, category string) error {
	form := url.Values{"hashes": {hash}, "category": {category}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v2/torrents/setCategory", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("qbittorrent WebUI returned %s setting torrent category: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// GetAdvancedSettings logs into qbittorrent's WebUI at baseURL and reads
// back its live preferences. Falls back to DefaultAdvancedSettings
// (unchanged) if qbittorrent can't currently be reached — e.g. the
// container isn't running yet — rather than failing the whole settings
// page load.
func GetAdvancedSettings(ctx context.Context, baseURL, username, password string) AdvancedSettings {
	defaults := DefaultAdvancedSettings()

	client := NewClient(baseURL)
	if err := client.Login(ctx, username, password); err != nil {
		return defaults
	}
	prefs, err := client.GetPreferences(ctx)
	if err != nil {
		return defaults
	}
	return fromPreferences(prefs, defaults)
}

// ApplyAdvancedSettings logs into qbittorrent's WebUI at baseURL and pushes
// s into its live preferences. qbittorrent must already be running and
// reachable — unlike SetWebUICredentials, there's no file to pre-seed here.
func ApplyAdvancedSettings(ctx context.Context, baseURL, username, password string, s AdvancedSettings) error {
	client := NewClient(baseURL)
	if err := client.Login(ctx, username, password); err != nil {
		return err
	}
	return client.SetPreferences(ctx, s.toPreferences())
}
