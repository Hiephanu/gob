# Transactional Outbox + Scheduler Dispatch

## Goal
Document the core scheduling pipeline that converts task cron schedules into reliably-dispatched jobs via the Transactional Outbox pattern, ensuring exactly-once delivery to Kafka even across service restarts and Kafka downtime.

## Context / Constraints
- Related files:
  - `internal/scheduler/scheduler.go` — dispatch loop (30s tick), `dispatch()` method
  - `internal/scheduler/outbox.go` — OutboxPoller (1s interval, batch 50)
  - `internal/store/store.go` — `DispatchJob()` transaction, `OutboxStore` interface
  - `internal/job/job.go` — `NewIdempotentJob()` deterministic ID via SHA-256
  - `internal/flow/flow_test.go` — end-to-end pipeline test
  - `database/migrations/002_outbox.up.sql` — outbox table DDL
- Do not touch: worker or result sink packages (separate concern)
- Conventions:
  - All store operations take `context.Context` as first param
  - Job IDs are deterministic: SHA-256 of `taskName|nextRun` in UTC RFC3339Nano
  - `ON CONFLICT (id) DO NOTHING` for idempotent inserts
  - Outbox uses `sent_at IS NULL` partial index for pending lookup
  - Scheduler tick is configurable via `SetTick()`, default 30s
  - Outbox poll interval is hardcoded at 1s, batch size 50

## Detailed requirements
- [x] Scheduler calls `ListTasks`, filters enabled tasks, checks `NextRun` vs `time.Now()`
- [x] Due tasks produce a `NewIdempotentJob` with deterministic ID from `taskName|nextRun`
- [x] `DispatchJob` wraps INSERT INTO jobs + INSERT INTO outbox in a single DB transaction
- [x] Duplicate job IDs (same task + same nextRun) are silently skipped via `ON CONFLICT DO NOTHING`
- [x] After successful dispatch, `UpdateNextRun` and `UpdateLastRun` are called on the task
- [x] OutboxPoller polls `outbox` table every 1s for `sent_at IS NULL` rows (batch 50)
- [x] Each outbox entry payload is unmarshalled to `queue.Message` and produced to Kafka
- [x] Successfully produced entries are marked `sent_at = NOW()` via `MarkSent`
- [x] Unparseable entries are skipped (marked sent) to avoid infinite reprocessing
- [x] Kafka produce failures break the batch — remaining entries retried on next poll cycle
- [x] `DispatchJob` returns `(inserted bool, err error)` — `false` means idempotent skip
- [x] Migrations are serialized with `pg_advisory_lock` so concurrent service boots are safe

## Definition of Done
- `go test ./internal/flow/` passes (end-to-end pipeline: scheduler → outbox → poller → worker → sink)
- `go test ./internal/scheduler/` passes (cron parser tests)
- `go vet ./...` clean
- No TODOs or debug logging left in scheduler/outbox code

## Implementation plan (agent fills this in after Explore/Plan)
1. Read `scheduler.go`, `outbox.go`, `store.go`, `job.go` to understand current implementation
2. Verify invariants match the spec (deterministic ID, transactional dispatch, idempotency)
3. Run `go test ./...` and `go vet ./...` to confirm everything passes
4. Update "Progress log" as findings are confirmed

## Progress log
- [x] 1. Read scheduler.go, outbox.go, store.go, job.go — done
- [x] 2. Verify invariants match the spec — done
- [x] 3. Run `go test ./...` and `go vet ./...` — done

## Status
- [x] Planning
- [x] Coding
- [x] Reviewed
- [x] Merged — move to `specs/done/`
