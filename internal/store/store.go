package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"gob/internal/job"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var ErrNotFound = errors.New("not found")

type TaskStore interface {
	ListTasks(ctx context.Context) ([]*job.Task, error)
	GetTask(ctx context.Context, name string) (*job.Task, error)
	UpsertTask(ctx context.Context, t *job.Task) error
	DeleteTask(ctx context.Context, name string) error
	ToggleTask(ctx context.Context, name string, enabled bool) error
	UpdateLastRun(ctx context.Context, name string, at time.Time) error
	UpdateNextRun(ctx context.Context, name string, at time.Time) error
}

type JobStore interface {
	CreateJob(ctx context.Context, j *job.Job) error
	GetJob(ctx context.Context, id string) (*job.Job, error)
	MarkRunning(ctx context.Context, id, worker string, at time.Time) error
	MarkRetrying(ctx context.Context, id string, at time.Time) error
	MarkFinished(ctx context.Context, id string, status job.JobStatus, at time.Time) error
	ListJobs(ctx context.Context, limit int) ([]*job.Job, error)
	ListJobsByTask(ctx context.Context, task string, limit int) ([]*job.Job, error)
	DispatchJob(ctx context.Context, j *job.Job, outboxPayload []byte) (inserted bool, err error)
}

type RunStore interface {
	RecordRun(ctx context.Context, r job.JobResult) error
	ListRuns(ctx context.Context, limit int) ([]job.JobResult, error)
	ListRunsByTask(ctx context.Context, task string, limit int) ([]job.JobResult, error)
}

type OutboxStore interface {
	Enqueue(ctx context.Context, payload []byte) error
	FetchPending(ctx context.Context, limit int) ([]OutboxEntry, error)
	MarkSent(ctx context.Context, ids []int64) error
}

type OutboxEntry struct {
	ID      int64
	Payload []byte
}

type SQLStore struct {
	db *sql.DB
}

// Open connects, pings and migrates. Returns error immediately on failure.
func Open(connStr string) (*SQLStore, error) {
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	s := &SQLStore{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// OpenWithRetry retries Open (ping + migrate) until the timeout, logging each
// attempt. Use this at startup so services tolerate the DB still coming up.
func OpenWithRetry(connStr string, timeout time.Duration) (*SQLStore, error) {
	deadline := time.Now().Add(timeout)
	backoff := time.Second
	var lastErr error
	for {
		s, err := Open(connStr)
		if err == nil {
			return s, nil
		}
		lastErr = err
		if time.Now().Add(backoff).After(deadline) {
			break
		}
		log.Printf("database not ready (%v) — retrying in %s", lastErr, backoff)
		time.Sleep(backoff)
		if backoff < 8*time.Second {
			backoff *= 2
		}
	}
	return nil, fmt.Errorf("connect database after %s: %w", timeout, lastErr)
}

// migrate applies pending migrations in order, tracked via schema_migrations table.
// Multiple services start concurrently on a fresh database, so DDL is serialized
// with a cluster-wide advisory lock.
func (s *SQLStore) migrate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	const lockKey = 724200001
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey)
	}()

	if err := applyMigrations(s.db); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	return nil
}

func (s *SQLStore) Close() error { return s.db.Close() }

// ---- tasks ----

func (s *SQLStore) ListTasks(ctx context.Context) ([]*job.Task, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT name, schedule, COALESCE(url,''), method, headers, COALESCE(payload,''), priority, max_retries, enabled, last_run, next_run
		FROM tasks ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*job.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *SQLStore) GetTask(ctx context.Context, name string) (*job.Task, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT name, schedule, COALESCE(url,''), method, headers, COALESCE(payload,''), priority, max_retries, enabled, last_run, next_run
		FROM tasks WHERE name=$1`, name)
	t, err := scanTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

func (s *SQLStore) UpsertTask(ctx context.Context, t *job.Task) error {
	headers, _ := json.Marshal(t.Headers)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tasks (name, schedule, url, method, headers, payload, priority, max_retries, enabled, last_run, next_run)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (name) DO UPDATE SET
			schedule=EXCLUDED.schedule, url=EXCLUDED.url, method=EXCLUDED.method,
			headers=EXCLUDED.headers, payload=EXCLUDED.payload, priority=EXCLUDED.priority,
			max_retries=EXCLUDED.max_retries, enabled=EXCLUDED.enabled`,
		t.Name, t.Schedule, nullStr(t.URL), defaultStr(t.Method, "POST"), headers,
		nullStr(t.Payload), defaultStr(t.Priority, "normal"), t.MaxRetries, t.Enabled,
		nullTime(t.LastRun), nullTime(t.NextRun))
	return err
}

func (s *SQLStore) DeleteTask(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM tasks WHERE name=$1`, name)
	return err
}

func (s *SQLStore) ToggleTask(ctx context.Context, name string, enabled bool) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE tasks SET enabled=$2, next_run = CASE WHEN $2 THEN NULL ELSE next_run END
		WHERE name=$1`, name, enabled)
	return err
}

func (s *SQLStore) UpdateLastRun(ctx context.Context, name string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET last_run=$2 WHERE name=$1`, name, at)
	return err
}

func (s *SQLStore) UpdateNextRun(ctx context.Context, name string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET next_run=$2 WHERE name=$1`, name, at)
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanTask(sc scanner) (*job.Task, error) {
	t := &job.Task{}
	var url, payload, method, priority sql.NullString
	var headers []byte
	var lastRun, nextRun sql.NullTime
	err := sc.Scan(&t.Name, &t.Schedule, &url, &method, &headers, &payload, &priority, &t.MaxRetries, &t.Enabled, &lastRun, &nextRun)
	if err != nil {
		return nil, err
	}
	t.URL = url.String
	t.Payload = payload.String
	t.Method = method.String
	t.Priority = priority.String
	t.LastRun = lastRun.Time
	t.NextRun = nextRun.Time
	if len(headers) > 0 {
		_ = json.Unmarshal(headers, &t.Headers)
	}
	return t, nil
}

// ---- jobs ----

func (s *SQLStore) CreateJob(ctx context.Context, j *job.Job) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs (id, task_name, payload, priority, status, worker_id, run_at, retry_count, max_retries, created_at, updated_at, started_at, completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		j.ID(), j.Name(), nullStr(j.Payload()), defaultStr(j.Priority(), "normal"), j.Status().String(), nil,
		nullTime(j.RunAt()), j.RetryCount(), j.MaxRetries(), j.CreatedAt(), j.UpdatedAt(),
		nullTime(j.StartedAt()), nullTime(j.CompletedAt()))
	return err
}

// DispatchJob creates the job and enqueues the outbox message in a single DB transaction.
// Uses ON CONFLICT DO NOTHING for idempotency — duplicate job IDs are silently skipped.
// Returns inserted=true if the job was actually created.
func (s *SQLStore) DispatchJob(ctx context.Context, j *job.Job, outboxPayload []byte) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO jobs (id, task_name, payload, priority, status, worker_id, run_at, retry_count, max_retries, created_at, updated_at, started_at, completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (id) DO NOTHING`,
		j.ID(), j.Name(), nullStr(j.Payload()), defaultStr(j.Priority(), "normal"), j.Status().String(), nil,
		nullTime(j.RunAt()), j.RetryCount(), j.MaxRetries(), j.CreatedAt(), j.UpdatedAt(),
		nullTime(j.StartedAt()), nullTime(j.CompletedAt()))
	if err != nil {
		return false, fmt.Errorf("create job: %w", err)
	}

	rows, _ := res.RowsAffected()
	if rows == 0 {
		_ = tx.Rollback()
		return false, nil
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO outbox (payload) VALUES ($1)`, outboxPayload); err != nil {
		return false, fmt.Errorf("enqueue outbox: %w", err)
	}

	return true, tx.Commit()
}

func (s *SQLStore) GetJob(ctx context.Context, id string) (*job.Job, error) {
	row := s.db.QueryRowContext(ctx, jobSelect+` WHERE id=$1`, id)
	j, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

func (s *SQLStore) MarkRunning(ctx context.Context, id, worker string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE jobs SET status=$2, worker_id=$3, started_at=$4, updated_at=$4 WHERE id=$1`,
		id, job.RUNNING.String(), worker, at)
	return err
}

func (s *SQLStore) MarkRetrying(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE jobs SET status=$2, updated_at=$3 WHERE id=$1`, id, job.RETRYING.String(), at)
	return err
}

func (s *SQLStore) MarkFinished(ctx context.Context, id string, status job.JobStatus, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE jobs SET status=$2, completed_at=$3, updated_at=$3 WHERE id=$1`, id, status.String(), at)
	return err
}

func (s *SQLStore) ListJobs(ctx context.Context, limit int) ([]*job.Job, error) {
	return s.listJobs(ctx, jobSelect+` ORDER BY created_at DESC LIMIT $1`, limit)
}

func (s *SQLStore) ListJobsByTask(ctx context.Context, task string, limit int) ([]*job.Job, error) {
	return s.listJobs(ctx, jobSelect+` WHERE task_name=$1 ORDER BY created_at DESC LIMIT $2`, task, limit)
}

func (s *SQLStore) listJobs(ctx context.Context, query string, args ...any) ([]*job.Job, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*job.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

const jobSelect = `
	SELECT id, task_name, COALESCE(payload,''), priority, status, run_at, retry_count, max_retries, created_at, updated_at, started_at, completed_at
	FROM jobs`

func scanJob(sc scanner) (*job.Job, error) {
	var id, name, payload, priority, status string
	var runAt, createdAt, updatedAt, startedAt, completedAt sql.NullTime
	var retryCount, maxRetries int
	err := sc.Scan(&id, &name, &payload, &priority, &status, &runAt, &retryCount, &maxRetries, &createdAt, &updatedAt, &startedAt, &completedAt)
	if err != nil {
		return nil, err
	}
	return job.RestoreJob(id, name, payload, job.ParseStatus(status), priority,
		runAt.Time, retryCount, maxRetries, createdAt.Time, updatedAt.Time, startedAt.Time, completedAt.Time), nil
}

// ---- runs ----

func (s *SQLStore) RecordRun(ctx context.Context, r job.JobResult) error {
	var resp []byte
	if r.Response != nil {
		resp, _ = json.Marshal(r.Response)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO runs (job_id, task_name, status, worker_id, started_at, finished_at, duration_ms, response, error)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		r.JobID, r.TaskName, r.Status.String(), nullStr(r.WorkerID), nullTime(r.StartedAt), nullTime(r.FinishedAt),
		r.Duration.Milliseconds(), resp, nullStr(r.Error))
	return err
}

func (s *SQLStore) ListRuns(ctx context.Context, limit int) ([]job.JobResult, error) {
	return s.listRuns(ctx, runSelect+` ORDER BY id DESC LIMIT $1`, limit)
}

func (s *SQLStore) ListRunsByTask(ctx context.Context, task string, limit int) ([]job.JobResult, error) {
	return s.listRuns(ctx, runSelect+` WHERE task_name=$1 ORDER BY id DESC LIMIT $2`, task, limit)
}

func (s *SQLStore) listRuns(ctx context.Context, query string, args ...any) ([]job.JobResult, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []job.JobResult
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const runSelect = `
	SELECT job_id, task_name, status, worker_id, started_at, finished_at, duration_ms, response, error
	FROM runs`

func scanRun(sc scanner) (job.JobResult, error) {
	var r job.JobResult
	var status, taskName string
	var workerID, errorMsg sql.NullString
	var startedAt, finishedAt sql.NullTime
	var durationMS sql.NullInt64
	var resp []byte
	err := sc.Scan(&r.JobID, &taskName, &status, &workerID, &startedAt, &finishedAt, &durationMS, &resp, &errorMsg)
	if err != nil {
		return r, err
	}
	r.TaskName = taskName
	r.Status = job.ParseStatus(status)
	r.WorkerID = workerID.String
	r.StartedAt = startedAt.Time
	r.FinishedAt = finishedAt.Time
	r.Duration = time.Duration(durationMS.Int64) * time.Millisecond
	r.Error = errorMsg.String
	if len(resp) > 0 {
		var rr job.RunResult
		if json.Unmarshal(resp, &rr) == nil {
			r.Response = &rr
		}
	}
	return r, nil
}

// ---- outbox ----

func (s *SQLStore) Enqueue(ctx context.Context, payload []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO outbox (payload) VALUES ($1)`, payload)
	return err
}

func (s *SQLStore) FetchPending(ctx context.Context, limit int) ([]OutboxEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, payload FROM outbox WHERE sent_at IS NULL ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []OutboxEntry
	for rows.Next() {
		var e OutboxEntry
		if err := rows.Scan(&e.ID, &e.Payload); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *SQLStore) MarkSent(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	query := `UPDATE outbox SET sent_at = NOW() WHERE id IN (` + fmt.Sprintf("$%d", 1)
	args := []any{ids[0]}
	for i := 1; i < len(ids); i++ {
		query += `,$` + fmt.Sprintf("%d", i+1)
		args = append(args, ids[i])
	}
	query += `)`
	_, err := s.db.ExecContext(ctx, query, args...)
	return err
}

// ---- helpers ----

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func defaultStr(s, def string) any {
	if s == "" {
		return def
	}
	return s
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
