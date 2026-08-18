-- Distributed job system schema (PostgreSQL)
-- Schema is managed by versioned migrations in database/migrations/.
-- This file is kept for reference only; do NOT apply it directly.

CREATE TABLE IF NOT EXISTS tasks (
    name        TEXT PRIMARY KEY,
    schedule    TEXT NOT NULL,
    url         TEXT,
    method      TEXT NOT NULL DEFAULT 'POST',
    headers     JSONB,
    payload     TEXT,
    priority    TEXT NOT NULL DEFAULT 'normal',
    max_retries INTEGER NOT NULL DEFAULT 0,
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    last_run    TIMESTAMPTZ,
    next_run    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS jobs (
    id           TEXT PRIMARY KEY,
    task_name    TEXT NOT NULL,
    payload      TEXT,
    priority     TEXT NOT NULL DEFAULT 'normal',
    status       TEXT NOT NULL,
    worker_id    TEXT,
    run_at       TIMESTAMPTZ,
    retry_count  INTEGER NOT NULL DEFAULT 0,
    max_retries  INTEGER NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    started_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS runs (
    id          BIGSERIAL PRIMARY KEY,
    job_id      TEXT NOT NULL,
    task_name   TEXT NOT NULL,
    status      TEXT NOT NULL,
    worker_id   TEXT,
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    duration_ms BIGINT,
    response    JSONB,
    error       TEXT
);

CREATE INDEX IF NOT EXISTS idx_runs_task ON runs (task_name, id DESC);
CREATE INDEX IF NOT EXISTS idx_runs_job  ON runs (job_id);
CREATE INDEX IF NOT EXISTS idx_jobs_task ON jobs (task_name);
