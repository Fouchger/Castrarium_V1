// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/routes/auth.ts (the POST /auth/jellyfin and Quick Connect handlers), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream accepts the Jellyfin/Emby server's connection details (hostname, port,
// urlBase, useSsl, serverType) in every login request body; Castrarium configures its one target
// server through its own config instead (JellyfinServerConfig, from internal/config -- the same
// stopgap pattern as Plex's MachineID) and never accepts a caller-supplied server to contact.
// This is a deliberate simplification, not a dropped feature: the login capability itself (local
// credential check against the real server, admin bootstrap + permanent API token minting,
// auto-create gated the same way as Plex, and Quick Connect) is fully reproduced.
package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/Fouchger/Castrarium/internal/db"
)

// ErrJellyfinNotAdmin is returned when the account bootstrapping Castrarium's first user isn't a
// Jellyfin/Emby-side administrator -- matches upstream's ApiErrorCode.NotAdmin.
var ErrJellyfinNotAdmin = errors.New("jellyfin account is not an administrator on its server")

// ErrJellyfinAccessDenied is returned for a successful Jellyfin/Emby login that doesn't match an
// existing Castrarium account and auto-creation is disabled.
var ErrJellyfinAccessDenied = errors.New("no castrarium account for this jellyfin user, and auto-create is disabled")

// ErrJellyfinEmailRequired is returned when creating a new Castrarium account from a Jellyfin/Emby
// login (bootstrap or auto-create) and no email was supplied -- Jellyfin accounts have no email
// of their own, unlike Plex, so one must come from the login request itself.
var ErrJellyfinEmailRequired = errors.New("an email address is required to create an account from this login")

// ErrQuickConnectDuringBootstrap is returned for a Quick Connect attempt while there are no users
// yet -- matches upstream: only plain username/password login can create the first admin.
var ErrQuickConnectDuringBootstrap = errors.New("quick connect cannot be used to create the first account; log in with a username and password")

// ErrQuickConnectNotSupported is returned when Quick Connect is attempted against a configured
// Emby server -- it's a Jellyfin-only feature.
var ErrQuickConnectNotSupported = errors.New("quick connect is only supported on Jellyfin servers, not Emby")

var quickConnectSecretPattern = regexp.MustCompile(`^[A-Fa-f0-9]{8,128}$`)

// JellyfinServerConfig identifies the single Jellyfin/Emby server Castrarium talks to.
type JellyfinServerConfig struct {
	Hostname string
	Port     int
	URLBase  string
	UseSSL   bool
	IsEmby   bool
	// BaseURLOverride, if set, is used verbatim instead of building a URL from the fields above --
	// for tests pointing at an httptest.Server. Production code must never set this.
	BaseURLOverride string
}

func (c JellyfinServerConfig) baseURL() string {
	if c.BaseURLOverride != "" {
		return c.BaseURLOverride
	}
	scheme := "http"
	if c.UseSSL {
		scheme = "https"
	}
	host := c.Hostname
	if c.Port != 0 {
		host = fmt.Sprintf("%s:%d", host, c.Port)
	}
	u := fmt.Sprintf("%s://%s", scheme, host)
	if c.URLBase != "" {
		u += "/" + trimSlashes(c.URLBase)
	}
	return u
}

// jellyfinAvatarURL (#336) builds a Jellyfin server's per-user image URL. Reachable by the
// browser only when the configured server is directly on the same network/host the browser can
// resolve -- Castrarium has no separate "public Jellyfin URL" config to prefer over this one, a
// disclosed simplification; the frontend falls back to generated initials if the image 404s.
func jellyfinAvatarURL(cfg JellyfinServerConfig, userID string) string {
	return cfg.baseURL() + "/Users/" + userID + "/Images/Primary"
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

// JellyfinLoginConfig gates account auto-creation -- the same AutoCreateAccounts/
// DefaultPermissions shape as PlexLoginConfig, deliberately: upstream reuses one "newPlexLogin"
// toggle for both providers, and Castrarium does too (see PlexLoginConfig's doc comment).
type JellyfinLoginConfig struct {
	AutoCreateAccounts bool
	DefaultPermissions int64
}

// LoginWithJellyfin authenticates username/password against the configured Jellyfin/Emby server.
// email is used only when creating a new Castrarium account (bootstrap or auto-create) --
// Jellyfin accounts have no email of their own. localPassword is optional: if set and a new
// account is created, it's also hashed and stored, so the account can later log in locally too
// (matches upstream's "Jellyfin accounts aren't pure-SSO" behavior).
func (s *Service) LoginWithJellyfin(ctx context.Context, username, password, email, localPassword, clientIP string, serverCfg JellyfinServerConfig, loginCfg JellyfinLoginConfig) (*db.User, string, error) {
	count, err := s.users.Count(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("counting users: %w", err)
	}
	bootstrap := count == 0

	deviceID := jellyfinDeviceIDFor(username)
	if bootstrap {
		deviceID = jellyfinAdminDeviceID()
	}

	client := NewJellyfinClient(serverCfg.baseURL(), "", deviceID, serverCfg.IsEmby)
	account, err := client.Login(ctx, username, password, clientIP)
	if err != nil {
		return nil, "", fmt.Errorf("jellyfin login failed: %w", err)
	}

	if bootstrap {
		return s.bootstrapJellyfinAdmin(ctx, account, email, localPassword, serverCfg, deviceID)
	}
	return s.resolveJellyfinUser(ctx, account, email, localPassword, serverCfg, loginCfg, deviceID)
}

func (s *Service) bootstrapJellyfinAdmin(ctx context.Context, account *JellyfinUser, email, localPassword string, serverCfg JellyfinServerConfig, deviceID string) (*db.User, string, error) {
	if !account.IsAdministrator {
		return nil, "", ErrJellyfinNotAdmin
	}
	if email == "" {
		return nil, "", ErrJellyfinEmailRequired
	}

	adminClient := NewJellyfinClient(serverCfg.baseURL(), account.AccessToken, deviceID, serverCfg.IsEmby)
	apiToken, err := adminClient.CreateAPIToken(ctx, "Castrarium")
	if err != nil {
		return nil, "", fmt.Errorf("minting admin api token: %w", err)
	}

	passwordHash, err := optionalPasswordHash(localPassword)
	if err != nil {
		return nil, "", err
	}

	user, err := s.users.CreateJellyfinUser(ctx, email, account.ID, deviceID, apiToken, jellyfinAvatarURL(serverCfg, account.ID), passwordHash, int64(PermissionAdmin))
	if err != nil {
		return nil, "", fmt.Errorf("creating admin user: %w", err)
	}

	sessionID, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("creating session: %w", err)
	}
	return user, sessionID, nil
}

func (s *Service) resolveJellyfinUser(ctx context.Context, account *JellyfinUser, email, localPassword string, serverCfg JellyfinServerConfig, loginCfg JellyfinLoginConfig, deviceID string) (*db.User, string, error) {
	user, err := s.users.GetByJellyfinUserID(ctx, account.ID)
	if err != nil && !errors.Is(err, db.ErrUserNotFound) {
		return nil, "", fmt.Errorf("looking up user by jellyfin id: %w", err)
	}

	if err == nil {
		if updateErr := s.users.UpdateJellyfinToken(ctx, user.ID, deviceID, account.AccessToken, jellyfinAvatarURL(serverCfg, account.ID)); updateErr != nil {
			return nil, "", fmt.Errorf("updating jellyfin token: %w", updateErr)
		}
	} else {
		if !loginCfg.AutoCreateAccounts {
			return nil, "", ErrJellyfinAccessDenied
		}
		if email == "" {
			return nil, "", ErrJellyfinEmailRequired
		}

		passwordHash, hashErr := optionalPasswordHash(localPassword)
		if hashErr != nil {
			return nil, "", hashErr
		}

		user, err = s.users.CreateJellyfinUser(ctx, email, account.ID, deviceID, account.AccessToken, jellyfinAvatarURL(serverCfg, account.ID), passwordHash, loginCfg.DefaultPermissions)
		if err != nil {
			return nil, "", fmt.Errorf("creating user: %w", err)
		}
	}

	sessionID, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("creating session: %w", err)
	}
	return user, sessionID, nil
}

func optionalPasswordHash(password string) (*string, error) {
	if password == "" {
		return nil, nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hashing local fallback password: %w", err)
	}
	return &hash, nil
}

// InitiateJellyfinQuickConnect starts a Quick Connect session against the configured server.
// Jellyfin-only (not Emby) and never usable to create the first account, matching upstream.
func (s *Service) InitiateJellyfinQuickConnect(ctx context.Context, serverCfg JellyfinServerConfig) (secret, code string, err error) {
	if serverCfg.IsEmby {
		return "", "", ErrQuickConnectNotSupported
	}
	count, err := s.users.Count(ctx)
	if err != nil {
		return "", "", fmt.Errorf("counting users: %w", err)
	}
	if count == 0 {
		return "", "", ErrQuickConnectDuringBootstrap
	}

	client := NewJellyfinClient(serverCfg.baseURL(), "", jellyfinAdminDeviceID(), false)
	return client.InitiateQuickConnect(ctx)
}

// CheckJellyfinQuickConnect polls whether secret has been approved yet.
func (s *Service) CheckJellyfinQuickConnect(ctx context.Context, secret string, serverCfg JellyfinServerConfig) (bool, error) {
	if !quickConnectSecretPattern.MatchString(secret) {
		return false, fmt.Errorf("invalid quick connect secret format")
	}
	client := NewJellyfinClient(serverCfg.baseURL(), "", jellyfinAdminDeviceID(), false)
	return client.CheckQuickConnect(ctx, secret)
}

// AuthenticateJellyfinQuickConnect completes a Quick Connect login once CheckJellyfinQuickConnect
// reports approved, resolving to a Castrarium account the same way plain Jellyfin login does.
func (s *Service) AuthenticateJellyfinQuickConnect(ctx context.Context, secret, email, localPassword string, serverCfg JellyfinServerConfig, loginCfg JellyfinLoginConfig) (*db.User, string, error) {
	if serverCfg.IsEmby {
		return nil, "", ErrQuickConnectNotSupported
	}
	if !quickConnectSecretPattern.MatchString(secret) {
		return nil, "", fmt.Errorf("invalid quick connect secret format")
	}

	deviceID := jellyfinAdminDeviceID()
	client := NewJellyfinClient(serverCfg.baseURL(), "", deviceID, false)
	account, err := client.AuthenticateQuickConnect(ctx, secret)
	if err != nil {
		return nil, "", fmt.Errorf("quick connect authentication failed: %w", err)
	}

	return s.resolveJellyfinUser(ctx, account, email, localPassword, serverCfg, loginCfg, deviceID)
}
