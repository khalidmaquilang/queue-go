# queue-go Job Tracking and Dashboard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Laravel for Go package that tracks every queued job from dispatch to finish and serves a dashboard where jobs can be inspected and failed jobs retried or deleted.

**Architecture:** The package registers a pass-through `queue.Driver` over each `database` and `redis` queue connection. The wrapper records push, reserve, release, delete and clear into two tables of its own; listeners for `queue.JobProcessed` and `queue.JobFailed` add outcome, duration and error. A JSON API reads those tables and the framework's failed-jobs store, and an embedded React single-page app polls it.

**Tech Stack:** Go 1.27, `go.laravel.com` v0.4.0, SQLite (tests), React 19 + TypeScript + Tailwind 4 built with Vite 8 and embedded with `go:embed`.

**Spec:** `docs/superpowers/specs/2026-12-19-queue-go-job-tracking-dashboard-design.md`

## Global Constraints

- Module path `github.com/khalidmaquilang/queue-go`; Go package name `queuego`.
- Framework `go.laravel.com` v0.4.0. Before using any framework API, read its guide in the bundled docs (`go list -m -f '{{.Dir}}' go.laravel.com` then `docs/`). Never guess from Laravel PHP.
- Tracking must never break the queue: a failed or panicking tracking write is logged and swallowed; push, reserve and settle return exactly what the inner driver returned.
- The wrapper forwards `queue.BulkPusher`, `queue.Sizer`, `io.Closer`, and `queue.Failer` on reserved jobs when the inner value implements them, and adds none it lacks.
- Read the time with `date.Now(ctx)`, never `time.Now()`.
- All payload parsing lives in `payload.go`.
- Names owned by the package start with `queue-go` / `queue_go`: tables `queue_go_jobs`, `queue_go_attempts`; command `queue-go:prune`; route names `queue-go.*`; asset and view namespace `queue-go`; env vars `QUEUE_GO_*`.
- Defaults: path `queue-go`; keep completed 60 minutes; keep failed 10080 minutes; keep stale 10080 minutes.
- `Register` may run more than once on one value: assign, never append.
- Comments only for a non-obvious why. Run `gofmt -w .` and `go vet ./...` before each commit.
- The git repository is the folder `D:\Project Go\queue-go\queuego`. Every path in this plan is relative to it, and every command runs in it, unless a step says "in the app". It is a plain Go package laid out like `github.com/spatie/browsershot-go`: source and tests flat at its root.
- The Laravel application in the parent folder `D:\Project Go\queue-go` is the local trial app. It is outside the repository, never committed, and not modified except where Task 9 says so.
- Commit locally after each task. Do not push and do not add a remote.

## Review Focus

1. **Tracking tables missing or unreachable** (app installed the package but has not migrated): dispatch and `queue:work` still succeed. Test in Task 5.
2. **Dispatch inside a database transaction**: the lazily built inner driver is not bound to that transaction, and the job is workable after commit. Test in Task 2.
3. **Unparseable payload** (non-JSON, or JSON without `id`): passed through untouched, no row written, no panic. Tests in Tasks 3 and 4.
4. **Settle and failure arriving in either order**: a job that failed stays `failed` even when the delete is recorded after `JobFailed`. Test in Task 4.
5. **Hostile or sloppy request input**: `page=0`, `page=-3`, `page=abc`, an unknown `status`, and an unknown job ID give a clamped page or a 404, never a 500. Test in Task 7.

## File Structure

```
go.mod                       the package's module
queuego.go                   Package, New, Register, From
config.go                    Config, readConfig
payload.go                   parsePayload: the only reader of the payload JSON
driver.go                    tracking driver, Track, reserved-job wrapper
connections.go               lazy inner drivers for database and redis connections
store.go                     writes and reads on the two tracking tables
listeners.go                 JobProcessed / JobFailed handlers
prune.go                     prune logic, queue-go:prune command, schedule
http.go                      routes, access check, JSON handlers
migrations/migrations.go     All: the two tables
views/app.html               dashboard shell
frontend/                    React source (not embedded)
dist/                        built assets (committed, embedded)
*_test.go                    package tests beside the code
README.md, LICENSE.md, CHANGELOG.md, AGENTS.md
.github/workflows/ci.yml     go vet + go test on push and pull request
docs/                        design and plan documents
```

---

### Task 1: Repository layout

**Files:**
- Create: `go.mod`, `queuego.go`, `queuego_test.go`, `helpers_test.go`, `.gitignore`, `.gitattributes`, `LICENSE.md`, `CHANGELOG.md`, `AGENTS.md`, `.github/workflows/ci.yml`
- Already present: `docs/` (the design and this plan)
- `AGENTS.md` is written for a package: flat layout, `go test ./...`, `go vet ./...`, `gofmt -w .`, the frontend build in `frontend/`, and a pointer to the framework's bundled docs. `LICENSE.md` is MIT, copied from the parent folder's `LICENSE.md` with the copyright holder set to the repository owner.

**Interfaces:**
- Produces:
  - `func New(configure ...func(cfg *Config)) *Package`
  - `func (p *Package) Register(app *laravel.Registrar) error`
  - `func From(ctx context.Context) *Package`
  - `type Config struct{}` (fields arrive in Task 6)
  - test helper `func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client` in `helpers_test.go`, package `queuego_test`: SQLite in memory (`DATABASE_URL=sqlite::memory:`, `sqlite.Driver`), `laraveltest.RefreshDatabase`, `Migrations` containing `queue.CreateTables` as `0001_01_01_000003_create_jobs_table`, `Packages: []laravel.Package{queuego.New()}`, and `Jobs` listing the test jobs later tasks add.

- [ ] **Step 1:** Confirm `git status` in `queuego/` shows only `docs/`.
- [ ] **Step 2:** Create the module (`go mod init github.com/khalidmaquilang/queue-go`, `go get go.laravel.com@v0.4.0`). Write `.gitignore` covering `node_modules`, `*.exe`, `.env`, `.idea`.
- [ ] **Step 3: Write the failing test** in `queuego_test.go`:

```go
func TestThePackageRegisters(t *testing.T) {
	client := newApp(t)

	if queuego.From(client.Context()) == nil {
		t.Fatal("From returned nil")
	}
}
```

- [ ] **Step 4:** Run `go test ./...`. Expected: FAIL, `queuego.New` undefined.
- [ ] **Step 5:** Implement `Package`, `New`, `Register` (calls `app.Services(p)`), `From` (`laravel.ServicesOf[*Package]`).
- [ ] **Step 6:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 7:** Add `.github/workflows/ci.yml` running `go vet ./...` and `go test ./...` on Go 1.27, a `CHANGELOG.md` with an Unreleased heading, `LICENSE.md`, `.gitattributes` and `AGENTS.md`.
- [ ] **Step 8:** Commit: `chore: set up queue-go as a Go package`.

---

### Task 2: Proof that wrapping the database driver works

This is the spec's gate. **If the wrapper cannot be made to work with a lazily built inner driver, stop and report to the owner; do not start Task 3.**

**Files:**
- Create: `driver.go`, `connections.go`, `driver_internal_test.go` (package `queuego`), `testjobs_test.go`
- Modify: `queuego.go`

**Interfaces:**
- Produces:

```go
// recorder is what the driver tells about each job. Every method may fail;
// the driver logs the error and carries on.
type recorder interface {
	recordPush(ctx context.Context, connection, queue string, payload []byte, delay time.Duration) error
	recordReserve(ctx context.Context, connection, queue string, payload []byte, attempts int) error
	recordRelease(ctx context.Context, payload []byte, delay time.Duration) error
	recordSettled(ctx context.Context, payload []byte) error
	recordClear(ctx context.Context, connection, queue string) error
}

// tracked wraps the driver that inner returns, built on first use.
type tracked struct {
	connection string
	inner      func(ctx context.Context) (queue.Driver, error)
	rec        func() recorder
}

func databaseDriver(connection, table string) func(ctx context.Context) (queue.Driver, error)
```

  - `Package` gains an unexported field `rec recorder`. When nil, a no-op recorder is used.
  - `tracked` implements `queue.Driver`, `queue.BulkPusher` and `queue.Sizer`. Its `Reserve` returns a wrapper whose `Release` and `Delete` call the recorder after the inner call succeeded and reported the job still held.
  - In `Register`, for each `app.Config().Queue.Connections` entry with `Driver == "database"`, call `app.QueueConnection(name, queue.Connection{Driver: &tracked{...}, Queue: c.Queue})`.

- [ ] **Step 1: Write the failing tests** in `driver_internal_test.go`, using a `fakeRecorder` that appends call names to a slice, an app built with `laraveltest.Queue("database")`, and two jobs in `testjobs_test.go`: `Succeeds{}` and `FailsOnce{}` (`Tries: 2`, returns an error on attempt 1).

```go
func TestAJobRunsThroughTheWrapper(t *testing.T)
// dispatch Succeeds; client.Command("queue:work --stop-when-empty").AssertSuccessful()
// client.AssertDatabaseCount("jobs", 0)
// recorder saw exactly: push, reserve, settled

func TestARetriedJobIsReleasedThenSettled(t *testing.T)
// dispatch FailsOnce; work until empty
// recorder saw: push, reserve, release, reserve, settled

func TestDispatchingInsideATransactionStillWorks(t *testing.T)
// db.Transaction(ctx, func(ctx) { queue.Dispatch(ctx, Succeeds{}) }); work until empty
// jobs table is empty and the recorder saw push, reserve, settled

func TestClearingAQueueIsRecorded(t *testing.T)
// dispatch Succeeds twice; client.Command("queue:clear database --force")
// recorder's last call is clear with connection "database" and queue "default"
```

- [ ] **Step 2:** Run `go test ./... -run 'Wrapper|Released|Transaction|Clearing'`. Expected: FAIL to compile.
- [ ] **Step 3:** Implement `databaseDriver`: `sync.OnceValues`-style caching of `queue.NewDatabaseDriver(db.From(db.Connection(db.Outside(ctx), connection)), table)`. Confirm each of those three `db` functions against `docs/database.md` and `db/context.go` first.
- [ ] **Step 4:** Implement `tracked` and its reserved-job wrapper, and the registration loop.
- [ ] **Step 5:** Run the tests. Expected: PASS.
- [ ] **Step 6:** Commit: `feat: wrap the database queue driver`.

---

### Task 3: Driver contract

**Files:**
- Modify: `driver.go`, `connections.go`, `queuego.go`
- Create: `driver_test.go` (package `queuego_test`)

**Interfaces:**
- Consumes: `recorder`, `tracked` from Task 2.
- Produces:
  - `func Track(name string, driver queue.Driver) queue.Driver` — wraps an already-built driver. The returned value implements `queue.BulkPusher`, `queue.Sizer` and `io.Closer` exactly when `driver` does (one concrete wrapper type per combination). It records through the `*Package` found in the call's context and passes through silently when the context carries no application.
  - `func redisDriver(connection string, blockFor time.Duration) func(ctx context.Context) (queue.Driver, error)` using `redisqueue.New(redis.Connection(ctx, connection), blockFor)`.
  - Reserved-job wrapper implements `queue.Failer` exactly when the inner job does; `Fail` records as settled.
  - `Register` also wraps `Driver == "redis"` connections, except when `cfg.Redis.Connections` has no entry for the connection's `Connection` name, which is left unwrapped.
  - Every recorder call goes through one helper that recovers panics and logs errors with `slog.ErrorContext`.
  - A panic while building the inner driver (context without an application) becomes an ordinary error from the driver method.

- [ ] **Step 1: Write the failing tests**

```go
func TestTheWrapperKeepsTheDriverContract(t *testing.T)
// queuetest.TestDriver(t, queuego.Track("database", queue.NewDatabaseDriver(conn, "jobs")))
// conn: a SQLite *db.DB with the queue tables created

func TestTrackAddsNoOptionalInterfaces(t *testing.T)
// a minimal driver implementing only queue.Driver:
// _, bulk := Track("x", d).(queue.BulkPusher); _, sizer := ...(queue.Sizer); _, closer := ...(io.Closer)
// all three false; and all three true for a driver that implements all three

func TestAFailingRecorderDoesNotFailTheQueue(t *testing.T)   // internal test
// recorder whose every method returns errors.New("down"): dispatch returns nil, work succeeds, jobs table empty

func TestAPanickingRecorderDoesNotFailTheQueue(t *testing.T) // internal test
// recorder whose every method panics: same assertions

func TestADriverCallWithoutAnApplicationReturnsAnError(t *testing.T) // internal test
// (&tracked{inner: databaseDriver("", "jobs")}).Push(context.Background(), "default", []byte("a"), 0)
// returns a non-nil error and does not panic

func TestAnUnconfiguredRedisConnectionIsLeftAlone(t *testing.T)
// QUEUE_CONNECTION=redis with config.Redis.Connections emptied in configure:
// laravel.New returns the framework's own error naming config.Redis.Connections
```

- [ ] **Step 2:** Run `go test ./...`. Expected: FAIL.
- [ ] **Step 3:** Implement `Track` and the per-combination wrapper types.
- [ ] **Step 4:** Implement the guarded recorder helper and the panic-to-error conversion.
- [ ] **Step 5:** Implement `redisDriver` and the redis branch of registration. Add `TestARedisJobRunsThroughTheWrapper`, skipped unless `REDIS_URL` is set.
- [ ] **Step 6:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 7:** Commit: `feat: keep the driver contract when tracking`.

---

### Task 4: Tracking tables and store

**Files:**
- Create: `migrations/migrations.go`, `payload.go`, `store.go`, `payload_test.go`, `store_internal_test.go`
- Modify: `queuego.go` (register `migrations.All`)

**Interfaces:**
- Produces:

```go
// migrations
var All = []db.Migration{{Name: "2026_12_19_000000_create_queue_go_tables", Run: createTables}}

// payload.go
type jobPayload struct {
	ID           string
	Name         string
	Data         []byte // raw JSON of the "data" key
	BatchID      string
	DispatchedAt time.Time
}
func parsePayload(data []byte) (jobPayload, bool) // false when not JSON or "id" is empty

// store.go
type Status string
const (
	StatusPending   Status = "pending"
	StatusDelayed   Status = "delayed"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

type Job struct {
	ID, Name, Connection, Queue string
	Status       Status
	Data         []byte
	BatchID      string
	DispatchedAt time.Time
	AvailableAt  *time.Time
	ReservedAt   *time.Time
	FinishedAt   *time.Time
	Attempts     int
	Error        string
	UpdatedAt    time.Time
}

type Attempt struct {
	JobID     string
	Number    int
	StartedAt time.Time
	Duration  time.Duration
	Outcome   string
	Error     string
}

type store struct{} // implements recorder; reaches the database with db.From(db.Outside(ctx))

func (store) recordProcessed(ctx context.Context, e queue.JobProcessed) error
func (store) recordFailed(ctx context.Context, e queue.JobFailed) error
func (store) findJob(ctx context.Context, id string) (Job, []Attempt, bool, error)
```

- Tables: `queue_go_jobs` (primary key `id`, one column per `Job` field, `updated_at`), `queue_go_attempts` (`job_id`, `number`, `started_at`, `duration_ms`, `outcome`, `error`). Indexes: jobs on (`status`, `updated_at`) and (`connection`, `queue`, `status`); attempts on `job_id`.
- Rules the store enforces:
  - `recordPush`: upsert by ID; status `delayed` with `available_at = now + delay` when `delay > 0`, else `pending`; clears `finished_at`, `reserved_at`, `error`, and resets `attempts` to 0 (a retried failed job reuses its ID).
  - `recordReserve`: status `running`, `attempts` from the argument, `reserved_at` set only if null. Inserts the row if the push was never seen.
  - `recordRelease`: `pending`, or `delayed` when `delay > 0`.
  - `recordSettled`: `completed` with `finished_at`, unless the row is `failed`.
  - `recordClear`: delete `pending` and `delayed` rows of that connection and queue.
  - `recordProcessed`: insert an attempt (`started_at = now - Duration`, outcome = `string(e.Outcome)` as the framework names it, error text). Outcomes `queue.Succeeded`, `queue.Deleted`, `queue.Debounced`, `queue.MissingModels` set the job `completed` unless it is `failed`; `queue.Failed` sets it `failed` with the error.
  - `recordFailed`: `failed`, `finished_at`, `error`.
  - Every method touching a row sets `updated_at`. An unparseable payload is a silent no-op returning nil.

- [ ] **Step 1: Write the failing tests**

```go
// payload_test.go
func TestParsePayload(t *testing.T)
// `{"version":1,"id":"01a","job":"app/jobs.Send","data":{"A":1},"dispatched_at":1797638400,"batch":"b1"}`
//   -> ok, ID "01a", Name "app/jobs.Send", Data `{"A":1}`, BatchID "b1", DispatchedAt = time.Unix(1797638400, 0)
// `a`, ``, `{}`, `{"job":"x"}` -> not ok
// `{"id":"01a"}` -> ok with empty Name and zero DispatchedAt

// store_internal_test.go — each uses newApp's context and store{}
func TestAPushedJobIsPending(t *testing.T)
func TestADelayedPushIsDelayedUntilItsTime(t *testing.T)   // delay 10m -> StatusDelayed, AvailableAt = now+10m
func TestAReservedJobIsRunningWithItsAttemptCount(t *testing.T)
func TestAReleasedJobGoesBackToPending(t *testing.T)
func TestASettledJobIsCompleted(t *testing.T)
func TestAFailedJobStaysFailedWhenSettledAfterwards(t *testing.T) // recordFailed then recordSettled -> StatusFailed
func TestAFailedJobStaysFailedWhenSettledFirst(t *testing.T)      // recordSettled then recordFailed -> StatusFailed
func TestProcessedRecordsAnAttempt(t *testing.T)   // Duration 250ms, Outcome queue.Retrying, Err "boom" -> one Attempt with those values
func TestPushingAFailedJobAgainResetsIt(t *testing.T) // failed, then recordPush same ID -> pending, Attempts 0, Error ""
func TestClearingRemovesOnlyWaitingJobs(t *testing.T) // pending+delayed deleted; running and completed kept
func TestAnUnparseablePayloadWritesNothing(t *testing.T) // recordPush(..., []byte("a"), 0) -> nil error, table empty
```

- [ ] **Step 2:** Run `go test ./...`. Expected: FAIL to compile.
- [ ] **Step 3:** Write the migration with the schema builder (`docs/schema.md`, `docs/migrations.md`) and register `app.Migrations(migrations.All...)`.
- [ ] **Step 4:** Implement `parsePayload`.
- [ ] **Step 5:** Implement `store` with `db.Table` (`docs/queries.md`).
- [ ] **Step 6:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 7:** Commit: `feat: store tracked jobs and attempts`.

---

### Task 5: Track jobs end to end

**Files:**
- Create: `listeners.go`, `tracking_test.go` (package `queuego_test`)
- Modify: `queuego.go`, `testjobs_test.go`

**Interfaces:**
- Consumes: `store`, `tracked`, `Track`.
- Produces:
  - `Register` sets the recorder to `store{}` unless a test injected one, and calls `app.Listeners(laravel.Listen(onProcessed), laravel.Listen(onFailed))`.
  - `func onProcessed(ctx context.Context, e queue.JobProcessed) error` and `func onFailed(ctx context.Context, e queue.JobFailed) error`: call the store, log and return nil on error.
  - `func (p *Package) Job(ctx context.Context, id string) (Job, []Attempt, bool, error)` — exported read used by tests and the API.

- [ ] **Step 1: Write the failing tests** (all with `laraveltest.Queue("database")`; add `AlwaysFails{}` with `Tries: 1` to the test jobs)

```go
func TestASuccessfulJobIsTrackedToCompletion(t *testing.T)
// after dispatch: Status pending. after work: completed, Attempts 1, one Attempt with outcome of queue.Succeeded, FinishedAt set

func TestARetriedJobRecordsBothAttempts(t *testing.T)
// FailsOnce: completed, Attempts 2, two Attempt rows: queue.Retrying with an error, then queue.Succeeded

func TestAPermanentlyFailedJobIsFailed(t *testing.T)
// AlwaysFails: Status failed, Error contains the job's error text

func TestRetryingAFailedJobTracksItAgain(t *testing.T)
// AlwaysFails fails; queue.Retry(ctx, failedJob); Status pending with Attempts 0

func TestADelayedJobIsDelayed(t *testing.T)
// queue.Delay(10*time.Minute).Dispatch -> Status delayed

func TestTheQueueWorksWithoutTheTrackingTables(t *testing.T)
// drop queue_go_jobs and queue_go_attempts; dispatch returns nil; work succeeds; jobs table empty
```

- [ ] **Step 2:** Run `go test ./...`. Expected: FAIL.
- [ ] **Step 3:** Implement the listeners, `Job`, and the wiring.
- [ ] **Step 4:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat: track jobs from dispatch to finish`.

---

### Task 6: Configuration and trimming

**Files:**
- Create: `config.go`, `prune.go`, `config_test.go`, `prune_test.go`
- Modify: `queuego.go`, `store.go`

**Interfaces:**
- Produces:

```go
type Config struct {
	Path          string        // QUEUE_GO_PATH, default "queue-go"
	KeepCompleted time.Duration // QUEUE_GO_KEEP_COMPLETED in minutes, default 60
	KeepFailed    time.Duration // QUEUE_GO_KEEP_FAILED in minutes, default 10080
	KeepStale     time.Duration // QUEUE_GO_KEEP_STALE in minutes, default 10080
	Authorize     func(r *web.Request) bool
}

func (p *Package) Config() Config
func (p *Package) Prune(ctx context.Context) (int64, error) // rows deleted from queue_go_jobs
```

- `Register` reads the environment, applies the `configure` functions, trims leading and trailing `/` from `Path`, then returns an error when `Path` is empty or contains whitespace, or any duration is not positive.
- `Prune` deletes, with their attempts: `completed` rows with `finished_at` older than `KeepCompleted`; `failed` rows with `finished_at` older than `KeepFailed`; `pending`, `delayed` and `running` rows with `updated_at` older than `KeepStale`.
- Command `queue-go:prune` prints the number deleted. Scheduled hourly with `app.Schedule` (`docs/scheduling.md`).

- [ ] **Step 1: Write the failing tests**

```go
func TestConfigDefaults(t *testing.T)
// Path "queue-go", KeepCompleted time.Hour, KeepFailed and KeepStale 7*24*time.Hour, Authorize nil

func TestConfigReadsTheEnvironment(t *testing.T)
// QUEUE_GO_PATH=/admin/queues/ -> "admin/queues"; QUEUE_GO_KEEP_COMPLETED=5 -> 5*time.Minute

func TestABadSettingStopsTheApplication(t *testing.T)
// table: QUEUE_GO_PATH="/", QUEUE_GO_PATH="a b", QUEUE_GO_KEEP_COMPLETED=0, QUEUE_GO_KEEP_FAILED=-1
// laravel.New returns an error naming the variable

func TestPruneRemovesOldRowsAndKeepsRecentOnes(t *testing.T)
// with client.Travel: completed 61m old gone, 59m old kept; failed 8d gone, 6d kept;
// pending untouched 8d gone, running untouched 6d kept; attempts of deleted jobs gone

func TestThePruneCommandReportsItsCount(t *testing.T)
// client.Command("queue-go:prune").AssertSuccessful() and output contains the count
```

- [ ] **Step 2:** Run `go test ./...`. Expected: FAIL.
- [ ] **Step 3:** Implement `readConfig`, validation and `Config()`.
- [ ] **Step 4:** Implement `Prune`, the command and the schedule.
- [ ] **Step 5:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 6:** Commit: `feat: configure and trim tracked jobs`.

---

### Task 7: JSON API and access

**Files:**
- Create: `http.go`, `http_test.go`
- Modify: `store.go`, `queuego.go`

**Interfaces:**
- Consumes: `Config`, `store`, `Job`, `Attempt`.
- Produces: routes in the web group under `/<Path>`, all behind the access check, named `queue-go.*`:

| Method and path | Response |
| --- | --- |
| `GET api/queues` | `{"queues":[{"connection","queue","pending","delayed","running"}]}` |
| `GET api/jobs?status=pending\|completed&page=N` | `{"data":[job],"page","per_page":50,"total"}` |
| `GET api/jobs/{id}` | `job` plus `"data"` (the job's JSON) and `"attempt_log":[{"number","started_at","duration_ms","outcome","error"}]`; 404 when unknown |
| `GET api/failed?page=N` | `{"data":[{"id","name","connection","queue","error","failed_at","attempts"}],"page","per_page":50,"total","retryable":bool,"reason":string}` |
| `POST api/failed/{id}/retry` | 204; 404 when unknown; 409 with `{"message"}` when the retry is refused |
| `DELETE api/failed/{id}` | 204; 404 when unknown |
| `POST api/failed/retry` | `{"retried":n,"failed":m}` |

  - `job` JSON: `id`, `name`, `connection`, `queue`, `status`, `batch_id`, `dispatched_at`, `available_at`, `reserved_at`, `finished_at`, `attempts`, `error`. Times are RFC 3339 or `null`.
  - `status=pending` lists `pending`, `delayed` and `running`, newest dispatch first; `status=completed` lists `completed`, newest finish first; any other value is treated as `pending`. A page below 1 or not a number is page 1; a page past the end returns empty `data`.
  - Queues listed: each tracked connection's default queue (`queue.From(ctx).QueueOf`) plus every distinct connection and queue in `queue_go_jobs`. Counts come from `queue.From(ctx).Sizes` when it reports `ok`, otherwise from the table.
  - Failed list: `queue.From(ctx).Failed().All`, paginated in memory, `attempts` and `name` filled from the tracked row when one exists (`name` falls back to `FailedJob.Name()`). Retry uses `queue.Retry`, delete uses `Failed().Forget`.
  - When the application keeps no failed jobs (`cfg.Queue.Failed.Discard`, or the store is absent): `retryable` false, `reason` `"This application does not store failed jobs."`, `data` from tracked `failed` rows, and the three write routes answer 409.
  - Access: allowed when `Config.Authorize` is set and returns true, or when it is nil and the application environment is local. Otherwise 403.
  - New store reads: `listJobs(ctx, statuses []Status, page int) ([]Job, int64, error)`, `queueCounts(ctx) (...)`.

- [ ] **Step 1: Write the failing tests** (helper `newApp` gains an option to set `APP_ENV`; default for these tests is `local`)

```go
func TestQueuesReportCounts(t *testing.T)
// two pending + one delayed on database/default -> pending 2, delayed 1, running 0

func TestPendingAndCompletedLists(t *testing.T)
// one completed, one pending: status=pending returns only the pending one; status=completed only the completed one

func TestSloppyPagingNeverErrors(t *testing.T)
// page=0, page=-3, page=abc -> 200 with page 1; page=999 -> 200 with empty data; status=nonsense -> 200

func TestJobDetailIncludesDataAndAttempts(t *testing.T)
// FailsOnce worked to completion: data equals the job's JSON, attempt_log has 2 entries; unknown id -> 404

func TestFailedJobsCanBeRetriedAndDeleted(t *testing.T)
// AlwaysFails: appears in api/failed with retryable true; retry -> 204 and job is pending and gone from failed_jobs;
// fail it again; delete -> 204 and failed_jobs is empty; retry or delete of an unknown id -> 404

func TestRetryAllRetriesEveryFailedJob(t *testing.T)
// three failed -> {"retried":3,"failed":0}

func TestFailuresFromBeforeInstallAreListed(t *testing.T)
// a failed_jobs row with no tracked row appears, name from its payload, attempts 0

func TestDiscardedFailedJobsAreReadOnly(t *testing.T)
// cfg.Queue.Failed.Discard = true: retryable false with the reason text; POST retry -> 409

func TestAccess(t *testing.T)
// APP_ENV=production, no Authorize: GET api/queues -> 403, GET /queue-go -> 403
// Authorize returning true -> 200; returning false in local -> 403
```

- [ ] **Step 2:** Run `go test ./...`. Expected: FAIL.
- [ ] **Step 3:** Implement the store reads.
- [ ] **Step 4:** Implement routes, the access middleware and handlers (`docs/routing.md`, `docs/responses.md`, `docs/middleware.md`, `docs/csrf.md`). Tests post with the client's CSRF handling as `docs/testing.md` describes.
- [ ] **Step 5:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 6:** Commit: `feat: add the dashboard API`.

---

### Task 8: Dashboard

**Files:**
- Create: `views/app.html`, `frontend/package.json`, `frontend/vite.config.ts`, `frontend/tsconfig.json`, `frontend/index.css`, `frontend/src/main.tsx`, `frontend/src/api.ts`, `frontend/src/usePolling.ts`, `frontend/src/App.tsx`, `frontend/src/pages/Dashboard.tsx`, `frontend/src/pages/Jobs.tsx`, `frontend/src/pages/Failed.tsx`, `frontend/src/pages/JobDetail.tsx`, `dist/app.js`, `dist/style.css`, `dashboard_test.go`
- Modify: `http.go`, `queuego.go`

**Interfaces:**
- Consumes: the Task 7 API, exactly as its table gives it.
- Produces:
  - `GET /<Path>` (name `queue-go.dashboard`) renders `queue-go::app`: a root element `<div id="queue-go" data-base="/<Path>" data-csrf="<token>">`, plus `vendorAsset "queue-go" "style.css"` and `"app.js"`.
  - `app.Views("queue-go", views)` and `app.Assets("queue-go", dist)`, both embedded.
  - `frontend/vite.config.ts` follows `docs/packages.md` "Building assets with Vite": `base: '/vendor/queue-go/'`, `outDir: '../dist'`, entry `src/main.tsx`, outputs `app.js` and `style.css`.
  - Frontend decisions:
    - Navigation uses the URL hash with no router library: `#/` dashboard, `#/pending`, `#/completed`, `#/failed`, `#/jobs/<id>`.
    - `api.ts` exports one typed function per endpoint; every write sends `X-CSRF-TOKEN` from `data-csrf`.
    - `usePolling(fn, 3000)` refetches every 3 seconds and pauses while the tab is hidden.
    - Dashboard: the queue table, with the failed list beneath it.
    - Jobs (used for both pending and completed): table of name, queue, status, dispatched time, time waited or runtime, attempts; previous/next paging; rows link to detail.
    - Failed: name, queue, failed at, attempts, first line of the error, Retry and Delete per row and Retry all; when `retryable` is false the buttons are hidden and `reason` is shown.
    - Job detail: fields, pretty-printed `data`, the attempt log, full error text.
    - Errors from the API are shown inline; a 403 shows "You are not allowed to view this dashboard."
    - Styling is Tailwind and otherwise the builder's.

- [ ] **Step 1: Write the failing tests**

```go
func TestTheDashboardShellLoads(t *testing.T)
// GET /queue-go -> 200, body contains `id="queue-go"`, `data-base="/queue-go"`, `/vendor/queue-go/app.js`

func TestTheBuiltAssetsAreServed(t *testing.T)
// GET /vendor/queue-go/app.js -> 200; GET /vendor/queue-go/style.css -> 200

func TestTheDashboardFollowsTheConfiguredPath(t *testing.T)
// QUEUE_GO_PATH=admin/queues: GET /admin/queues -> 200 with data-base="/admin/queues"; GET /queue-go -> 404
```

- [ ] **Step 2:** Run `go test ./...`. Expected: FAIL.
- [ ] **Step 3:** Scaffold `frontend/` and write the app.
- [ ] **Step 4:** In `frontend/`: `npm install`, `npx tsc --noEmit`, `npm run build`. Expected: no type errors; `dist/app.js` and `dist/style.css` exist.
- [ ] **Step 5:** Add the shell view, the embeds and the route.
- [ ] **Step 6:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 7:** Commit including `dist/`: `feat: add the dashboard`.

---

### Task 9: README and trial in the app

**Files:**
- Modify: `README.md`, `CHANGELOG.md`
- In the app, outside the repository (never committed): create `D:\Project Go\queue-go\go.work` (`go work init . ./queuego`), `jobs/demo.go`, `commands/demo.go`; modify `bootstrap/app.go`, `jobs/jobs.go`, `commands/commands.go`, `go.mod`

**Interfaces:**
- Consumes: the finished package.
- Produces:
  - `README.md` with these sections, as `spatie/browsershot-go` orders them: title and one-paragraph description, Installation, Usage, Testing, Changelog, License. Usage covers: the three install steps, the `Config` table, an `Authorize` example, `queuego.Track(name, driver)` for SQS, Laravel Cloud and custom drivers, the note that tests run jobs on `sync` and are not tracked, the tracing note (`messaging.system` reports the wrapper), and how to rebuild `dist/`.
  - App jobs `DemoSucceeds`, `DemoFlaky` (`Tries: 3`, fails on attempts 1 and 2), `DemoFails`, `DemoSlow` (sleeps 5s honouring `ctx`), all in `jobs.All`, and a command `demo:dispatch` dispatching 5 of each plus 5 `DemoSucceeds` delayed by 2 minutes.

- [ ] **Step 1:** In the app: create `go.work`, add `queuego.New()` to `Packages` in `bootstrap/app.go`, add `require github.com/khalidmaquilang/queue-go v0.0.0` to `go.mod`, add the demo jobs and command.
- [ ] **Step 2:** In the app: `go run . migrate`, `go run . demo:dispatch`, then run the server and `go run . queue:work`. Open `/queue-go`.
- [ ] **Step 3:** Confirm by hand, and report each result: queue counts move; delayed jobs show as delayed; `DemoSlow` shows as running; completed jobs list with runtimes; `DemoFails` appears under Failed; Retry moves it to pending and it fails again; Delete removes it; Retry all works; job detail shows data and attempts; the app's Inertia middleware does not interfere with the dashboard or its API.
- [ ] **Step 4:** In the repository: `go test ./...` and `go vet ./...`. Expected: PASS and clean. In the app: `go test ./...`. Expected: PASS.
- [ ] **Step 5:** Write `README.md` and the first `CHANGELOG.md` entry.
- [ ] **Step 6:** Commit: `docs: add the README`.
