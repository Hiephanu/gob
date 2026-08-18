# AGENTS.md

## Project

Distributed job scheduler (Go). Three services + web dashboard, communicating via PostgreSQL and Kafka.

- `job-api` — REST API (HTTP :8080)
- `job-scheduler` — Cron loop + outbox poller + result sink
- `job-worker` — Stateless Kafka consumer, executes webhooks
- `web/` — React + Vite dashboard (proxies `/api` → job-api)

## Build & Run

```bash
make build          # all 3 binaries → bin/
make test           # go test ./...
make vet            # go vet ./...
make up             # docker compose up --build (full stack)
make down
```

Single service: `go build -o bin/job-api ./cmd/job-api`

Web dev: `cd web && npm install && npm run dev` (port 5173, requires job-api running)

Web build: `cd web && npm run build` (runs `tsc --noEmit` then vite)

## Tests

- `go test ./...` runs all tests (no external deps needed)
- `internal/flow/flow_test.go` — end-to-end pipeline test using in-memory store/queue (scheduler → outbox → poller → worker → sink)
- `internal/scheduler/schedule_test.go` — cron parser tests
- No CI workflows exist; no linter config beyond `go vet`

## Architecture: 
- Main work flow: 
  - Flow 1: Task → Cron dispatch (scheduler.dispatch) → Insert job + outbox row (1 transaction) → Outbox poller (1s interval) → Publish to Kafka
  - Flow 2: Jobs in kafka → worker consume → execute → Publish jobs to jobs.results 

**Store**: Single `SQLStore` struct implements `TaskStore`, `JobStore`, `RunStore`, `OutboxStore` interfaces. `MemoryStore` in `memory.go` mirrors all interfaces for tests.

**Dispatch flow**: `scheduler.dispatch()` calls `JobStore.DispatchJob()` — wraps INSERT INTO jobs + INSERT INTO outbox in a single DB transaction. Job IDs are deterministic (SHA-256 of taskName|nextRun) for idempotency. `ON CONFLICT (id) DO NOTHING` prevents duplicates.

**Outbox pattern**: `OutboxPoller` polls `outbox` table every 1s, publishes to Kafka, marks sent. Messages survive Kafka downtime.

**Migrations**: Versioned, embedded via `//go:embed`. Auto-applied on startup with `pg_advisory_lock`. New migration: add `NNN_name.up.sql` + `NNN_name.down.sql` in `database/migrations/`.

**Worker is stateless** — never touches DB. Only consumes from Kafka `jobs` topic, produces to `jobs.results` topic.

## Key Files

- `internal/store/store.go` — SQLStore, all interfaces, DispatchJob transaction
- `internal/store/migrations.go` — migration loader + applier
- `internal/scheduler/scheduler.go` — dispatch loop
- `internal/scheduler/outbox.go` — outbox poller
- `internal/worker/worker.go` — webhook executor
- `internal/result/result.go` — event sink (updates DB from worker events)
- `internal/queue/kafka.go` — Kafka producer/consumer
- `internal/queue/queue.go` — Message struct, Producer/Consumer interfaces
- `api/server.go` — HTTP handlers
- `web/src/api.ts` — frontend API client (all paths prefixed `/api/`)

## Conventions

- Go 1.26, pgx v5 driver, kafka-go library
- Module name: `gob`
- All store operations take `context.Context` as first param
- Errors: `store.ErrNotFound` for missing records; `store.ApiError` for HTTP errors
- Web frontend uses VITE_API_BASE_URL env var; default empty = Vite proxy
- Dockerfile is multi-service: `ARG SERVICE=job-api` selects binary to build

---

## Workflow (MUST follow)

### 1. Always Explore → Plan → Code → Verify → (human) Review
Before editing any file:
1. Read the relevant files to understand the current code — start from "Key Files" above rather than grepping the whole repo.
2. Write out a plan/approach and list the files you intend to change.
3. **Stop and wait for my approval of the plan** before editing code — unless I explicitly say "go ahead."
4. After coding, run `make test` and `make vet` yourself to verify before reporting the task done. If the change touches `web/`, also run `npm run build` there.
5. Verify passing is NOT the end of the task. Present the diff and wait for my review before this is considered done — see rule 5.

If a spec file already exists under `specs/active/`, read it first, and update the "Implementation plan" section in that same spec file instead of answering only in chat.

### 2. One thing per task
Don't bundle unrelated bugs/features into a single change — e.g. don't fix a `job-worker` bug and refactor `api/server.go` in the same pass. If I ask for multiple things at once, ask whether I want them split into separate steps.

### 3. Always self-verify before saying "done"
- Run `go test ./...` (or the specific package) for anything in `internal/` or `api/`.
- Run `make vet`.
- For changes touching the dispatch/outbox flow, run `internal/flow/flow_test.go` specifically — it's the only end-to-end coverage in the repo.
- If there's no test for the part you changed, write one before considering it complete.
- Don't claim something is "fixed" without having actually run these commands.

### 4. Stop after 2 consecutive failures on the same issue
Don't try the same approach a third time. Instead report back:
- What you tried and why it failed
- A different approach, or what additional context you need

### 5. Never merge on your own / never go outside scope
- Don't run `git push` to the main branch or merge PRs yourself — always leave that for me to approve.
- Don't add or modify a DB migration (`database/migrations/`) without calling it out explicitly — migrations auto-apply on startup via `pg_advisory_lock`, so a bad one affects every environment on next boot.
- Don't edit files outside the scope of the current task, even if it seems convenient.
- If you notice an unrelated issue, just note it — don't fix it unprompted.

### 6. Security
- Never hardcode secrets/API keys, DB credentials, or Kafka connection strings. Use environment variables.
- `job-worker` executes webhooks against URLs it's given — treat any change to how it builds/sends requests as security-sensitive (SSRF risk) and explain the logic clearly in your summary so I can review it more carefully than usual.
- Any change to `api/server.go` handlers should note what auth/validation exists on that route, even if none does yet.

### 7. Handling PR review feedback / CI failures
When I paste in review comments or a failed CI log for an existing PR:
- Treat each comment as its own small task — don't use it as a reason to also refactor nearby code.
- Fix on the same branch, don't start a new one or rewrite history unless I ask for a rebase.
- Re-run `make test` / `make vet` (and `npm run build` if `web/` was touched) after every fix, same as rule 1 — a review-feedback fix still needs to pass verify before I look at it again.
- If a comment is unclear or conflicts with something else in the code, ask me instead of guessing which interpretation to implement.
- If CI failed but you can't reproduce it locally, say so explicitly rather than guessing a fix — this project has no CI config in-repo (see Tests section), so ask me what the pipeline actually runs.

---

Last update: 2026-08-18