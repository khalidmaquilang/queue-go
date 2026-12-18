# queue-go Statistics Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add Horizon-style statistics to the queue-go dashboard: summary tiles, a Wait column, and a Metrics screen with throughput and runtime charts per job and per queue.

**Architecture:** Nothing is added to the dispatch or worker path. A scheduled command aggregates the already-tracked rows into fixed five-minute buckets stored in one new table; tiles read live rows and the newest bucket; charts read the bucket series. The dashboard draws charts with its own small SVG component.

**Tech Stack:** Go 1.27, `go.laravel.com` v0.4.0, SQLite (tests) and PostgreSQL, React 19 + TypeScript + Tailwind 4 built with Vite 8.

**Spec:** `docs/superpowers/specs/2026-12-19-queue-go-statistics-design.md`

## Global Constraints

- Repository: `D:\Project Go\queue-go\queuego`, module `github.com/khalidmaquilang/queue-go`, package `queuego`. Work on a branch `feature/statistics` from `main`. Commit locally after each task; do not push.
- Before using any framework API, read its guide in the bundled docs (`go list -m -f '{{.Dir}}' go.laravel.com`, then `docs/`). Never guess.
- Statistics must never break the queue or slow a job: no change to `driver.go`, `listeners.go`, or any `record*` method in `store.go`, and no new write on the dispatch or worker path.
- A number that is wrong is worse than a number that is missing: unrecorded buckets are gaps, never zeros; missing snapshot data is reported as absent, never as stale-but-current.
- Every database read and write goes through `defaultDatabase(ctx)` (`connections.go`).
- Project 1's migration `2026_12_19_000000_create_queue_go_tables` is not edited. New tables ship as a new migration.
- SQL must be valid on SQLite and PostgreSQL. Compare and store times in UTC.
- Read the time with `date.Now(ctx)`, never `time.Now()`, in non-test code.
- Bucket size 5 minutes; settle lag 30 seconds; `KeepSnapshots` default 24 (`QUEUE_GO_KEEP_SNAPSHOTS`); graphs need `KeepCompleted` of at least 10 minutes; jobs-per-minute window 5 minutes; a snapshot is "old" after 15 minutes.
- New names: table `queue_go_snapshots`; commands `queue-go:snapshot`, `queue-go:clear-metrics`; route names `queue-go.*`.
- The JSON API is internal: snake_case, RFC 3339 times or `null`, sloppy input never produces a 500.
- No new frontend dependency. `dist/app.js` and `dist/style.css` keep their names and are rebuilt and committed. The frontend never hard-codes `/queue-go`.
- `Register` may run more than once on one value: assign, never append.
- Comments only for a non-obvious why. `gofmt -l .` prints nothing, `go vet ./...` clean, `go test -count=1 ./...` passes with pristine output.

## Review Focus

1. **A server whose time zone is not UTC:** buckets are the same instants as on a UTC server, and rows are matched to the right bucket. Test in Task 1.
2. **A long scheduler outage with a long `KeepCompleted`:** one run records at most `KeepSnapshots` buckets and returns. Test in Task 1.
3. **The package was upgraded but `migrate` was not run** (no `queue_go_snapshots` table): the dashboard's existing screens and the tiles that read live rows still work; snapshot-backed values are absent; nothing answers 500. Tests in Tasks 3 and 4.
4. **Awkward job names in the series request** (slashes, spaces, `%`, non-ASCII, 300 characters, empty, missing): 200 or 404, never 500. Test in Task 4.
5. **Nothing to show:** zero jobs gives `jobs_per_minute` 0 and no runtime; a series with no recorded bucket returns every point unrecorded; the chart component renders zero points, one point, all gaps and all zeros without throwing or dividing by zero. Go tests in Tasks 3 and 4; the chart cases are a stated requirement of Task 5.

## File Structure

```
config.go                    + KeepSnapshots
migrations/migrations.go     + second migration: queue_go_snapshots
snapshots.go        (new)    bucket maths, recording, trimming, reads, the two commands, the schedule
stats.go            (new)    live figures and waits read from the tracked rows
http_stats.go       (new)    handlers and JSON for stats and metrics
http.go                      + three routes; queues response gains wait_seconds
frontend/src/api.ts          + types and fetchers
frontend/src/Chart.tsx (new) SVG line chart + its data table
frontend/src/pages/Dashboard.tsx   + tiles, Wait column
frontend/src/pages/Metrics.tsx (new)       Jobs / Queues lists
frontend/src/pages/MetricDetail.tsx (new)  two charts for one entry
frontend/src/App.tsx         + Metrics navigation and routes
README.md, ROADMAP.md, CHANGELOG.md
```

`queue_go_snapshots` (decided here, used by every task):

| Column | Type | Notes |
| --- | --- | --- |
| `bucket` | timestamp | the bucket's start, UTC |
| `kind` | string | `bucket`, `job` or `queue` |
| `name` | string | `""` for `bucket`; the job name for `job`; `connection:queue` for `queue` |
| `throughput` | integer, default 0 | |
| `runtime_ms` | big integer, nullable | average; null when no job had an attempt record |

Unique index on (`bucket`, `kind`, `name`); index on (`kind`, `name`, `bucket`). A row of kind `bucket` marks that bucket as recorded, including when nothing finished in it.

---

### Task 1: Snapshot table and recording

**Files:**
- Create: `snapshots.go`, `snapshots_internal_test.go`
- Modify: `config.go`, `config_test.go`, `migrations/migrations.go`, `queuego.go` (nothing but what the new setting needs)

**Interfaces:**
- Consumes: `store`, `defaultDatabase(ctx)`, `Config`, `Status*` constants, tables `queue_go_jobs` (`status`, `name`, `connection`, `queue`, `updated_at`) and `queue_go_attempts` (`job_id`, `number`, `started_at`, `duration_ms`); test helpers `newStoreClient(t)` / `newStoreContext(t)` in `store_internal_test.go`.
- Produces:

```go
// config.go
KeepSnapshots int // QUEUE_GO_KEEP_SNAPSHOTS, default 24; must be >= 1

// snapshots.go
const (
	bucketSize       = 5 * time.Minute
	settleLag        = 30 * time.Second
	graphsNeedKept   = 10 * time.Minute
	kindBucket       = "bucket"
	kindJob          = "job"
	kindQueue        = "queue"
	snapshotsTable   = "queue_go_snapshots"
)

func bucketStart(t time.Time) time.Time                 // t in UTC truncated to bucketSize
func queueName(connection, queue string) string         // "connection:queue"
func lastSettledBucket(now time.Time) time.Time         // newest bucket whose end is <= now - settleLag
func (store) dueBuckets(ctx context.Context, now time.Time, cfg Config) ([]time.Time, error) // oldest first
func (store) recordBucket(ctx context.Context, bucket time.Time) (bool, error)             // false when already recorded
func (store) trimSnapshots(ctx context.Context, now time.Time, keep int) error
func (p *Package) Snapshot(ctx context.Context) (int, error) // buckets recorded; records due buckets, then trims
```

- `dueBuckets` returns each bucket start `b` such that: `b <= lastSettledBucket(now)`; `b >= now - cfg.KeepCompleted`; `b > lastSettledBucket(now) - cfg.KeepSnapshots*bucketSize`; and no `bucket` marker row exists for `b`.
- `recordBucket` runs in one transaction: insert the marker row; if it already exists, return false and write nothing else; otherwise insert one `job` row per job name and one `queue` row per connection and queue for jobs with status `completed` and `updated_at` in `[b, b+bucketSize)`. `throughput` is the job count; `runtime_ms` is the average `duration_ms` of each job's last attempt (highest `started_at`, then `number`), ignoring jobs with no attempt, null when none has one. Use the framework's documented insert-or-ignore / upsert-do-nothing for the marker so two concurrent runs cannot both record.
- `trimSnapshots` deletes every row whose `bucket` is `<= lastSettledBucket(now) - keep*bucketSize`.
- Migration name: `2026_12_20_000000_create_queue_go_snapshots_table`, appended to `migrations.All`.

- [ ] **Step 1: Write the failing tests** (`snapshots_internal_test.go`, package `queuego`; seed rows through the existing store methods or direct inserts, with the test clock)

```go
func TestBucketStartAlignsToFiveMinutesInUTC(t *testing.T)
// 10:07:31 in a +08:00 zone -> the instant 02:05:00Z; 10:05:00 exactly -> itself

func TestABucketIsDueOnlyOnceItHasSettled(t *testing.T)
// now 10:05:29 -> 10:00 bucket not due; now 10:05:30 -> due

func TestRecordingABucketAggregatesByJobAndByQueue(t *testing.T)
// bucket 10:00: jobs A,A,B on database/default finishing 10:01, 10:02, 10:04 with last-attempt durations 100ms, 300ms, 50ms;
// one job C finishing 10:05:00 (next bucket) and one failed job at 10:03 are excluded
// -> job A: throughput 2, runtime_ms 200; job B: 1, 50; queue "database:default": 3, 150

func TestAJobWithNoAttemptCountsButHasNoRuntime(t *testing.T)
// one completed job with no attempt row -> throughput 1, runtime_ms NULL

func TestOnlyTheLastAttemptCountsTowardRuntime(t *testing.T)
// a job with attempts 5000ms (retrying) then 100ms (succeeded) -> runtime_ms 100

func TestAnEmptyBucketIsStillRecorded(t *testing.T)
// no jobs -> exactly one row: kind "bucket"

func TestRecordingTheSameBucketTwiceChangesNothing(t *testing.T)
// second recordBucket returns false; row count unchanged; a job added to that bucket afterwards is not counted

func TestTheFirstRunBackfillsWhatItStillCan(t *testing.T)
// KeepCompleted 60m, KeepSnapshots 24, now 12:02:00 -> Snapshot returns 11 and records buckets 11:05 .. 11:55
// (11:00 starts earlier than now-60m; 12:00 has not settled)

func TestABacklogIsBoundedByKeepSnapshots(t *testing.T)
// KeepCompleted 24h, KeepSnapshots 24, empty table -> Snapshot returns 24

func TestABucketOlderThanKeepCompletedIsLeftUnrecorded(t *testing.T)
// KeepCompleted 20m, now 12:02:00 -> only 11:45, 11:50, 11:55 recorded; 11:40 is not

func TestSnapshotsAreTrimmedToTheNewestBuckets(t *testing.T)
// KeepSnapshots 2, three recorded buckets -> the oldest is deleted with its job and queue rows

func TestASnapshotDoesNotTouchTheTrackingTables(t *testing.T)
// row counts and max(updated_at) of queue_go_jobs and queue_go_attempts are unchanged by Snapshot

func TestBucketsMatchOnAServerThatIsNotInUTC(t *testing.T)
// with the application time zone set to Asia/Manila (see docs/time.md for the setting), the aggregation test above gives the same figures
```

And in `config_test.go`: default 24; `QUEUE_GO_KEEP_SNAPSHOTS=6` gives 6; `0`, `-1` and `abc` each stop the application with an error naming `QUEUE_GO_KEEP_SNAPSHOTS`.

- [ ] **Step 2:** Run `go test ./... -run 'Bucket|Snapshot|Backlog|Config|Setting'`. Expected: FAIL to compile.
- [ ] **Step 3:** Add `KeepSnapshots` to `Config`, `readConfig` and `validate`.
- [ ] **Step 4:** Add the migration.
- [ ] **Step 5:** Implement `snapshots.go`.
- [ ] **Step 6:** Run `go test -count=1 ./...`, `go vet ./...`, `gofmt -l .`. Expected: PASS, clean, nothing printed.
- [ ] **Step 7:** Commit: `feat: record five-minute snapshots of finished jobs`.

---

### Task 2: Snapshot commands and schedule

**Files:**
- Modify: `snapshots.go`, `queuego.go`
- Create: `snapshots_test.go` (package `queuego_test`)

**Interfaces:**
- Consumes: `(*Package).Snapshot`, `snapshotsTable`, the existing `pruneCommand` / `schedulePrune` in `prune.go` as the pattern to follow.
- Produces:
  - `func (p *Package) ClearMetrics(ctx context.Context) error` — deletes every row of `queue_go_snapshots`.
  - Command `queue-go:snapshot`: runs `Snapshot`, prints `Recorded N snapshots.`
  - Command `queue-go:clear-metrics`: runs `ClearMetrics`, prints `Cleared the metrics.`
  - Schedule entry named `queue-go-snapshot`, every five minutes, calling `Snapshot` directly (as `schedulePrune` calls `Prune`).
  - Both commands and the schedule registered in `Register` (assigning, as the existing ones are).

- [ ] **Step 1: Write the failing tests**

```go
func TestTheSnapshotCommandReportsItsCount(t *testing.T)
// with KeepCompleted 60m and an empty table: output contains "Recorded " and " snapshots."; a second run prints "Recorded 0 snapshots."

func TestClearingTheMetricsDeletesEverySnapshot(t *testing.T)
// after queue-go:snapshot then queue-go:clear-metrics: queue_go_snapshots is empty and the output is "Cleared the metrics."

func TestTheSnapshotScheduleIsRegistered(t *testing.T)
// same technique the existing prune-schedule test uses: the entry "queue-go-snapshot" is listed as every five minutes
```

- [ ] **Step 2:** Run the three tests. Expected: FAIL.
- [ ] **Step 3:** Implement and register.
- [ ] **Step 4:** Run `go test -count=1 ./...`, `go vet ./...`, `gofmt -l .`. Expected: PASS, clean.
- [ ] **Step 5:** Commit: `feat: snapshot on a schedule and clear metrics on demand`.

---

### Task 3: Live figures, waits and the stats endpoint

**Files:**
- Create: `stats.go`, `http_stats.go`, `stats_internal_test.go`, `http_stats_test.go` (package `queuego_test`)
- Modify: `http.go` (route; `queueJSON` and `queues`)

**Interfaces:**
- Consumes: `store`, `Config`, `lastSettledBucket`, `kindQueue`, `snapshotsTable`, `queueName`; in `http.go`, `queues` already holds each listed queue's tracked counts and the driver's `Sizes` result; test helper `newAPIApp` in `http_test.go`.
- Produces:

```go
// stats.go
const perMinuteWindow = 5 * time.Minute
const snapshotIsOldAfter = 15 * time.Minute

type liveStats struct {
	JobsPerMinute int64         // completed with updated_at in the last perMinuteWindow, divided by 5, rounded half up
	RecentJobs    int64         // rows with dispatched_at within RecentPeriod, any status
	RecentPeriod  time.Duration // min(1h, cfg.KeepCompleted)
	FailedJobs    int64         // status failed with updated_at within FailedPeriod
	FailedPeriod  time.Duration // cfg.KeepFailed
}
func (store) liveStats(ctx context.Context, now time.Time, cfg Config) (liveStats, error)

type queueWait struct {
	Connection, Queue string
	Since             time.Time
}
// One entry per connection and queue that has a waiting job: the earliest of
// updated_at over status pending, and available_at over status delayed with available_at <= now.
func (store) queueWaits(ctx context.Context, now time.Time) ([]queueWait, error)

type queueLeader struct {
	Connection, Queue string
	Value             int64
}
// The newest recorded bucket's end, and the queue leading it in runtime and in throughput.
// ok is false when no bucket is recorded.
func (store) queueLeaders(ctx context.Context) (at time.Time, runtime, throughput *queueLeader, ok bool, err error)
```

  - `GET /<path>/api/stats` (route name `queue-go.stats`) responds:

```json
{
  "jobs_per_minute": 42,
  "recent_jobs": 1930, "recent_period_minutes": 60,
  "failed_jobs": 17, "failed_period_minutes": 10080,
  "snapshot_at": "2026-12-19T10:05:00Z",
  "snapshot_is_old": false,
  "max_runtime": {"connection": "database", "queue": "reports", "runtime_ms": 8400},
  "max_throughput": {"connection": "database", "queue": "default", "throughput": 212}
}
```

  `snapshot_at`, `max_runtime` and `max_throughput` are `null` when no bucket is recorded or the snapshot table cannot be read (log the error; still answer 200 with the live figures). `max_runtime` is `null` when no queue in that bucket has a runtime. `snapshot_is_old` is true when `snapshot_at` is more than 15 minutes before now.
  - `GET /<path>/api/queues`: each entry gains `"wait_seconds"` — whole seconds since that queue's `queueWait.Since`, or `null`. It is `null` when the queue has no waiting tracked job, and also when the driver reported sizes for that queue (`err == nil && ok`) with `Pending == 0`. No additional `Sizes` call is made.
  - The Longest wait tile is derived by the frontend from the queues response; the stats endpoint carries no wait.

- [ ] **Step 1: Write the failing tests**

```go
// stats_internal_test.go
func TestJobsPerMinuteAveragesTheLastFiveMinutes(t *testing.T)
// 12 completed in the last 5 minutes, 3 completed 6 minutes ago -> 2 (12/5 = 2.4); 13 -> 3 (2.6); none -> 0

func TestRecentJobsCountEveryStatusInThePeriod(t *testing.T)
// dispatched 59m ago: pending, completed, failed -> 3; one dispatched 61m ago is excluded; RecentPeriod 60m

func TestTheRecentPeriodShrinksWithKeepCompleted(t *testing.T)
// KeepCompleted 20m -> RecentPeriod 20m; a job dispatched 25m ago is excluded

func TestFailedJobsCountFailuresInTheirPeriod(t *testing.T)
// failed 6 days ago counted; failed 8 days ago (still present) not counted; a completed job not counted

func TestAPendingJobWaitsFromItsLastChange(t *testing.T)
// pushed at 10:00 -> Since 10:00; reserved 10:01 and released 10:10 with no delay -> Since 10:10

func TestADueDelayedJobIsWaitingFromItsAvailableTime(t *testing.T)
// delayed until 10:05, now 10:20 -> Since 10:05

func TestADelayedJobThatIsNotDueIsNotWaiting(t *testing.T)
// delayed until 10:30, now 10:20 -> no entry for that queue

func TestRunningAndFinishedJobsAreNotWaiting(t *testing.T)

func TestTheLeadersComeFromTheNewestRecordedBucket(t *testing.T)
// buckets 10:00 and 10:05 recorded; in 10:05 queue a has runtime 900/throughput 3, queue b 100/40
// -> at 10:10, runtime leader a (900), throughput leader b (40); with no bucket recorded -> ok false

// http_stats_test.go
func TestStatsReportTheLiveFigures(t *testing.T)
func TestStatsHaveNoSnapshotValuesBeforeTheFirstSnapshot(t *testing.T)   // the three fields are JSON null
func TestStatsMarkAnOldSnapshot(t *testing.T)                           // newest bucket ended 16m ago -> snapshot_is_old true; 14m -> false
func TestStatsSurviveAMissingSnapshotTable(t *testing.T)                // drop queue_go_snapshots: 200, live figures present, snapshot fields null, the error is logged (capture and assert)
func TestQueuesReportTheirWait(t *testing.T)                            // a job pending for 90s -> wait_seconds 90; a queue with only running jobs -> null
func TestAQueueTheDriverSaysIsEmptyShowsNoWait(t *testing.T)            // a lingering tracked pending row whose job is gone from the jobs table -> wait_seconds null
func TestStatsAreBehindTheAccessCheck(t *testing.T)                     // production, no Authorize -> 403
```

- [ ] **Step 2:** Run them. Expected: FAIL to compile.
- [ ] **Step 3:** Implement `stats.go`.
- [ ] **Step 4:** Implement the `stats` handler in `http_stats.go`, add the route in `http.go`, and add `wait_seconds` to the queues handler.
- [ ] **Step 5:** Run `go test -count=1 ./...`, `go vet ./...`, `gofmt -l .`. Expected: PASS, clean.
- [ ] **Step 6:** Commit: `feat: add dashboard statistics and queue waits`.

---

### Task 4: Metrics endpoints

**Files:**
- Modify: `snapshots.go` (reads), `http_stats.go`, `http.go` (routes), `http_stats_test.go`

**Interfaces:**
- Consumes: `snapshotsTable`, `kindJob`, `kindQueue`, `kindBucket`, `bucketSize`, `lastSettledBucket`, `graphsNeedKept`, `Config.KeepSnapshots`, `Config.KeepCompleted`.
- Produces:

```go
type metricEntry struct {
	Name       string
	Throughput int64  // in the newest recorded bucket; 0 when absent from it
	RuntimeMS  *int64
}
// Every name of that kind in the kept snapshots, ordered by name, with its figures in the newest recorded bucket.
func (store) metricEntries(ctx context.Context, kind string) (at time.Time, entries []metricEntry, ok bool, err error)

type metricPoint struct {
	Bucket     time.Time
	Recorded   bool
	Throughput int64
	RuntimeMS  *int64
}
// One point for each of the newest cfg.KeepSnapshots bucket slots ending at lastSettledBucket(now), oldest first.
// found is false when the name has no row of that kind in the kept snapshots.
func (store) metricSeries(ctx context.Context, now time.Time, cfg Config, kind, name string) (points []metricPoint, found bool, err error)
```

  - `GET /<path>/api/metrics?kind=jobs|queues` (name `queue-go.metrics`):

```json
{"kind": "jobs", "snapshot_at": "2026-12-19T10:05:00Z", "graphs_available": true,
 "entries": [{"name": "app/jobs.SendInvoice", "throughput": 12, "runtime_ms": 840}]}
```

  `kind` other than `queues` is treated as `jobs`. `graphs_available` is `cfg.KeepCompleted >= graphsNeedKept`. With no recorded bucket or an unreadable snapshot table: `snapshot_at` null and `entries` `[]` (not null), status 200.
  - `GET /<path>/api/metrics/series?kind=jobs|queues&name=<name>` (name `queue-go.metrics.series`):

```json
{"kind": "jobs", "name": "app/jobs.SendInvoice", "bucket_minutes": 5,
 "points": [{"bucket": "2026-12-19T08:10:00Z", "recorded": true, "throughput": 12, "runtime_ms": 840},
            {"bucket": "2026-12-19T08:15:00Z", "recorded": false, "throughput": 0, "runtime_ms": null}]}
```

  A recorded bucket in which the name has no row is `recorded: true, throughput: 0, runtime_ms: null`. 404 when `found` is false, including for an empty or missing `name`. An unreadable snapshot table answers 404.

- [ ] **Step 1: Write the failing tests**

```go
func TestTheMetricsListShowsTheNewestBucket(t *testing.T)
// two buckets; job A appears in both, job B only in the older one -> entries A (newest figures) and B (throughput 0, runtime_ms null)

func TestTheQueuesListUsesConnectionAndQueue(t *testing.T)        // name "database:default"
func TestTheMetricsListIsEmptyBeforeTheFirstSnapshot(t *testing.T) // snapshot_at null, entries []
func TestGraphsAreUnavailableWithAShortRetention(t *testing.T)     // KeepCompleted 5m -> graphs_available false; 10m -> true
func TestASeriesCoversEveryKeptSlot(t *testing.T)
// KeepSnapshots 4, slots 10:00..10:15, recorded: 10:00 (A:3, 200ms), 10:05 (empty), 10:15 (A:1, 50ms); 10:10 unrecorded
// -> 4 points: [recorded 3/200], [recorded 0/null], [unrecorded 0/null], [recorded 1/50]

func TestASeriesForAnUnknownNameIsNotFound(t *testing.T)
func TestASeriesWithNoRecordedBucketIsNotFound(t *testing.T)
func TestAwkwardNamesNeverError(t *testing.T)
// name = "app/jobs.Send Invoice", "100%", "作业", a 300-character string, "", and the parameter missing:
// each answers 200 (when seeded) or 404, never 500; one of them is seeded and round-trips exactly

func TestAnUnknownKindIsTreatedAsJobs(t *testing.T)
func TestMetricsSurviveAMissingSnapshotTable(t *testing.T)   // list: 200 with entries []; series: 404
func TestMetricsAreBehindTheAccessCheck(t *testing.T)
```

- [ ] **Step 2:** Run them. Expected: FAIL to compile.
- [ ] **Step 3:** Implement the two reads in `snapshots.go`.
- [ ] **Step 4:** Implement the two handlers and add the routes.
- [ ] **Step 5:** Run `go test -count=1 ./...`, `go vet ./...`, `gofmt -l .`. Expected: PASS, clean.
- [ ] **Step 6:** Commit: `feat: add the metrics API`.

---

### Task 5: Dashboard tiles, Wait column and Metrics screen

**Files:**
- Create: `frontend/src/Chart.tsx`, `frontend/src/pages/Metrics.tsx`, `frontend/src/pages/MetricDetail.tsx`
- Modify: `frontend/src/api.ts`, `frontend/src/App.tsx`, `frontend/src/pages/Dashboard.tsx`, `frontend/src/components.tsx` (only if a shared piece is needed), `dist/app.js`, `dist/style.css`, `dashboard_test.go`

**Interfaces:**
- Consumes: the Task 3 and Task 4 responses exactly as given; existing `usePolling(fn, 3000)`, `Section`, `Table`, `cell`, `Empty`, `Loading`, `ErrorNotice`, `Time`, `duration(ms)`, `shortName(name)`, and the hash routing in `App.tsx`.
- Produces:
  - `api.ts`: types `Stats`, `QueueLeader`, `MetricEntry`, `MetricsList`, `MetricPoint`, `MetricSeries`; `Queue` gains `wait_seconds: number | null`; fetchers `getStats()`, `getMetrics(kind: 'jobs' | 'queues')`, `getMetricSeries(kind, name)` (the name is sent with `encodeURIComponent`).
  - Navigation order: Dashboard, Metrics, Pending, Completed, Failed. Routes `#/metrics` (Jobs tab), `#/metrics/queues`, `#/metrics/jobs/<encoded name>`, `#/metrics/queues/<encoded name>`; a malformed encoding falls through to the existing "no such page".
  - Dashboard: a grid of six tiles above the queue table, in this order and with these labels:
    - `Jobs per minute`
    - `Jobs past hour` (or `Jobs past N minutes` when `recent_period_minutes` is under 60)
    - `Failed jobs past 7 days` (the number of days from `failed_period_minutes`; `past N hours` under one day)
    - `Longest wait` — the queue with the largest `wait_seconds` in the queues response, as `<queue>  <duration>`; a dash when none is waiting
    - `Max runtime` — `<queue>  <duration>`; a dash when null
    - `Max throughput` — `<queue>  <count>`; a dash when null

    The last two show `as of <relative time>` beneath them when `snapshot_is_old` is true. The queue table gains a `Wait` column showing `duration(wait_seconds * 1000)` or a dash.
  - Metrics list: two tabs (Jobs, Queues); a table of name, throughput and runtime from the newest bucket, each row linking to its detail; the snapshot time shown above it. Job names use `shortName` with the full name as the title, as the job lists do.
    - No snapshot: `No snapshots yet. Graphs need the scheduler running, or run queue-go:snapshot.`
    - `graphs_available` false: `Graphs need completed jobs to be kept for at least 10 minutes (QUEUE_GO_KEEP_COMPLETED).`
  - Metric detail: heading with the full name, a back link, and two charts, `Throughput (jobs per 5 min)` and `Runtime (average)`. A 404 shows `No metrics for this entry.`
  - `Chart.tsx`: `export function Chart({ title, points, format }: { title: string; points: { time: string; value: number | null }[]; format: (value: number) => string })`.
    - Inline SVG, responsive width, no dependency. A `null` value is a gap: the line breaks there and resumes at the next value. For throughput an unrecorded bucket is `null` and a recorded empty one is `0`; for runtime both an unrecorded bucket and a bucket with no runtime are `null`.
    - Y axis from 0 to the largest value, with labelled minimum and maximum; when every value is 0 or null the axis shows 0 to 1 of the unit and nothing divides by zero. X axis labelled with the first and last bucket times.
    - Renders without throwing for zero points, one point (a single dot), all gaps (an empty plot with the text `No data in this period.`) and all zeros.
    - Each point is focusable or hoverable and shows its time and formatted value; the same data is available in a visually hidden `<table>` with a caption, for people who cannot read the chart.
    - Follows the dashboard's existing light and dark colours and focus style.

- [ ] **Step 1:** Add to `dashboard_test.go` an assertion that the shell still loads (`GET /queue-go` 200 with `/vendor/queue-go/app.js`) — it must keep passing unchanged; no new Go behaviour is added in this task.
- [ ] **Step 2:** Add the types and fetchers to `api.ts`.
- [ ] **Step 3:** Write `Chart.tsx`.
- [ ] **Step 4:** Add the tiles and the Wait column to `Dashboard.tsx`.
- [ ] **Step 5:** Write `Metrics.tsx` and `MetricDetail.tsx`; add navigation and routes in `App.tsx`.
- [ ] **Step 6:** In `frontend/`: `npx tsc --noEmit` and `npm run build`. Expected: no errors, no warnings; `dist/` contains exactly `app.js` and `style.css`.
- [ ] **Step 7:** Exercise it in a real browser against a test server with seeded data (as project 1's dashboard task did with headless Edge): the six tiles; the Wait column; both Metrics tabs; a detail page whose series contains a gap, a zero and a single isolated point; the two empty-state messages; narrow width; dark mode. Report exactly what was and was not exercised.
- [ ] **Step 8:** Run `go test -count=1 ./...`, `go vet ./...`, `gofmt -l .`. Expected: PASS, clean.
- [ ] **Step 9:** Commit including `dist/`: `feat: show statistics and metrics on the dashboard`.

---

### Task 6: Documentation and trial in the app

**Files:**
- Modify: `README.md`, `ROADMAP.md`, `CHANGELOG.md`
- In the app `D:\Project Go\queue-go`, outside the repository and never committed: nothing is edited; only commands are run.

**Interfaces:**
- Consumes: the finished feature.
- Produces:
  - README: a "Statistics" part under Usage covering the six tiles and what each measures (Longest wait is a measurement of the oldest waiting job, not Horizon's estimate; Failed jobs counts failures in the period and can differ from the Failed screen), the Metrics screen, `queue-go:snapshot` and `queue-go:clear-metrics`, `QUEUE_GO_KEEP_SNAPSHOTS` in the Config table, that graphs need the scheduler running and `QUEUE_GO_KEEP_COMPLETED` of at least 10 minutes, and that after upgrading the package `migrate` must be run. The Known limits lose "no statistics".
  - ROADMAP: project 2 marked built; project 1's and 2's statuses accurate.
  - CHANGELOG: an Unreleased entry.

Rules for the app: never print or copy values from its `.env`; only `migrate` (forward), `demo:dispatch`, `queue-go:snapshot`, `queue-go:clear-metrics` and read-only requests may be run; do not start, stop or restart the owner's processes — if the running dev server serves an old build, say so and stop the trial there.

- [ ] **Step 1:** In the app: `go run . migrate`. Expected: the snapshots migration runs.
- [ ] **Step 2:** In the app: `go run . demo:dispatch`, wait for the jobs to finish, wait until the bucket has settled, then `go run . queue-go:snapshot`. Expected: `Recorded N snapshots.` with N at least 1.
- [ ] **Step 3:** Request `https://queue-go.test/queue-go/api/stats`, `/api/metrics?kind=jobs`, `/api/metrics?kind=queues` and one series (certificate checks off for the local site). Record the responses' figures and check them against the demo run (11 completed, 5 failed per run). This is the feature's first run on PostgreSQL: report anything that differs from SQLite.
- [ ] **Step 4:** Write the README, ROADMAP and CHANGELOG changes, checking every statement against the code.
- [ ] **Step 5:** Run `go test -count=1 ./...`, `go vet ./...`, `gofmt -l .`. Expected: PASS, clean.
- [ ] **Step 6:** Commit: `docs: document statistics`.
