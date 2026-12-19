// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/entity/User.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: TypeORM entity translated to a Go struct + pgx repository; adapted to
// Castrarium's own stack -- sessions live in Redis (internal/cache), not as a column here;
// locale/avatar/quota fields belonging to the later request-approval workflow are left out; the
// field-level JSON exclusion below is Castrarium's own equivalent of upstream's User.filteredFields.
package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserType identifies how a user authenticates. Only UserTypeLocal is in active use until the
// Plex/Jellyfin SSO issues land.
type UserType string

const (
	UserTypeLocal    UserType = "local"
	UserTypePlex     UserType = "plex"
	UserTypeJellyfin UserType = "jellyfin"
)

// User is Castrarium's account record. PasswordHash, PlexToken, and JellyfinAuthToken are
// excluded from JSON by construction (json:"-"), so no HTTP handler can accidentally leak them
// by marshaling a User directly -- the same guarantee upstream's User.filteredFields gives, done
// here at compile time instead of as a runtime allowlist.
type User struct {
	ID                     int64      `json:"id"`
	Email                  string     `json:"email"`
	Username               *string    `json:"username,omitempty"`
	PasswordHash           *string    `json:"-"`
	UserType               UserType   `json:"userType"`
	Permissions            int64      `json:"permissions"`
	PlexID                 *string    `json:"plexId,omitempty"`
	PlexToken              *string    `json:"-"`
	JellyfinUserID         *string    `json:"jellyfinUserId,omitempty"`
	JellyfinDeviceID       *string    `json:"jellyfinDeviceId,omitempty"`
	JellyfinAuthToken      *string    `json:"-"`
	ResetPasswordToken     *string    `json:"-"`
	ResetPasswordExpiresAt *time.Time `json:"-"`
	// WatchlistSyncMovies/WatchlistSyncTV (#154, migration 0016) opt this user's own Plex
	// watchlist into the auto-request background job -- false by default, matching upstream's
	// own UserSettings.watchlistSyncMovies/watchlistSyncTv falsy-by-default convention.
	WatchlistSyncMovies bool      `json:"watchlistSyncMovies"`
	WatchlistSyncTV     bool      `json:"watchlistSyncTv"`
	// AvatarURL (#336) is sourced from Plex's own account `thumb` or a Jellyfin server's
	// per-user image endpoint at login time -- nil for a local account, which the frontend
	// falls back to generated initials for, matching Seerr's own avatar-or-initials behavior.
	AvatarURL *string   `json:"avatarUrl,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ErrUserNotFound is returned by UserRepository's lookups when no row matches. Callers (e.g. the
// local-auth login handler) should treat this the same as a wrong password -- not reveal which
// case occurred.
var ErrUserNotFound = errors.New("user not found")

// UserRepository is Castrarium's only access path to the users table -- no other package issues
// raw SQL against it.
type UserRepository struct {
	pool *pgxpool.Pool
}

// NewUserRepository builds a UserRepository backed by pool.
func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

// CreateLocalUser inserts a new local-auth user. email is case-folded (lower-cased) before
// storage, matching upstream's case-insensitive email handling -- callers must not bypass this
// by writing to the table directly.
func (r *UserRepository) CreateLocalUser(ctx context.Context, email, passwordHash string) (*User, error) {
	email = normalizeEmail(email)

	const stmt = `
		INSERT INTO users (email, password_hash, user_type, permissions)
		VALUES ($1, $2, $3, 0)
		RETURNING id, email, username, password_hash, user_type, permissions,
		          plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		          reset_password_token, reset_password_expires_at, created_at, updated_at,
		          watchlist_sync_movies, watchlist_sync_tv, avatar_url`

	row := r.pool.QueryRow(ctx, stmt, email, passwordHash, UserTypeLocal)
	return scanUser(row)
}

// GetByEmail looks up a user by email (case-folded). Returns ErrUserNotFound if none matches.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*User, error) {
	email = normalizeEmail(email)

	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE email = $1`

	row := r.pool.QueryRow(ctx, stmt, email)
	return scanUser(row)
}

// GetByID looks up a user by id. Returns ErrUserNotFound if none matches.
func (r *UserRepository) GetByID(ctx context.Context, id int64) (*User, error) {
	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE id = $1`

	row := r.pool.QueryRow(ctx, stmt, id)
	return scanUser(row)
}

// GetByPlexID looks up a user by Plex account id. Returns ErrUserNotFound if none matches.
func (r *UserRepository) GetByPlexID(ctx context.Context, plexID string) (*User, error) {
	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE plex_id = $1`

	row := r.pool.QueryRow(ctx, stmt, plexID)
	return scanUser(row)
}

// Count returns the total number of users. Used to detect the bootstrap case (no users yet) for
// SSO login flows, matching upstream's `!(await userRepository.count())` check.
func (r *UserRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting users: %w", err)
	}
	return n, nil
}

// CreatePlexUser inserts a new Plex-auth user (no password). email is case-folded before storage.
// avatarURL (#336) is Plex's own account `thumb` -- empty means none, stored as NULL.
func (r *UserRepository) CreatePlexUser(ctx context.Context, email, plexID, plexToken, avatarURL string, permissions int64) (*User, error) {
	email = normalizeEmail(email)

	const stmt = `
		INSERT INTO users (email, user_type, permissions, plex_id, plex_token, avatar_url)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
		RETURNING id, email, username, password_hash, user_type, permissions,
		          plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		          reset_password_token, reset_password_expires_at, created_at, updated_at,
		          watchlist_sync_movies, watchlist_sync_tv, avatar_url`

	row := r.pool.QueryRow(ctx, stmt, email, UserTypePlex, permissions, plexID, plexToken, avatarURL)
	return scanUser(row)
}

// UpdatePlexToken refreshes a user's stored Plex id/token (its auth token can change between
// logins), its avatar (#336, Plex's own account `thumb` -- it can change too), and bumps
// updated_at. Matches upstream's "if matched, update its Plex fields" behavior.
func (r *UserRepository) UpdatePlexToken(ctx context.Context, id int64, plexID, plexToken, avatarURL string) error {
	const stmt = `UPDATE users SET plex_id = $2, plex_token = $3, avatar_url = NULLIF($4, ''), updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, stmt, id, plexID, plexToken, avatarURL)
	if err != nil {
		return fmt.Errorf("updating plex token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// GetByJellyfinUserID looks up a user by Jellyfin/Emby account id. Returns ErrUserNotFound if
// none matches.
func (r *UserRepository) GetByJellyfinUserID(ctx context.Context, jellyfinUserID string) (*User, error) {
	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE jellyfin_user_id = $1`

	row := r.pool.QueryRow(ctx, stmt, jellyfinUserID)
	return scanUser(row)
}

// CreateJellyfinUser inserts a new Jellyfin/Emby-auth user. email is case-folded before storage.
// passwordHash is optional (nil for a pure-SSO account) -- matching upstream's support for
// setting a local fallback password at Jellyfin-account creation time. avatarURL (#336) is a
// constructed Jellyfin per-user image URL -- empty means none, stored as NULL.
func (r *UserRepository) CreateJellyfinUser(ctx context.Context, email, jellyfinUserID, jellyfinDeviceID, jellyfinAuthToken, avatarURL string, passwordHash *string, permissions int64) (*User, error) {
	email = normalizeEmail(email)

	const stmt = `
		INSERT INTO users (email, password_hash, user_type, permissions,
		                    jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token, avatar_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''))
		RETURNING id, email, username, password_hash, user_type, permissions,
		          plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		          reset_password_token, reset_password_expires_at, created_at, updated_at,
		          watchlist_sync_movies, watchlist_sync_tv, avatar_url`

	row := r.pool.QueryRow(ctx, stmt, email, passwordHash, UserTypeJellyfin, permissions,
		jellyfinUserID, jellyfinDeviceID, jellyfinAuthToken, avatarURL)
	return scanUser(row)
}

// UpdateJellyfinToken refreshes a user's stored Jellyfin device id/auth token and avatar (#336),
// and bumps updated_at. Matches upstream's "if matched, update its cached fields" behavior.
func (r *UserRepository) UpdateJellyfinToken(ctx context.Context, id int64, jellyfinDeviceID, jellyfinAuthToken, avatarURL string) error {
	const stmt = `UPDATE users SET jellyfin_device_id = $2, jellyfin_auth_token = $3, avatar_url = NULLIF($4, ''), updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, stmt, id, jellyfinDeviceID, jellyfinAuthToken, avatarURL)
	if err != nil {
		return fmt.Errorf("updating jellyfin token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// SetPasswordResetToken stores a password reset token for id, expiring at expiresAt. Overwrites
// any existing token (requesting a new reset invalidates a previous one).
func (r *UserRepository) SetPasswordResetToken(ctx context.Context, id int64, token string, expiresAt time.Time) error {
	const stmt = `UPDATE users SET reset_password_token = $2, reset_password_expires_at = $3, updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, stmt, id, token, expiresAt)
	if err != nil {
		return fmt.Errorf("setting password reset token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// GetByPasswordResetToken looks up a user by their reset token, regardless of whether it has
// expired -- callers (see internal/auth) check expiry themselves, so they can distinguish
// "not found" from "expired" internally while still returning the same generic error to the
// caller, matching upstream's "don't reveal which case" pattern already used for login.
func (r *UserRepository) GetByPasswordResetToken(ctx context.Context, token string) (*User, error) {
	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE reset_password_token = $1`

	row := r.pool.QueryRow(ctx, stmt, token)
	return scanUser(row)
}

// CompletePasswordReset sets a new password hash and clears BOTH the reset token and its
// expiration -- unlike upstream, which only clears the expiration, leaving the token itself
// matchable again if the expiry check were ever bypassed. Closing that window is deliberate; see
// internal/auth/password_reset.go.
func (r *UserRepository) CompletePasswordReset(ctx context.Context, id int64, newPasswordHash string) error {
	const stmt = `
		UPDATE users
		SET password_hash = $2, reset_password_token = NULL, reset_password_expires_at = NULL, updated_at = now()
		WHERE id = $1`
	tag, err := r.pool.Exec(ctx, stmt, id, newPasswordHash)
	if err != nil {
		return fmt.Errorf("completing password reset: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// UpdateUser sets username and permissions for id (#29, admin-managed accounts) and returns the
// updated row. username may be nil to clear it. Callers (internal/auth) are responsible for every
// authorization rule around who may set what -- this method applies whatever it's given.
func (r *UserRepository) UpdateUser(ctx context.Context, id int64, username *string, permissions int64) (*User, error) {
	const stmt = `
		UPDATE users
		SET username = $2, permissions = $3, updated_at = now()
		WHERE id = $1
		RETURNING id, email, username, password_hash, user_type, permissions,
		          plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		          reset_password_token, reset_password_expires_at, created_at, updated_at,
		          watchlist_sync_movies, watchlist_sync_tv, avatar_url`

	row := r.pool.QueryRow(ctx, stmt, id, username, permissions)
	return scanUser(row)
}

// UpdateWatchlistSync sets id's own watchlist-sync toggles (#154, self-service only -- unlike
// UpdateUser, this never touches permissions, so it needs no admin-authorization check beyond
// "is this the caller's own row", done by the HTTP handler).
func (r *UserRepository) UpdateWatchlistSync(ctx context.Context, id int64, syncMovies, syncTV bool) (*User, error) {
	const stmt = `
		UPDATE users
		SET watchlist_sync_movies = $2, watchlist_sync_tv = $3, updated_at = now()
		WHERE id = $1
		RETURNING id, email, username, password_hash, user_type, permissions,
		          plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		          reset_password_token, reset_password_expires_at, created_at, updated_at,
		          watchlist_sync_movies, watchlist_sync_tv, avatar_url`

	row := r.pool.QueryRow(ctx, stmt, id, syncMovies, syncTV)
	return scanUser(row)
}

// ListUsersWithWatchlistSync returns every user who has a Plex token and has opted at least one
// media type into watchlist sync (#154) -- the watchlist-sync job's own candidate set, so it
// never has to filter the whole user table in Go.
func (r *UserRepository) ListUsersWithWatchlistSync(ctx context.Context) ([]*User, error) {
	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE plex_token IS NOT NULL AND plex_token != ''
		  AND (watchlist_sync_movies OR watchlist_sync_tv)`

	rows, err := r.pool.Query(ctx, stmt)
	if err != nil {
		return nil, fmt.Errorf("querying watchlist-sync users: %w", err)
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading watchlist-sync users: %w", err)
	}
	return users, nil
}

// DeleteUser removes id's row entirely (#29). Returns ErrUserNotFound if no row matched. Castrarium
// has no media-request domain yet to cascade-delete from, unlike upstream's DELETE /user/:id --
// revisit once that domain exists (see internal/auth's doc comment on this).
func (r *UserRepository) DeleteUser(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// GetByIDs looks up every user whose id is in ids, in no particular order. Used by bulk
// permission updates (#29); an id with no matching row is silently omitted, not an error.
func (r *UserRepository) GetByIDs(ctx context.Context, ids []int64) ([]*User, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	const stmt = `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users
		WHERE id = ANY($1)`

	rows, err := r.pool.Query(ctx, stmt, ids)
	if err != nil {
		return nil, fmt.Errorf("querying users by id: %w", err)
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading users by id: %w", err)
	}
	return users, nil
}

// ListUsersOptions filters/sorts/paginates ListUsers -- #166, verified against seerr-team/seerr's
// own GET /user route (commit 62f45d2b, see NOTICE.md).
type ListUsersOptions struct {
	// Query, when non-empty, restricts results to users whose email or username contains it
	// (case-insensitive). Upstream also matches a separate plexUsername/jellyfinUsername column;
	// Castrarium's User has neither -- one display name (username) regardless of login method.
	Query string
	// SortBy is "displayName", "userType", "role", "updatedAt", "createdAt", or anything else
	// (including empty), which means id -- Castrarium's own original default ordering (#94: most
	// recently created first, with Descending defaulting true same as ListMediaRequests), not
	// upstream's own default (id ASC, oldest first) -- a deliberate, disclosed difference so an
	// existing admin's list doesn't silently reorder itself on upgrade.
	SortBy string
	// "role" mirrors upstream's own CASE expression: the owner (id 1) sorts first, an Admin
	// next, everyone else last -- not a plain alphabetical "Admin"/"Member"/"Owner" compare.
	Descending bool
	// Take <= 0 means no limit (every matching row).
	Take int
	Skip int
}

// ListUsers lists users matching opts, alongside the total count of matching rows (before Take/
// Skip) for pagination -- #166. There is no "requests" sort (upstream's correlated
// COUNT(MediaRequest) subquery) since no UsersPage.tsx column needs it.
func (r *UserRepository) ListUsers(ctx context.Context, opts ListUsersOptions) ([]*User, int, error) {
	var (
		where []string
		args  []any
	)
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if opts.Query != "" {
		p := addArg("%" + strings.ToLower(opts.Query) + "%")
		where = append(where, "(LOWER(email) LIKE "+p+" OR LOWER(COALESCE(username, '')) LIKE "+p+")")
	}
	whereClause := ""
	if len(where) > 0 {
		whereClause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countStmt := `SELECT count(*) FROM users` + whereClause
	if err := r.pool.QueryRow(ctx, countStmt, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting users: %w", err)
	}

	// sortColumn is never user input directly interpolated -- SortBy is matched against a fixed
	// whitelist first, same pattern as ListMediaRequests.
	sortColumn := "id"
	switch opts.SortBy {
	case "displayName":
		sortColumn = "LOWER(COALESCE(username, email))"
	case "userType":
		sortColumn = "user_type"
	case "role":
		sortColumn = "(CASE WHEN id = 1 THEN 0 WHEN (permissions & 1) != 0 THEN 1 ELSE 2 END)"
	case "updatedAt":
		sortColumn = "updated_at"
	case "createdAt":
		sortColumn = "created_at"
	}
	direction := "ASC"
	if opts.Descending {
		direction = "DESC"
	}

	stmt := `
		SELECT id, email, username, password_hash, user_type, permissions,
		       plex_id, plex_token, jellyfin_user_id, jellyfin_device_id, jellyfin_auth_token,
		       reset_password_token, reset_password_expires_at, created_at, updated_at,
		       watchlist_sync_movies, watchlist_sync_tv, avatar_url
		FROM users` + whereClause +
		fmt.Sprintf(" ORDER BY %s %s, id %s", sortColumn, direction, direction)
	if opts.Take > 0 {
		stmt += " LIMIT " + addArg(opts.Take)
	}
	if opts.Skip > 0 {
		stmt += " OFFSET " + addArg(opts.Skip)
	}

	rows, err := r.pool.Query(ctx, stmt, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("querying users: %w", err)
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("reading users: %w", err)
	}
	return users, total, nil
}

// PromoteLocalUserToPlex converts a local-auth account that Plex import (#29) separately matched
// by email into a Plex-linked one -- matches upstream's "if user.userType === LOCAL, promote it"
// import behavior. The existing password_hash is left untouched, so the account can still fall
// back to local login, matching upstream leaving other fields alone too.
func (r *UserRepository) PromoteLocalUserToPlex(ctx context.Context, id int64, plexID string) error {
	const stmt = `UPDATE users SET user_type = $2, plex_id = $3, updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, stmt, id, UserTypePlex, plexID)
	if err != nil {
		return fmt.Errorf("promoting user to plex: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(
		&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.UserType, &u.Permissions,
		&u.PlexID, &u.PlexToken, &u.JellyfinUserID, &u.JellyfinDeviceID, &u.JellyfinAuthToken,
		&u.ResetPasswordToken, &u.ResetPasswordExpiresAt, &u.CreatedAt, &u.UpdatedAt,
		&u.WatchlistSyncMovies, &u.WatchlistSyncTV, &u.AvatarURL,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning user row: %w", err)
	}
	return &u, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
