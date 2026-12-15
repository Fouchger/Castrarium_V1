// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/entity/Session.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream stores sessions as a TypeORM entity in Postgres (via connect-typeorm);
// Castrarium stores them in Redis instead, which is the stack's natural fit for short-lived,
// expiring session data (internal/cache is already the project's Redis access point) -- keeping
// the same two session fields (a session id and the user id it belongs to) and expiry semantics,
// not the storage engine.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// DefaultSessionTTL matches typical web-session length; #17 (local auth) may make this
// configurable later if a "remember me" option needs a longer value.
const DefaultSessionTTL = 7 * 24 * time.Hour

// ErrSessionNotFound is returned when a session id doesn't exist or has expired.
var ErrSessionNotFound = errors.New("session not found")

// SessionData is what's stored for a session. Kept minimal -- just enough to identify the user;
// anything else a request handler needs comes from re-reading the User record by UserID.
type SessionData struct {
	UserID    int64     `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
}

// SessionStore is Castrarium's Redis-backed session store. internal/auth (login/logout, #17)
// is its only caller -- no other package should read or write session keys directly.
type SessionStore struct {
	client *redis.Client
	ttl    time.Duration
}

// NewSessionStore builds a SessionStore backed by client, with sessions expiring after ttl.
func NewSessionStore(client *redis.Client, ttl time.Duration) *SessionStore {
	return &SessionStore{client: client, ttl: ttl}
}

// Create starts a new session for userID and returns its id (to be set as a cookie value by the
// caller -- this package has no knowledge of HTTP).
func (s *SessionStore) Create(ctx context.Context, userID int64) (string, error) {
	id := uuid.NewString()
	data := SessionData{UserID: userID, CreatedAt: time.Now().UTC()}

	payload, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("marshaling session data: %w", err)
	}

	if err := s.client.Set(ctx, sessionKey(id), payload, s.ttl).Err(); err != nil {
		return "", fmt.Errorf("storing session: %w", err)
	}

	return id, nil
}

// Get returns the session data for id, or ErrSessionNotFound if it doesn't exist or has expired.
func (s *SessionStore) Get(ctx context.Context, id string) (*SessionData, error) {
	payload, err := s.client.Get(ctx, sessionKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading session: %w", err)
	}

	var data SessionData
	if err := json.Unmarshal(payload, &data); err != nil {
		return nil, fmt.Errorf("unmarshaling session data: %w", err)
	}

	return &data, nil
}

// Delete ends the session with id (logout). Deleting an already-expired or unknown id is a no-op.
func (s *SessionStore) Delete(ctx context.Context, id string) error {
	if err := s.client.Del(ctx, sessionKey(id)).Err(); err != nil {
		return fmt.Errorf("deleting session: %w", err)
	}
	return nil
}

func sessionKey(id string) string {
	return "session:" + id
}
