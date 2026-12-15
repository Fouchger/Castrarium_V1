//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newNotificationAgentTestDeps(t *testing.T) *db.NotificationAgentRepository {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium?sslmode=disable")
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
