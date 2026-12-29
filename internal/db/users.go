package db

import (
	"context"
	"errors"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

func scanUser(row pgx.Row) (models.User, error) {
	var u models.User
	err := row.Scan(
		&u.ID, &u.Email, &u.Username, &u.Password, &u.UserType,
		&u.PlexID, &u.PlexUsername, &u.PlexToken,
		&u.JellyfinID, &u.JellyfinUsername, &u.JellyfinToken,
		&u.EmbyID, &u.EmbyUsername, &u.EmbyToken, &u.Permissions,
		&u.Avatar, &u.CreatedAt, &u.UpdatedAt,
		&u.Locale, &u.DiscoverRegion, &u.OriginalLanguage, &u.StreamingRegion,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.User{}, ErrNotFound
	}
	return u, err
}

// username/password/plex_username/plex_token/jellyfin_username/jellyfin_token/
// emby_username/emby_token are nullable columns scanned into plain
// (non-pointer) strings, so NULL must be coalesced to "".
const userColumns = `id, email, COALESCE(username, ''), COALESCE(password, ''), user_type, plex_id, COALESCE(plex_username, ''), COALESCE(plex_token, ''), jellyfin_id, COALESCE(jellyfin_username, ''), COALESCE(jellyfin_token, ''), emby_id, COALESCE(emby_username, ''), COALESCE(emby_token, ''), permissions, avatar, created_at, updated_at, locale, discover_region, original_language, streaming_region`

// GetUserRequestCount returns how many requests a user has made, for
// PublicUser.requestCount, mirroring upstream's User.requestCount relation count.
func GetUserRequestCount(ctx context.Context, pool *pgxpool.Pool, userID int) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM media_request WHERE requested_by_id = $1`, userID).Scan(&count)
	return count, err
}

func GetUserByID(ctx context.Context, pool *pgxpool.Pool, id int) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE id = $1`, id)
	return scanUser(row)
}

func GetUserByEmail(ctx context.Context, pool *pgxpool.Pool, email string) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE email = lower($1)`, email)
	return scanUser(row)
}

func GetUserByPlexID(ctx context.Context, pool *pgxpool.Pool, plexID int) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE plex_id = $1`, plexID)
	return scanUser(row)
}

func GetUserByJellyfinID(ctx context.Context, pool *pgxpool.Pool, jellyfinID string) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE jellyfin_id = $1`, jellyfinID)
	return scanUser(row)
}

func GetUserByEmbyID(ctx context.Context, pool *pgxpool.Pool, embyID string) (models.User, error) {
	row := pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE emby_id = $1`, embyID)
	return scanUser(row)
}

func CountUsers(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM "user"`).Scan(&count)
	return count, err
}

// ListUsers returns users matching an optional case-insensitive search
// across email/username/plexUsername, sorted per sort/sortDirection
// (mirroring upstream's subset of sort keys this rewrite supports), with
// pagination. take <= 0 means no limit.
func ListUsers(ctx context.Context, pool *pgxpool.Pool, query, sort, sortDirection string, skip, take int) ([]models.User, int, error) {
	where := ""
	args := []any{}
	if query != "" {
		args = append(args, "%"+strings.ToLower(query)+"%")
		where = `WHERE lower(email) LIKE $1 OR lower(COALESCE(username, '')) LIKE $1 OR lower(COALESCE(plex_username, '')) LIKE $1 OR lower(COALESCE(jellyfin_username, '')) LIKE $1 OR lower(COALESCE(emby_username, '')) LIKE $1`
	}

	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM "user" `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dir := "ASC"
	if sortDirection == "desc" {
		dir = "DESC"
	}
	orderBy := "id " + dir
	switch sort {
	case "created":
		orderBy = "created_at " + dir
	case "updated":
		orderBy = "updated_at " + dir
	case "usertype":
		orderBy = "user_type " + dir
	case "displayname":
		orderBy = `lower(CASE WHEN COALESCE(username, '') = '' THEN
			CASE WHEN COALESCE(plex_username, '') = '' THEN
				CASE WHEN COALESCE(jellyfin_username, '') = '' THEN
					CASE WHEN COALESCE(emby_username, '') = '' THEN email ELSE emby_username END
				ELSE jellyfin_username END
			ELSE plex_username END
			ELSE username END) ` + dir
	case "role":
		orderBy = fmt.Sprintf(`CASE WHEN id = 1 THEN 0 WHEN permissions & %d != 0 THEN 1 ELSE 2 END %s`, models.PermissionAdmin, dir)
	case "requests":
		orderBy = `(SELECT count(*) FROM media_request WHERE requested_by_id = "user".id) ` + dir
	}

	sql := fmt.Sprintf(`SELECT %s FROM "user" %s ORDER BY %s`, userColumns, where, orderBy)
	listArgs := append([]any{}, args...)
	if take > 0 {
		listArgs = append(listArgs, take, skip)
		sql += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(listArgs)-1, len(listArgs))
	}

	rows, err := pool.Query(ctx, sql, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

// UpdateUserProfile updates a local or Plex user's username, (for local
// accounts only, enforced by the caller) email, and Discover preferences,
// mirroring upstream's usersettings POST /main.
func UpdateUserProfile(ctx context.Context, pool *pgxpool.Pool, id int, username, email, locale, discoverRegion, originalLanguage, streamingRegion string) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET
			username = $2, email = lower($3), updated_at = now(),
			locale = $4, discover_region = $5, original_language = $6, streaming_region = $7
		WHERE id = $1
		RETURNING `+userColumns,
		id, username, email, locale, discoverRegion, originalLanguage, streamingRegion,
	)
	return scanUser(row)
}

func CreateUser(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	row := pool.QueryRow(ctx, `
		INSERT INTO "user" (email, username, password, user_type, plex_id, plex_username, plex_token, jellyfin_id, jellyfin_username, jellyfin_token, emby_id, emby_username, emby_token, permissions, avatar)
		VALUES (lower($1), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING `+userColumns,
		u.Email, u.Username, u.Password, u.UserType, u.PlexID, u.PlexUsername, u.PlexToken,
		u.JellyfinID, u.JellyfinUsername, u.JellyfinToken, u.EmbyID, u.EmbyUsername, u.EmbyToken, u.Permissions, u.Avatar,
	)
	return scanUser(row)
}

func UpdateUserPlexFields(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET
			email = lower($2), plex_token = $3, plex_id = $4, plex_username = $5,
			avatar = $6, user_type = $7, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns,
		u.ID, u.Email, u.PlexToken, u.PlexID, u.PlexUsername, u.Avatar, u.UserType,
	)
	return scanUser(row)
}

// UpdateUserJellyfinFields mirrors UpdateUserPlexFields for a Jellyfin account.
func UpdateUserJellyfinFields(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET
			email = lower($2), jellyfin_token = $3, jellyfin_id = $4, jellyfin_username = $5,
			avatar = $6, user_type = $7, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns,
		u.ID, u.Email, u.JellyfinToken, u.JellyfinID, u.JellyfinUsername, u.Avatar, u.UserType,
	)
	return scanUser(row)
}

// UpdateUserEmbyFields mirrors UpdateUserPlexFields for an Emby account.
func UpdateUserEmbyFields(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET
			email = lower($2), emby_token = $3, emby_id = $4, emby_username = $5,
			avatar = $6, user_type = $7, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns,
		u.ID, u.Email, u.EmbyToken, u.EmbyID, u.EmbyUsername, u.Avatar, u.UserType,
	)
	return scanUser(row)
}

func UpdateUserPermissions(ctx context.Context, pool *pgxpool.Pool, id int, permissions int) (models.User, error) {
	row := pool.QueryRow(ctx, `
		UPDATE "user" SET permissions = $2, updated_at = now() WHERE id = $1
		RETURNING `+userColumns,
		id, permissions,
	)
	return scanUser(row)
}

// UpdateUserPassword sets a new password hash and, in the same transaction,
// drops any pending reset token and every session of the user except
// keepSessionID ("" keeps none).
func UpdateUserPassword(ctx context.Context, pool *pgxpool.Pool, id int, bcryptHash, keepSessionID string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE "user" SET password = $2, reset_password_guid = NULL, reset_password_expires_at = NULL,
			updated_at = now() WHERE id = $1`, id, bcryptHash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM session WHERE user_id = $1 AND id <> $2`, id, keepSessionID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// hashResetToken is what the database holds, so that reading it does not yield
// a usable reset link. The token is random, so a plain digest is enough.
func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SetPasswordResetToken stores the hash of the one-time guid a /resetpassword
// email link carries, mirroring upstream's User.resetPasswordGuid/Expires. It
// reports false, changing nothing, if a token was issued less than cooldown ago.
func SetPasswordResetToken(ctx context.Context, pool *pgxpool.Pool, id int, guid string, ttl, cooldown time.Duration) (bool, error) {
	expiresAt := time.Now().Add(ttl)
	tag, err := pool.Exec(ctx, `
		UPDATE "user" SET reset_password_guid = $2, reset_password_expires_at = $3
		WHERE id = $1 AND (reset_password_expires_at IS NULL OR reset_password_expires_at <= $4)`,
		id, hashResetToken(guid), expiresAt, expiresAt.Add(-cooldown))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// GetUserByResetToken looks up the user owning an unexpired
// reset_password_guid, for confirming a password reset.
func GetUserByResetToken(ctx context.Context, pool *pgxpool.Pool, guid string) (models.User, error) {
	row := pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM "user" WHERE reset_password_guid = $1 AND reset_password_expires_at > now()`,
		hashResetToken(guid))
	return scanUser(row)
}

// DeleteUser removes a user's requests one at a time via DeleteRequest first
// (rather than relying on the FK's ON DELETE CASCADE), so each request's
// parent media status is correctly reverted, mirroring upstream's manual
// cleanup in its own DELETE /:id route.
func DeleteUser(ctx context.Context, pool *pgxpool.Pool, id int) error {
	rows, err := pool.Query(ctx, `SELECT id FROM media_request WHERE requested_by_id = $1`, id)
	if err != nil {
		return err
	}
	var requestIDs []int
	for rows.Next() {
		var requestID int
		if err := rows.Scan(&requestID); err != nil {
			rows.Close()
			return err
		}
		requestIDs = append(requestIDs, requestID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, requestID := range requestIDs {
		if err := DeleteRequest(ctx, pool, requestID); err != nil {
			return err
		}
	}

	_, err = pool.Exec(ctx, `DELETE FROM "user" WHERE id = $1`, id)
	return err
}

// ErrOwnerExists means the install was claimed while this sign-in ran.
var ErrOwnerExists = errors.New("the first account already exists")

// CreateOwner creates the first account, with ID 1, which the rest of the app
// takes to be the owner. Of sign-ins racing for an unclaimed install, one wins.
func CreateOwner(ctx context.Context, pool *pgxpool.Pool, u models.User) (models.User, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.User{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `LOCK TABLE "user" IN EXCLUSIVE MODE`); err != nil {
		return models.User{}, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM "user"`).Scan(&count); err != nil {
		return models.User{}, err
	}
	if count > 0 {
		return models.User{}, ErrOwnerExists
	}
	owner, err := scanUser(tx.QueryRow(ctx, `
		INSERT INTO "user" (id, email, username, password, user_type, plex_id, plex_username, plex_token, jellyfin_id, jellyfin_username, jellyfin_token, emby_id, emby_username, emby_token, permissions, avatar)
		VALUES (1, lower($1), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING `+userColumns,
		u.Email, u.Username, u.Password, u.UserType, u.PlexID, u.PlexUsername, u.PlexToken,
		u.JellyfinID, u.JellyfinUsername, u.JellyfinToken, u.EmbyID, u.EmbyUsername, u.EmbyToken, u.Permissions, u.Avatar,
	))
	if err != nil {
		return models.User{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('"user"', 'id'), 1)`); err != nil {
		return models.User{}, err
	}
	return owner, tx.Commit(ctx)
}
