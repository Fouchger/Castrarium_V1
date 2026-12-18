//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/jobs"
)

func newJobsSettingsTestHandler(t *testing.T) *api.JobsSettingsHandler {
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
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE scheduled_jobs"); err != nil {
		t.Fatalf("truncating scheduled_jobs table: %v", err)
	}

	sched := jobs.NewScheduler(db.NewScheduledJobRepository(pool), testLogger())
	if err := sched.Register(ctx, jobs.Job{
		ID:              "handler-test-job",
		Name:            "Handler Test Job",
		DefaultSchedule: "@every 1h",
		Run:             func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	return &api.JobsSettingsHandler{Scheduler: sched}
}

func TestJobsSettingsHandler_List(t *testing.T) {
	handler := newJobsSettingsTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/settings/jobs", nil)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var statuses []api.JobStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &statuses); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(statuses) != 1 || statuses[0].ID != "handler-test-job" {
		t.Fatalf("statuses = %+v, want one entry for handler-test-job", statuses)
	}
}

func TestJobsSettingsHandler_RunUnknownJobReturns404(t *testing.T) {
	handler := newJobsSettingsTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/settings/jobs/does-not-exist/run", nil)
	req.SetPathValue("id", "does-not-exist")
	rec := httptest.NewRecorder()

	handler.Run(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestJobsSettingsHandler_Reschedule(t *testing.T) {
	handler := newJobsSettingsTestHandler(t)
	body, _ := json.Marshal(map[string]string{"schedule": "0 3 * * *"})
	req := httptest.NewRequest(http.MethodPost, "/settings/jobs/handler-test-job/schedule", bytes.NewReader(body))
	req.SetPathValue("id", "handler-test-job")
	rec := httptest.NewRecorder()

	handler.Reschedule(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/settings/jobs", nil)
	listRec := httptest.NewRecorder()
	handler.List(listRec, listReq)
	var statuses []api.JobStatus
	if err := json.Unmarshal(listRec.Body.Bytes(), &statuses); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if statuses[0].CronSchedule != "0 3 * * *" {
		t.Errorf("CronSchedule = %q, want \"0 3 * * *\"", statuses[0].CronSchedule)
	}
}

func TestJobsSettingsHandler_RescheduleRejectsInvalidCronExpression(t *testing.T) {
	handler := newJobsSettingsTestHandler(t)
	body, _ := json.Marshal(map[string]string{"schedule": "not a cron expression"})
	req := httptest.NewRequest(http.MethodPost, "/settings/jobs/handler-test-job/schedule", bytes.NewReader(body))
	req.SetPathValue("id", "handler-test-job")
	rec := httptest.NewRecorder()

	handler.Reschedule(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestJobsSettingsHandler_CancelNotRunningReturns409(t *testing.T) {
	handler := newJobsSettingsTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/settings/jobs/handler-test-job/cancel", nil)
	req.SetPathValue("id", "handler-test-job")
	rec := httptest.NewRecorder()

	handler.Cancel(rec, req)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409 (no Cancel func registered)", rec.Code)
	}
}
