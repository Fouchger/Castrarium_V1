//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

func newNotificationAgentTestDeps(t *testing.T) *db.NotificationAgentRepository {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}

	return db.NewNotificationAgentRepository(pool)
}

func TestNotificationAgentRepository_GetByTypeNotConfiguredReturnsNotFound(t *testing.T) {
	agents := newNotificationAgentTestDeps(t)

	// slack isn't configured by any other test in this package -- safe to assert "not found"
	// on it without needing a truncate/cleanup dance.
	if _, err := agents.GetByType(context.Background(), db.NotificationAgentSlack); err != db.ErrNotificationAgentNotFound {
		t.Errorf("GetByType() error = %v, want ErrNotificationAgentNotFound", err)
	}
}

func TestNotificationAgentRepository_UpsertPersistsAndListsWhenEnabled(t *testing.T) {
	agents := newNotificationAgentTestDeps(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = agents.Upsert(context.Background(), db.NotificationAgentConfig{Type: db.NotificationAgentDiscord, Enabled: false, Options: map[string]string{}})
	})

	saved, err := agents.Upsert(ctx, db.NotificationAgentConfig{
		Type: db.NotificationAgentDiscord, Enabled: true,
		Options: map[string]string{"webhookUrl": "https://discord.example/hook", "username": "Castrarium"},
	})
	if err != nil {
		t.Fatalf("Upsert() returned error: %v", err)
	}
	if !saved.Enabled || saved.Options["webhookUrl"] != "https://discord.example/hook" {
		t.Errorf("Upsert() = %+v", saved)
	}

	reread, err := agents.GetByType(ctx, db.NotificationAgentDiscord)
	if err != nil {
		t.Fatalf("GetByType() after upsert returned error: %v", err)
	}
	if !reread.Enabled || reread.Options["username"] != "Castrarium" {
		t.Errorf("GetByType() after upsert = %+v", reread)
	}

	enabled, err := agents.ListEnabled(ctx)
	if err != nil {
		t.Fatalf("ListEnabled() returned error: %v", err)
	}
	var found bool
	for _, a := range enabled {
		if a.Type == db.NotificationAgentDiscord {
			found = true
		}
	}
	if !found {
		t.Error("ListEnabled() did not include the just-enabled discord agent")
	}

	// Disabling it (re-upserting with Enabled: false) must drop it from ListEnabled.
	if _, err := agents.Upsert(ctx, db.NotificationAgentConfig{Type: db.NotificationAgentDiscord, Enabled: false, Options: saved.Options}); err != nil {
		t.Fatalf("Upsert() (disable) returned error: %v", err)
	}
	stillEnabled, err := agents.ListEnabled(ctx)
	if err != nil {
		t.Fatalf("ListEnabled() after disabling returned error: %v", err)
	}
	for _, a := range stillEnabled {
		if a.Type == db.NotificationAgentDiscord {
			t.Error("ListEnabled() still includes the now-disabled discord agent")
		}
	}
}

// TestManager_Send_IndexerEventFansOutToGotifyAndNtfy pins down #197/#231's own verification
// ask: a real indexer-domain event (EventIndexerHealthIssue) dispatched through Manager.Send
// fans out to every enabled agent -- not just the pre-existing media/issue events.
func TestManager_Send_IndexerEventFansOutToGotifyAndNtfy(t *testing.T) {
	agents := newNotificationAgentTestDeps(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = agents.Upsert(context.Background(), db.NotificationAgentConfig{Type: db.NotificationAgentGotify, Enabled: false, Options: map[string]string{}})
		_, _ = agents.Upsert(context.Background(), db.NotificationAgentConfig{Type: db.NotificationAgentNtfy, Enabled: false, Options: map[string]string{}})
	})

	var gotGotify, gotNtfy struct {
		Title   string `json:"title"`
		Message string `json:"message"`
	}
	gotifyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotGotify)
		w.WriteHeader(http.StatusOK)
	}))
	defer gotifyServer.Close()
	ntfyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotNtfy)
		w.WriteHeader(http.StatusOK)
	}))
	defer ntfyServer.Close()

	if _, err := agents.Upsert(ctx, db.NotificationAgentConfig{
		Type: db.NotificationAgentGotify, Enabled: true,
		Options: map[string]string{"serverUrl": gotifyServer.URL, "appToken": "tok"},
	}); err != nil {
		t.Fatalf("Upsert(gotify) returned error: %v", err)
	}
	if _, err := agents.Upsert(ctx, db.NotificationAgentConfig{
		Type: db.NotificationAgentNtfy, Enabled: true,
		Options: map[string]string{"serverUrl": ntfyServer.URL, "topic": "castrarium"},
	}); err != nil {
		t.Fatalf("Upsert(ntfy) returned error: %v", err)
	}

	manager := notifications.NewManager(agents, nil)
	manager.Send(ctx, notifications.Notification{
		Event: notifications.EventIndexerHealthIssue, Subject: "Indexer Unhealthy", Message: "Indexer XYZ failed its health check",
	})

	if gotGotify.Title != "Indexer Unhealthy" || gotGotify.Message != "Indexer XYZ failed its health check" {
		t.Errorf("gotify received = %+v, want the indexer health issue notification", gotGotify)
	}
	if gotNtfy.Title != "Indexer Unhealthy" || gotNtfy.Message != "Indexer XYZ failed its health check" {
		t.Errorf("ntfy received = %+v, want the indexer health issue notification", gotNtfy)
	}
}
