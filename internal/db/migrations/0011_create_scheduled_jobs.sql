-- Settings: Jobs tab (#133). One row per registered job (internal/jobs.Scheduler.Register),
-- holding only what needs to survive a restart: the cron schedule (an admin may have overridden
-- the code-provided default via the reschedule endpoint) and the last-run outcome. Everything
-- else a job needs at runtime (its name, its actual work function, whether it's currently
-- running, its next run time) lives in memory, computed from the cron library's own schedule --
-- there's nothing else here worth persisting, unlike real Seerr's own job settings (which also
-- store interval/type, both fixed per job id in code here, not admin-editable).
--
-- No row exists until a job registers itself at startup and none is found for its id (first
-- boot, or a newly-added job id) -- the scheduler inserts one then, seeded with that job's
-- code-provided default schedule.

CREATE TABLE scheduled_jobs (
    id              TEXT PRIMARY KEY,
    cron_schedule   TEXT NOT NULL,
    last_run_at     TIMESTAMPTZ,
    last_run_error  TEXT,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
