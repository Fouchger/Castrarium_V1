// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/api/plextv.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the calls Plex SSO login (#26), admin-managed account import (#29), and
// watchlist sync (#48, see plex_watchlist.go) need are ported (GetUser, CheckUserAccess,
// GetUsersWithServerAccess -- the latter two share one GET /api/users response, parsed once).
// TypeScript class + axios client -> a Go struct using net/http, encoding/json for the JSON
// endpoints and encoding/xml for the XML one (Plex's /api/* endpoints return XML, confirmed by
// reading the upstream file -- not guessed).
package auth

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
)

// DefaultPlexBaseURL is Plex.tv's real API host, used in production.
const DefaultPlexBaseURL = "https://plex.tv"

// DefaultPlexDiscoverBaseURL is the separate host Plex's watchlist endpoints live on (#48) --
// confirmed by reading plextv.ts, not guessed; plex.tv itself doesn't serve these.
const DefaultPlexDiscoverBaseURL = "https://discover.provider.plex.tv"

// PlexUser is the account Plex.tv returns for a given auth token.
type PlexUser struct {
	ID        int
	UUID      string
	Email     string
	Username  string
	Title     string
	Thumb     string
	AuthToken string
}

// PlexClient talks to Plex.tv on behalf of a single Plex auth token -- mirroring upstream's
// per-token PlexTvAPI instances (one for the logging-in user's token, a separate one for the
// admin's own token when checking server access).
type PlexClient struct {
	baseURL         string
	discoverBaseURL string
	token           string
	httpClient      *http.Client
}

// NewPlexClient builds a PlexClient against the real Plex.tv.
func NewPlexClient(token string) *PlexClient {
	return NewPlexClientWithBaseURL(DefaultPlexBaseURL, token)
}

// NewPlexClientWithBaseURL builds a PlexClient against baseURL -- exported so other packages'
// tests can point it at a fake Plex.tv (httptest.Server) without needing a real one. Its
// discover (watchlist) host still defaults to the real DefaultPlexDiscoverBaseURL; use
// NewPlexClientWithBaseURLs to override both for a watchlist test.
func NewPlexClientWithBaseURL(baseURL, token string) *PlexClient {
	return NewPlexClientWithBaseURLs(baseURL, DefaultPlexDiscoverBaseURL, token)
}

// NewPlexClientWithBaseURLs builds a PlexClient against baseURL and discoverBaseURL
// independently -- for tests that need to fake both Plex.tv itself and its separate discover
// (watchlist) host.
func NewPlexClientWithBaseURLs(baseURL, discoverBaseURL, token string) *PlexClient {
	return &PlexClient{baseURL: baseURL, discoverBaseURL: discoverBaseURL, token: token, httpClient: http.DefaultClient}
}

type plexAccountResponse struct {
	User struct {
		ID       int    `json:"id"`
		UUID     string `json:"uuid"`
		Email    string `json:"email"`
		Username string `json:"username"`
		Title    string `json:"title"`
		Thumb    string `json:"thumb"`
	} `json:"user"`
}

// GetUser exchanges the client's token for the Plex account it belongs to.
// GET /users/account.json -- JSON.
func (c *PlexClient) GetUser(ctx context.Context) (*PlexUser, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/users/account.json", "application/json")
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("invalid auth token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("invalid auth token: plex.tv returned status %d", resp.StatusCode)
	}

	var body plexAccountResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("invalid auth token: decoding response: %w", err)
	}

	return &PlexUser{
		ID:        body.User.ID,
		UUID:      body.User.UUID,
		Email:     body.User.Email,
		Username:  body.User.Username,
		Title:     body.User.Title,
		Thumb:     body.User.Thumb,
		AuthToken: c.token,
	}, nil
}

type plexUsersXML struct {
	XMLName xml.Name      `xml:"MediaContainer"`
	Users   []plexUserXML `xml:"User"`
}

type plexUserXML struct {
	ID       string          `xml:"id,attr"`
	Username string          `xml:"username,attr"`
	Email    string          `xml:"email,attr"`
	Thumb    string          `xml:"thumb,attr"`
	Servers  []plexServerXML `xml:"Server"`
}

type plexServerXML struct {
	MachineIdentifier string `xml:"machineIdentifier,attr"`
}

// PlexServerUser is one account sharing access to the admin's Plex server, as returned by
// GetUsersWithServerAccess -- used by bulk user import (#29), where Castrarium needs every
// shared account's identity, not just a single yes/no access check.
type PlexServerUser struct {
	ID       int
	Email    string
	Username string
	Thumb    string
}

// GetUsersWithServerAccess lists every Plex account with sharing access to the server identified
// by machineID, using the admin's own token (the client this method is called on).
// GET /api/users -- XML, not JSON (verified by reading the upstream client, not assumed). Unlike
// CheckUserAccess, this returns real errors rather than failing closed -- #29's bulk import needs
// to distinguish "no users" from "couldn't reach plex.tv."
func (c *PlexClient) GetUsersWithServerAccess(ctx context.Context, machineID string) ([]PlexServerUser, error) {
	if machineID == "" {
		return nil, nil
	}

	req, err := c.newRequest(ctx, http.MethodGet, "/api/users", "")
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("listing plex server users: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing plex server users: plex.tv returned status %d", resp.StatusCode)
	}

	var body plexUsersXML
	if err := xml.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("listing plex server users: decoding response: %w", err)
	}

	var users []PlexServerUser
	for _, u := range body.Users {
		hasAccess := false
		for _, s := range u.Servers {
			if s.MachineIdentifier == machineID {
				hasAccess = true
				break
			}
		}
		if !hasAccess {
			continue
		}

		id, err := strconv.Atoi(u.ID)
		if err != nil {
			continue
		}
		users = append(users, PlexServerUser{ID: id, Email: u.Email, Username: u.Username, Thumb: u.Thumb})
	}

	return users, nil
}

// CheckUserAccess reports whether the Plex account userID has sharing access to the server
// identified by machineID, using the admin's own token (the client this method is called on).
// Matches upstream exactly in one respect worth preserving: every failure (network error, bad
// XML, no match) reports false, never an error -- "no access" is the fail-closed default.
func (c *PlexClient) CheckUserAccess(ctx context.Context, userID int, machineID string) bool {
	users, err := c.GetUsersWithServerAccess(ctx, machineID)
	if err != nil {
		return false
	}
	for _, u := range users {
		if u.ID == userID {
			return true
		}
	}
	return false
}

func (c *PlexClient) newRequest(ctx context.Context, method, path, accept string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("building plex.tv request: %w", err)
	}
	req.Header.Set("X-Plex-Token", c.token)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	return req, nil
}
