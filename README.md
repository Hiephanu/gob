# Gob - Distributed Job Scheduler

Hệ thống lập lịch & chạy job (webhook) phân tán viết bằng Go, tách thành **3 service độc lập** giao tiếp qua **PostgreSQL** và **Kafka**:

```
job-api                HTTP API: quản lý task, chạy ngay, xem job/run
   ↓
DB (PostgreSQL)        tasks, jobs, runs
   ↑
job-scheduler          đọc task từ DB → đến giờ → đẩy job lên Kafka
   ↓
Kafka (jobs, jobs.results)
   ↓
job-worker × N         tiêu thụ job từ Kafka, gọi webhook, báo kết quả lên Kafka
```

## Kiến trúc

| Thành phần     | Trách nhiệm                                                        | Kết nối           |
|----------------|---------------------------------------------------------------------|-------------------|
| `job-api`      | REST API CRUD task, kích hoạt chạy ngay, xem job & lịch sử run      | DB + Kafka (producer) |
| `job-scheduler`| Vòng lặp cron đọc task từ DB, tạo job + đẩy lên Kafka; sink kết quả từ worker ghi vào DB | DB + Kafka |
| `job-worker`   | Tiêu thụ job từ Kafka, gọi webhook, xử lý retry, gửi event kết quả  | Kafka (stateless, không chạm DB) |

Luồng dữ liệu:

1. `job-scheduler` đọc `tasks` từ DB, mỗi `GOB_TICK` (mặc định 30s) kiểm tra task nào đến hạn (`next_run`).
2. Task đến hạn → tạo dòng `jobs` (status `QUEUED`) → publish `queue.Message` lên topic `jobs`.
3. `job-worker` (consumer group `job-workers`) nhận message → gửi event `running` → gọi webhook.
4. Thành công → event `result` (COMPLETED). Thất bại → retry lại nếu còn lượt, ngược lại event `result` (FAILED).
5. `job-scheduler` consume topic `jobs.results` qua **result sink** → cập nhật `jobs` (RUNNING/RETRYING/COMPLETED/FAILED) và ghi `runs`.

Worker **stateless**: có thể scale ngang (nhiều instance / replicas) mà không cần DB.

## Cấu trúc dự án

```
gob/
├── cmd/
│   ├── job-api/            # Entrypoint HTTP API
│   ├── job-scheduler/      # Entrypoint scheduler + result sink
│   └── job-worker/         # Entrypoint worker (Kafka consumer)
├── api/                    # REST handlers (dùng store + producer)
├── internal/
│   ├── job/                # Domain: Job, Task, JobStatus, RunResult
│   ├── queue/              # Producer/Consumer interface; LocalQueue, KafkaQueue
│   ├── store/              # TaskStore/JobStore/RunStore; Postgres (pgx) + MemoryStore
│   ├── scheduler/          # Cron schedule + Scheduler (đọc DB, dispatch lên Kafka)
│   ├── worker/             # Worker: consume, thực thi webhook, retry, event
│   ├── result/             # Event + Sink: ghi kết quả worker vào DB
│   ├── config/             # Load tasks.json
│   └── env/                # Helper biến môi trường
├── database/
│   ├── schema.sql          # Schema tham khảo (không dùng trực tiếp)
│   └── migrations/         # Version-based migrations (embedded)
│       ├── embed.go
│       ├── 001_init.up.sql
│       └── 001_init.down.sql
├── configs/
│   └── tasks.json          # Task mặc định (seed khi scheduler khởi động)
├── docker-compose.yml      # Postgres + Kafka + 3 service + 2 worker + web
├── Dockerfile              # Build đa service (ARG SERVICE)
├── Makefile
├── script/build.ps1        # Build Windows (PowerShell)
└── web/                    # React + Vite dashboard (theo dõi & thao tác task/job)
```

## Yêu cầu

- Go >= 1.26
- (Chạy phân tán) Docker Compose — cung cấp PostgreSQL + Kafka
- Hoặc một Postgres + Kafka có sẵn (xem biến môi trường bên dưới)

## Build

```bash
# Tất cả 3 binary vào ./bin
make build

# Hoặc build từng service
go build -o bin/job-api ./cmd/job-api
go build -o bin/job-scheduler ./cmd/job-scheduler
go build -o bin/job-worker ./cmd/job-worker

# Windows
powershell -File script/build.ps1
```

## Chạy

### Cách 1: Docker Compose (khuyên dùng)

```bash
docker compose up --build
```

Bật: Postgres, Kafka (KRaft), `job-api:8080`, `job-scheduler`, 2 bản `job-worker`, và dashboard web tại `http://localhost:8081`. Task mặc định trong `configs/tasks.json` được seed vào DB khi scheduler khởi động.

### Cách 2: Chạy thủ công (cần Postgres + Kafka có sẵn)

```bash
# 1. API
DATABASE_URL=postgres://gob:gob@localhost:5432/gob?sslmode=disable \
KAFKA_BROKERS=localhost:9092 ./bin/job-api

# 2. Scheduler (seed task từ configs/tasks.json)
DATABASE_URL=... KAFKA_BROKERS=localhost:9092 SEED_CONFIG=configs/tasks.json ./bin/job-scheduler

# 3. Worker (chạy bao nhiêu tiến trình cũng được)
KAFKA_BROKERS=localhost:9092 ./bin/job-worker
KAFKA_BROKERS=localhost:9092 WORKER_ID=worker-2 ./bin/job-worker
```

Windows (PowerShell):

```powershell
$env:DATABASE_URL="postgres://gob:gob@localhost:5432/gob?sslmode=disable"
$env:KAFKA_BROKERS="localhost:9092"
.\bin\job-api.exe
```

## Biến môi trường

| Biến            | Service       | Mặc định                                        | Mô tả |
|-----------------|---------------|--------------------------------------------------|-------|
| `HTTP_ADDR`     | job-api       | `:8080`                                          | Cổng API |
| `DATABASE_URL`  | api, scheduler| `postgres://gob:gob@localhost:5432/gob?sslmode=disable` | Chuỗi kết nối Postgres |
| `KAFKA_BROKERS` | tất cả        | `localhost:9092`                                 | Danh sách broker, phân tách bằng `,` |
| `JOBS_TOPIC`    | tất cả        | `jobs`                                           | Topic job |
| `RESULTS_TOPIC` | scheduler, worker | `jobs.results`                               | Topic kết quả |
| `WORKER_GROUP`  | worker        | `job-workers`                                    | Consumer group (các worker cùng group chia nhau message) |
| `WORKER_ID`     | worker        | `<hostname>-<pid>`                               | Định danh worker (ghi vào run) |
| `GOB_TICK`      | scheduler     | `30s`                                            | Chu kỳ kiểm tra lịch |
| `SEED_CONFIG`   | scheduler     | `configs/tasks.json`                             | File task seed (chỉ thêm task chưa tồn tại) |
| `HTTP_LOG_FULL` | job-api       | _(trống)_                                        | `1` để log cả GET polling (mặc định bỏ qua GET nhanh/2xx) |

## Web Dashboard (`web/`)

React + Vite + TypeScript, tự động làm mới (polling) để theo dõi trạng thái live:

- **Tasks**: danh sách task, bật/tắt, chạy ngay, sửa, xóa, thêm task mới (form modal).
- **Jobs**: vòng đời từng lần chạy với badge trạng thái, lọc theo task, bấm vào để xem chi tiết.
- **Runs**: lịch sử chạy (worker, thời lượng, HTTP status/body, lỗi), mở rộng từng dòng.

Cải tiến polling & fetch API:

- Polling **tạm dừng khi tab ẩn** (`visibilitychange`), tự chạy lại khi quay lại tab.
- Mở nhiều tab browser: **chỉ 1 tab fetch**, các tab còn lại nhận data qua `BroadcastChannel` (leader election bằng `localStorage`) — giảm mạnh request/log khi mở nhiều tab.
- **Backoff** khi API lỗi liên tục (khoảng cách polling tăng dần, giới hạn 8×), tự reset khi thành công.
- Request có **timeout** (mặc định 10s) + **abort** khi hủy/unmount/reload — không bao giờ chồng request.
- **Retry tự động** (2 lần, exponential backoff) chỉ cho GET; POST/DELETE không retry để tránh thao tác trùng.
- Lỗi có cấu trúc (`ApiError` với status + body), hiển thị rõ "API lỗi / đang thử lại".
- Base URL cấu hình được qua `VITE_API_BASE_URL` (xem `web/.env.example`), mặc định dùng Vite proxy / nginx.

### Chạy dev (Vite proxy `/api` → `http://localhost:8080`)

```bash
cd web
npm install
npm run dev        # http://localhost:5173
```

Yêu cầu `job-api` đang chạy (docker compose hoặc chạy thủ công). Nếu để CORS chặn, API đã bật
`Access-Control-Allow-Origin: *` nên app cũng chạy được standalone.

### Build production + deploy

```bash
cd web
npm run build      # ra dist/
```

Trong Docker Compose, service `web` (nginx) phục vụ file tĩnh và proxy `/api` về `job-api`:
`http://localhost:8081`.

## API

Base URL: `http://localhost:8080`

```bash
# Task
curl http://localhost:8080/api/tasks                          # liệt kê
curl -X POST http://localhost:8080/api/tasks \                # thêm/sửa
  -H "Content-Type: application/json" \
  -d '{"name":"backup","schedule":"0 2 * * *","url":"https://example.com/api/backup","maxRetries":3}'
curl -X POST http://localhost:8080/api/tasks/backup/run       # chạy ngay (bỏ qua lịch)
curl -X POST http://localhost:8080/api/tasks/backup/toggle    # bật/tắt
curl -X DELETE http://localhost:8080/api/tasks/backup         # xóa

# Job (vòng đời từng lần chạy)
curl "http://localhost:8080/api/jobs?limit=100"
curl http://localhost:8080/api/jobs/<jobId>

# Run (lịch sử kết quả)
curl "http://localhost:8080/api/runs?limit=100"
curl "http://localhost:8080/api/runs/backup?limit=10"
```

`status` có thể là `PENDING`, `QUEUED`, `RUNNING`, `COMPLETED`, `FAILED`, `RETRYING`.

## Cú pháp lập lịch

Cron 5 trường: `phút giờ ngày-trong-tháng tháng ngày-trong-tuần` — hỗ trợ `*`, số, khoảng `a-b`, bước `*/n`, danh sách `1,2,3`, tên ngày `MON`..`SAT` (`7` = Chủ nhật).

```
"0 9 * * *"          # mỗi ngày 09:00
"*/5 * * * *"        # mỗi 5 phút
"0 8 * * 1-5"        # 08:00 thứ 2 - thứ 6
"30 22 * * mon-fri"  # 22:30 các ngày trong tuần
```

Cú pháp rút gọn: `@daily`, `@hourly`, `@weekly`, `@monthly`, `@yearly`, `@every 30s`, `@every 5m` (đơn vị: `ns, us, ms, s, m, h`).

## Migration (version-based)

Schema được quản lý bởi hệ thống migration có version, lưu trong bảng `schema_migrations`. Mỗi service tự động apply migrations khi khởi động (locked bằng `pg_advisory_lock` để tránh conflict).

### Cấu trúc file

```
database/migrations/
├── embed.go              # Go embed FS
├── 001_init.up.sql       # Migration 001: tạo tasks, jobs, runs
├── 001_init.down.sql     # Rollback migration 001
├── 002_xxx.up.sql        # Migration tiếp theo...
└── 002_xxx.down.sql
```

### Thêm migration mới

1. Tạo file `NNN_<ten>.up.sql` trong `database/migrations/` với DDL cần thay đổi.
2. Tạo file `NNN_<ten>.down.sql` với script rollback (nếu cần).
3. Commit — không cần sửa code, migration tự động apply khi service khởi động.

```sql
-- database/migrations/002_add_priority_index.up.sql
CREATE INDEX idx_jobs_priority ON jobs (priority, created_at DESC);

-- database/migrations/002_add_priority_index.down.sql
DROP INDEX IF EXISTS idx_jobs_priority;
```

Quy tắc đặt tên: `<version>_<mô tả>.up.sql` / `<version>_<mô tả>.down.sql`, version là số nguyên tăng dần (001, 002, 003...).

### Kiểm tra migration hiện tại

```sql
-- Xem các migration đã apply
SELECT * FROM schema_migrations ORDER BY version;

-- Xem version hiện tại
SELECT MAX(version) FROM schema_migrations;
```

## Kiểm thử

```bash
go test ./...
go vet ./...
```

`internal/flow/flow_test.go` chạy toàn bộ pipeline (scheduler → queue → worker → sink → store) bằng store và queue in-memory, không cần Postgres/Kafka.

## Ghi chú khi mở rộng

- Scheduler dùng vòng lặp `GOB_TICK` đọc DB nên có thể chạy nhiều instance; để tránh trùng lịch cần khóa (ví dụ `pg_advisory_lock`) khi giành task.
- Worker đã dùng consumer group — thêm replica trong compose là scale ngang ngay.
- Sink kết quả đang chạy trong tiến trình scheduler; có thể tách thành service riêng khi cần.
- Retry hiện tại là tức thời (worker đẩy lại message ngay); muốn back-off cần thêm trường `retry_at` và worker check trước khi xử lý.

## Script
- Kafka log: /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 \
  --topic jobs \
  --from-beginning