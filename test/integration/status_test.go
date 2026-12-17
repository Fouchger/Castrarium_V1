//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/db"
)

func TestStatusHandler_Get_VersionCheckDisabled(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)
	ctx := context.Background()

	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: false, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	t.Cleanup(func() {
		_, _ = settings.UpdateGeneralSettings(context.Background(), db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7})
	})

	githubCalled := false
	fakeGitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		githubCalled = true
		_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": "v9.9.9"})
	}))
	t.Cleanup(fakeGitHub.Close)

	handler := &api.StatusHandler{Version: "0.1.6", Settings: settings, LatestReleaseURL: fakeGitHub.URL}
	req := httptest.NewRequest(http.MethodGet, "/settings/status", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var info api.StatusInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if info.CheckEnabled {
		t.Error("CheckEnabled = true, want false (VersionCheck setting is off)")
	}
	if info.UpdateAvailable {
		t.Error("UpdateAvailable = true, want false when the check is disabled")
	}
	if githubCalled {
		t.Error("GitHub was called despite VersionCheck being disabled -- should never check")
	}
}

func TestStatusHandler_Get_VersionCheckEnabled(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)
	ctx := context.Background()

	if _, err := settings.UpdateGeneralSettings(ctx, db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7}); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	t.Cleanup(func() {
		_, _ = settings.UpdateGeneralSettings(context.Background(), db.GeneralSettings{ApplicationTitle: "Castrarium", Locale: "en", VersionCheck: true, BackupRetentionDays: 28, LocalLogin: true, PlexLogin: true, MovieQuotaDays: 7, TVQuotaDays: 7})
	})

	fakeGitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"tag_name": "v0.2.0",
			"html_url": "https://github.com/Fouchger/Castrarium/releases/tag/v0.2.0",
		})
	}))
	t.Cleanup(fakeGitHub.Close)

	handler := &api.StatusHandler{Version: "0.1.6", Settings: settings, LatestReleaseURL: fakeGitHub.URL}
	req := httptest.NewRequest(http.MethodGet, "/settings/status", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var info api.StatusInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !info.CheckEnabled {
		t.Error("CheckEnabled = false, want true (VersionCheck setting is on)")
	}
	if !info.UpdateAvailable {
		t.Error("UpdateAvailable = false, want true (0.1.6 running, 0.2.0 released)")
	}
	if info.LatestVersion != "0.2.0" {
		t.Errorf("LatestVersion = %q, want 0.2.0", info.LatestVersion)
	}
}
