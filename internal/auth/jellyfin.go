// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/api/jellyfin.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications (updated for #29, bulk user import): also ports getUsers() as GetUsers, needed to
// list the configured server's accounts for import -- otherwise unchanged from #27's port.
// Identifies itself to Jellyfin/Emby servers as "Castrarium", never "Seerr" --
// the Authorization header's Client/Device fields, and the device id upstream calls "BOT_seerr",
// are Castrarium's own identity, not copied verbatim from upstream. The exact four-way error
// classification upstream makes on a failed login (InvalidCredentials/InvalidUrl/
// ConnectionError, with a retry-without-X-Forwarded-For step in between) is simplified to two
// cases here (invalid credentials vs. everything else) -- the retry behavior itself, which is
// functionally important (some servers reject the forwarded-for header outright), is kept;
// only the distinct error *codes* for the no-response sub-cases are not, since nothing in
// Castrarium branches on that distinction yet.
package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// castrariumAppVersion is sent in the Jellyfin/Emby Authorization header's Version field.
const castrariumAppVersion = "0.1.0"

// jellyfinAdminDeviceID and jellyfinDeviceIDFor mirror upstream's "BOT_seerr"/"BOT_seerr_<user>"
// device id scheme, under Castrarium's own name.
func jellyfinAdminDeviceID() string {
	return base64.StdEncoding.EncodeToString([]byte("BOT_castrarium"))
}

func jellyfinDeviceIDFor(username string) string {
	return base64.StdEncoding.EncodeToString([]byte("BOT_castrarium_" + username))
}

// ErrJellyfinInvalidCredentials is returned when the Jellyfin/Emby server itself rejects the
// username/password (its own 401), not a Castrarium-side decision.
var ErrJellyfinInvalidCredentials = errors.New("jellyfin server rejected the credentials")

// JellyfinUser is the account a successful Jellyfin/Emby login or Quick Connect resolves to.
// Jellyfin accounts have no email address -- unlike Plex, one must be supplied separately by
// whoever is logging in, for the cases that need one (see jellyfin_login.go).
type JellyfinUser struct {
	ID              string
	Name            string
	ServerID        string
	ServerName      string
	IsAdministrator bool
	AccessToken     string
}

// JellyfinClient talks to a single, already-configured Jellyfin/Emby server.
type JellyfinClient struct {
	baseURL    string // scheme://host:port/urlBase, fully formed by the caller
	authToken  string
	deviceID   string
	isEmby     bool
	httpClient *http.Client
}

// NewJellyfinClient builds a JellyfinClient. authToken may be empty (e.g. for the initial login
// call, before a token exists).
func NewJellyfinClient(baseURL, authToken, deviceID string, isEmby bool) *JellyfinClient {
	return &JellyfinClient{
		baseURL:    baseURL,
		authToken:  authToken,
		deviceID:   deviceID,
		isEmby:     isEmby,
		httpClient: http.DefaultClient,
	}
}

func (c *JellyfinClient) authorizationHeader() string {
	version := castrariumAppVersion
	if c.isEmby {
		// Matches a real, code-level branch in upstream, not a cosmetic choice -- Emby expects
		// this exact hardcoded version string regardless of the calling app's own version.
		version = "1.0.0"
	}

	h := fmt.Sprintf(`MediaBrowser Client="Castrarium", Device="Castrarium", DeviceId="%s", Version="%s"`, c.deviceID, version)
	if c.authToken != "" {
		h += fmt.Sprintf(`, Token="%s"`, c.authToken)
	}
	return h
}

type jellyfinLoginResponse struct {
	User struct {
		Name       string `json:"Name"`
		ServerID   string `json:"ServerId"`
		ServerName string `json:"ServerName"`
		ID         string `json:"Id"`
		Policy     struct {
			IsAdministrator bool `json:"IsAdministrator"`
		} `json:"Policy"`
	} `json:"User"`
	AccessToken string `json:"AccessToken"`
}

func (r jellyfinLoginResponse) toUser() *JellyfinUser {
	return &JellyfinUser{
		ID:              r.User.ID,
		Name:            r.User.Name,
		ServerID:        r.User.ServerID,
		ServerName:      r.User.ServerName,
		IsAdministrator: r.User.Policy.IsAdministrator,
		AccessToken:     r.AccessToken,
	}
}

// Login authenticates username/password against the Jellyfin/Emby server. clientIP, if non-empty,
// is sent as X-Forwarded-For; on any non-401 failure the request is retried once without that
// header (some servers reject it outright), matching upstream's fallback behavior.
// POST /Users/AuthenticateByName.
func (c *JellyfinClient) Login(ctx context.Context, username, password, clientIP string) (*JellyfinUser, error) {
	body, err := json.Marshal(map[string]string{"Username": username, "Pw": password})
	if err != nil {
		return nil, fmt.Errorf("encoding login request: %w", err)
	}

	user, err := c.authenticateByName(ctx, body, clientIP)
	if err == nil {
		return user, nil
	}
	if errors.Is(err, ErrJellyfinInvalidCredentials) {
		return nil, err
	}

	// Retry once without X-Forwarded-For.
	user, retryErr := c.authenticateByName(ctx, body, "")
	if retryErr != nil {
		return nil, fmt.Errorf("jellyfin login failed (after retry without X-Forwarded-For): %w", retryErr)
	}
	return user, nil
}

func (c *JellyfinClient) authenticateByName(ctx context.Context, body []byte, clientIP string) (*JellyfinUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/Users/AuthenticateByName", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.authorizationHeader())
	if clientIP != "" {
		req.Header.Set("X-Forwarded-For", clientIP)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting jellyfin server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrJellyfinInvalidCredentials
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jellyfin server returned status %d", resp.StatusCode)
	}

	var parsed jellyfinLoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decoding login response: %w", err)
	}
	return parsed.toUser(), nil
}

type jellyfinQuickConnectInit struct {
	Secret string `json:"Secret"`
	Code   string `json:"Code"`
}

// InitiateQuickConnect starts a Quick Connect session. POST /QuickConnect/Initiate.
// Code is shown to the user inside the Jellyfin/Emby app on another device; Secret is polled
// with CheckQuickConnect/AuthenticateQuickConnect by this client.
func (c *JellyfinClient) InitiateQuickConnect(ctx context.Context) (secret, code string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/QuickConnect/Initiate", nil)
	if err != nil {
		return "", "", fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", c.authorizationHeader())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("contacting jellyfin server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("jellyfin server returned status %d", resp.StatusCode)
	}

	var parsed jellyfinQuickConnectInit
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", "", fmt.Errorf("decoding quick connect response: %w", err)
	}
	return parsed.Secret, parsed.Code, nil
}

// CheckQuickConnect reports whether the user has approved the Quick Connect request for secret
// inside the Jellyfin/Emby app yet. GET /QuickConnect/Connect?secret=....
func (c *JellyfinClient) CheckQuickConnect(ctx context.Context, secret string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/QuickConnect/Connect?secret="+secret, nil)
	if err != nil {
		return false, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", c.authorizationHeader())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("contacting jellyfin server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("jellyfin server returned status %d", resp.StatusCode)
	}

	var parsed struct {
		Authenticated bool `json:"Authenticated"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return false, fmt.Errorf("decoding quick connect status: %w", err)
	}
	return parsed.Authenticated, nil
}

// AuthenticateQuickConnect completes a Quick Connect login once CheckQuickConnect reports
// authenticated. POST /Users/AuthenticateWithQuickConnect.
func (c *JellyfinClient) AuthenticateQuickConnect(ctx context.Context, secret string) (*JellyfinUser, error) {
	body, err := json.Marshal(map[string]string{"Secret": secret})
	if err != nil {
		return nil, fmt.Errorf("encoding request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/Users/AuthenticateWithQuickConnect", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.authorizationHeader())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting jellyfin server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrJellyfinInvalidCredentials
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jellyfin server returned status %d", resp.StatusCode)
	}

	var parsed jellyfinLoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decoding login response: %w", err)
	}
	return parsed.toUser(), nil
}

// CreateAPIToken mints a permanent API key on the Jellyfin/Emby server, named appName (always
// "Castrarium" in practice -- never "Seerr"). Two-step, matching upstream exactly: the creating
// request doesn't return the key's value, so it's retrieved via a follow-up list call.
// POST /Auth/Keys?App=..., then GET /Auth/Keys.
func (c *JellyfinClient) CreateAPIToken(ctx context.Context, appName string) (string, error) {
	createReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/Auth/Keys?App="+appName, nil)
	if err != nil {
		return "", fmt.Errorf("building request: %w", err)
	}
	createReq.Header.Set("Authorization", c.authorizationHeader())

	createResp, err := c.httpClient.Do(createReq)
	if err != nil {
		return "", fmt.Errorf("creating api key: %w", err)
	}
	createResp.Body.Close()
	if createResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("jellyfin server returned status %d creating api key", createResp.StatusCode)
	}

	listReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/Auth/Keys", nil)
	if err != nil {
		return "", fmt.Errorf("building request: %w", err)
	}
	listReq.Header.Set("Authorization", c.authorizationHeader())

	listResp, err := c.httpClient.Do(listReq)
	if err != nil {
		return "", fmt.Errorf("listing api keys: %w", err)
	}
	defer listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("jellyfin server returned status %d listing api keys", listResp.StatusCode)
	}

	var parsed struct {
		Items []struct {
			AppName     string `json:"AppName"`
			AccessToken string `json:"AccessToken"`
		} `json:"Items"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("decoding api key list: %w", err)
	}

	for i := len(parsed.Items) - 1; i >= 0; i-- {
		if parsed.Items[i].AppName == appName {
			return parsed.Items[i].AccessToken, nil
		}
	}
	return "", fmt.Errorf("no api key named %q found after creating it", appName)
}

// JellyfinServerUser is one account on the configured Jellyfin/Emby server, as returned by
// GetUsers -- used by bulk user import (#29).
type JellyfinServerUser struct {
	ID              string
	Name            string
	IsAdministrator bool
}

// GetUsers lists every account on the configured Jellyfin/Emby server, using the client's own
// stored admin credentials. GET /Users -- JSON (confirmed by reading server/api/jellyfin.ts's
// own getUsers(), not assumed).
func (c *JellyfinClient) GetUsers(ctx context.Context) ([]JellyfinServerUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/Users", nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", c.authorizationHeader())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("listing jellyfin users: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jellyfin server returned status %d listing users", resp.StatusCode)
	}

	var parsed []struct {
		ID     string `json:"Id"`
		Name   string `json:"Name"`
		Policy struct {
			IsAdministrator bool `json:"IsAdministrator"`
		} `json:"Policy"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decoding jellyfin user list: %w", err)
	}

	users := make([]JellyfinServerUser, len(parsed))
	for i, u := range parsed {
		users[i] = JellyfinServerUser{ID: u.ID, Name: u.Name, IsAdministrator: u.Policy.IsAdministrator}
	}
	return users, nil
}
