# Idempotent Worker — Exactly-Once Processing

## Goal
Ensure each job message is processed exactly once by the worker, preventing duplicate runs in the database when Kafka redelivers messages after a crash.

## Context / Constraints
- Related files:
  - `internal/worker/worker.go` — webhook executor, stateless
  - `internal/result/result.go` — Sink applies events to DB
  - `internal/store/store.go` — `RunStore` interface, `RecordRun` SQL
  - `internal/store/memory.go` — `MemoryStore` for tests
  - `internal/queue/kafka.go` — Kafka consumer with commit-after-process
  - `database/migrations/001_init.up.sql` — current `runs` table DDL
- Do not touch: worker package (must stay stateless, no DB access)
- Conventions:
  - Worker never touches DB — all writes go through result sink
  - Kafka consumer commits offset after `fn` callback returns nil
  - Existing `runs` table has `job_id TEXT` with index but no unique constraint

## Detailed requirements
- [ ] Add `UNIQUE` constraint on `runs(job_id)` via migration 003
- [ ] `RecordRun` uses `INSERT ... ON CONFLICT (job_id) DO NOTHING` for idempotent inserts
- [ ] `HasRun(ctx, jobID) (bool, error)` added to `RunStore` interface
- [ ] `SQLStore.HasRun` queries `SELECT EXISTS(SELECT 1 FROM runs WHERE job_id=$1)`
- [ ] `MemoryStore.HasRun` checks in-memory slice
- [ ] Result sink skips `RecordRun` if `HasRun` returns true (belt-and-suspenders)
- [ ] `go test ./...` passes
- [ ] `make vet` clean
- [ ] Spec file created before coding

## Definition of Done
- `go test ./internal/flow/` passes (end-to-end pipeline)
- `go test ./internal/result/` passes (if exists)
- `make vet` clean
- No duplicate runs possible even if worker processes same message twice

## Implementation plan (agent fills this in after Explore/Plan)
1. Create migration `003_idempotent_runs.up.sql` — `ALTER TABLE runs ADD CONSTRAINT uq_runs_job_id UNIQUE (job_id)`
2. Create migration `003_idempotent_runs.down.sql` — `ALTER TABLE runs DROP CONSTRAINT uq_runs_job_id`
3. Add `HasRun(ctx, jobID) (bool, error)` to `RunStore` interface in `store.go`
4. Implement `SQLStore.HasRun` in `store.go`
5. Implement `MemoryStore.HasRun` in `memory.go`
6. Update `RecordRun` in `store.go` to use `ON CONFLICT (job_id) DO NOTHING`
7. Update `Sink.Apply` in `result.go` — check `HasRun` first, skip if run already exists, otherwise proceed with `MarkFinished` + `RecordRun`
8. Worker flow: receive message → check `HasRun` (via result sink) → if not exists, execute webhook via `execTask()` in `worker/exec.go:16` → produce result event to results topic
9. Run `go test ./...` and `make vet`
10. Update spec progress log

## Progress log
- [ ] 1. Create migration 003 — pending
- [ ] 2. Add HasRun to RunStore interface — pending
- [ ] 3. Implement SQLStore.HasRun — pending
- [ ] 4. Implement MemoryStore.HasRun — pending
- [ ] 5. Update RecordRun for idempotency — pending
- [ ] 6. Update Sink.Apply with HasRun check — pending
- [ ] 7. Run tests and vet — pending

## Status
- [x] Planning
- [ ] Coding
- [ ] Reviewed
- [ ] Merged — move to `specs/done/`
