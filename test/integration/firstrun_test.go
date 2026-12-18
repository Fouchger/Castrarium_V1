//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/firstrun"
)

func TestFirstRunHandler_StatusReflectsLiveStepCompletion(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)

	// A stub step, registered the same way a future milestone (Indexers, Movies, ...) would --
	// this is #201's own acceptance criteria: prove the extension point works for a module
	// beyond the one wired in by default (Media Server Connection), not just that one step.
	done := false
	registry := firstrun.NewRegistry()
	registry.Register(firstrun.Step{
		ID:          "stub-module",
		Title:       "Stub Module",
		Description: "A step registered by a hypothetical future module.",
		Completed: func(ctx context.Context) (bool, error) {
			return done, nil
		},
	})

	handler := &api.FirstRunHandler{Steps: registry, Settings: settings}

	status := getFirstRunStatus(t, handler)
	if status.WizardCompleted {
		t.Error("WizardCompleted = true, want false before anyone has completed/skipped it")
	}
	if len(status.Steps) != 1 || status.Steps[0].Completed {
		t.Fatalf("status.Steps = %+v, want one step, not completed", status.Steps)
	}

	// The underlying condition changes outside the wizard entirely -- Completed must reflect
	// that live, not a cached value from registration time.
	done = true
	status = getFirstRunStatus(t, handler)
	if !status.Steps[0].Completed {
		t.Error("step still reports not completed after its underlying condition changed -- Completed should be computed live")
	}
}

func TestFirstRunHandler_StepErrorFailsClosed(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)

	registry := firstrun.NewRegistry()
	registry.Register(firstrun.Step{
		ID:    "broken-step",
		Title: "Broken Step",
		Completed: func(ctx context.Context) (bool, error) {
			return true, errors.New("boom")
		},
	})
	handler := &api.FirstRunHandler{Steps: registry, Settings: settings}

	status := getFirstRunStatus(t, handler)
	if status.Steps[0].Completed {
		t.Error("a step whose Completed check errored was reported as completed -- should fail closed (not done), never silently marked done")
	}
}

func TestFirstRunHandler_CompletePersistsTheFlag(t *testing.T) {
	settings := newGeneralSettingsTestDeps(t)
	t.Cleanup(func() {
		ctx := context.Background()
		current, err := settings.GetGeneralSettings(ctx)
		if err != nil {
			return
		}
		current.FirstRunCompleted = false
		_, _ = settings.UpdateGeneralSettings(ctx, *current)
	})

	handler := &api.FirstRunHandler{Steps: firstrun.NewRegistry(), Settings: settings}

	before := getFirstRunStatus(t, handler)
	if before.WizardCompleted {
		t.Fatal("WizardCompleted = true before Complete() was ever called -- test precondition is wrong")
	}

	req := httptest.NewRequest(http.MethodPost, "/firstrun/complete", nil)
	rec := httptest.NewRecorder()
	handler.Complete(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Complete() status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Persisted across a fresh read, not just returned in-memory -- a new handler instance backed
	// by the same repository must see it too.
	after := getFirstRunStatus(t, &api.FirstRunHandler{Steps: firstrun.NewRegistry(), Settings: settings})
	if !after.WizardCompleted {
		t.Error("WizardCompleted = false after Complete(), want true, and it should still be true on a fresh read")
	}
}

func getFirstRunStatus(t *testing.T, handler *api.FirstRunHandler) api.FirstRunStatus {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/firstrun/status", nil)
	rec := httptest.NewRecorder()
	handler.Status(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Status() status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var status api.FirstRunStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decoding Status() response: %v", err)
	}
	return status
}
