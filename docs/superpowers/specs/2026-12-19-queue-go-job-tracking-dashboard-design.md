# queue-go: job tracking and dashboard (project 1 of 4)

Date: 2026-12-19
Status: awaiting approval

## Intent

`queue-go` is a package for Laravel for Go that does for its queues what
Horizon does for Laravel PHP: a GUI where you can check the status of your
jobs, retry the ones that failed, and read statistics about them.

The owner asked for all of Horizon's features. That is four projects, built
in this agreed order, each usable before the next starts:

1. **Job tracking and dashboard** (this document)
2. Statistics: throughput, runtime and wait-time tiles and graphs
3. Tags, batches screen, silenced jobs, long-wait alerts
4. Supervisors: a `horizon`-style command with auto-balancing worker pools

This document covers project 1 only. Later projects get their own designs.

## What the owner decided

- The package is named `queue-go`.
- The goal is all of Horizon, in the order above.
- Job tracking works by wrapping the queue driver (approach A below).
- Seeing each individual waiting job matters, not only counts.

Everything else in this document is a call made on the owner's behalf and
is marked as such where it matters.

## Goals

- Installing takes three steps: `go get`, list the package in
  `bootstrap/app.go`, run `migrate`. Dispatching jobs and running
  `queue:work` are unchanged.
- Every job on a tracked connection is visible from dispatch to finish:
  waiting, delayed, running, completed, failed.
- Failed jobs can be retried and deleted from the browser, one at a time or
  all at once.
- It works on the `database` and `redis` queue drivers out of the box, and
  on any other driver the app wraps explicitly.
- What is recorded here is enough for project 2 to compute statistics
  without changing how tracking works.

## Non-goals (this project)

- Statistics tiles and graphs (project 2). The dashboard shows live queue
  counts only.
- Tags, batches screen, silencing, notifications (project 3).
- Starting, scaling or balancing workers (project 4).
- Realtime push over websockets. The dashboard polls.

## Anti-goals

- **Tracking must never break the queue.** If a tracking write fails, the
  job is still pushed, reserved and settled exactly as it would be without
  the package. The failure is logged, never returned to the dispatcher or
  the worker.
- **The wrapper must not change how jobs are stored, claimed or settled.**
  It forwards every optional interface the inner driver implements
  (`queue.BulkPusher`, `queue.Sizer`, `io.Closer`, and `queue.Failer` on
  reserved jobs) and adds none the inner driver lacks. The framework
  detects these by type assertion on the registered value
  (`queue/queue.go`), so they are fixed at registration, before any lazy
  inner driver exists; `Track` needs a wrapper type per combination.
  `queuego.Track(name, driver)` must still pass `queuetest.TestDriver`.
  - *Accepted exception (design call):* the framework derives the
    tracing attribute `messaging.system` from the concrete type of the
    reserved-job handle (`queue/tracing.go`). Because the wrapper returns
    its own handle, tracked jobs' spans report the wrapper's package name
    instead of `database` or `redis`. The builder may reduce this by
    naming the handle types' packages after the backend, but it is not a
    reason to stop. Document it in the README.
- The dashboard must not be reachable by the public in production by
  default.

## Constraints

- Framework: `go.laravel.com` v0.4.0, Go 1.27. Check the bundled docs
  (`packages.md`, `queues.md`) before using any framework API.
- The framework emits `queue.JobProcessed` (every attempt: outcome,
  duration, error) and `queue.JobFailed` (permanent failure). It emits
  nothing when a job is dispatched or reserved, which is why the driver is
  wrapped.
- The queue payload is JSON with `id`, `job`, `data`, `dispatched_at`,
  `batch` and `chain` keys. The Go type is unexported and the format is not
  a promised API. The package reads only the keys it needs, tolerates
  missing ones, and keeps all payload parsing in one place so a framework
  change is a one-file fix.
- Package connections override same-named config connections
  (`maps.Copy(queueConnections, packages)` in the framework's `queues.go`),
  and the app's `Options.QueueConnections` override packages.
- In tests the framework routes every job to `sync`, so nothing is tracked
  unless a test opts in with `laraveltest.Queue("database")`.

## Approaches

**A. Wrap the queue driver (chosen).** The package registers a
`queue.Driver` under the name of each tracked connection. It passes every
call to the real driver and records the job on push, reserve, release and
delete. Worker events fill in outcome, duration and error. Gives every
state on any backend and exact wait times. Costs: the package builds the
inner driver itself, and it depends on the payload's JSON shape.

**B. Worker events only.** Listen to `JobProcessed` and `JobFailed`, show
counts from `Sizes`. Uses only documented APIs, but has no list of waiting
jobs, no running state and no wait times. Rejected: it cannot deliver
Horizon's pending list or the wait-time statistics.

**C. Read Redis directly, as Horizon does.** Rejected: depends on the Redis
driver's private key layout and excludes the `database` driver, which is
this framework's default.

The owner picked A because the goal is all of Horizon.

## Design

### Repository layout (owner's decision)

The package lives in its own folder, `D:\Project Go\queue-go\queuego`,
and that folder is the git repository. It is a plain Go package laid out
like `github.com/spatie/browsershot-go`: source files and their tests flat
at its root, with `README.md`, `LICENSE.md`, `CHANGELOG.md`, `AGENTS.md`,
`docs/` and `.github/workflows/ci.yml`.

The Laravel application stays where it is, in the parent folder
`D:\Project Go\queue-go`. It is not part of the repository and is never
pushed. It is the local app the package is tried in by hand, joined to
the package by a `go.work` file in the parent folder. The module path is
`github.com/khalidmaquilang/queue-go` (supplied by the owner; the
repository is `https://github.com/khalidmaquilang/queue-go.git`); the Go
package name is `queuego`.

### Installing

```go
// bootstrap/app.go
Packages: []laravel.Package{
    queuego.New(func(cfg *queuego.Config) {
        cfg.Authorize = func(r *web.Request) bool {
            return models.CurrentUser(r).IsAdmin
        }
    }),
},
```

### Configuration

| Setting | Env | Default |
| --- | --- | --- |
| Dashboard path | `QUEUE_GO_PATH` | `queue-go` |
| Keep completed jobs | `QUEUE_GO_KEEP_COMPLETED` (minutes) | 60 |
| Keep failed-job tracking rows | `QUEUE_GO_KEEP_FAILED` (minutes) | 10080 (7 days) |
| Drop unfinished rows untouched for | `QUEUE_GO_KEEP_STALE` (minutes) | 10080 (7 days) |
| Who may view | `cfg.Authorize` (code only) | local environment only |

Retention defaults follow Horizon. Invalid values stop the app at startup.

### Which connections are tracked

At `Register`, the package looks at the app's configured queue connections
and registers a tracking driver over each one whose driver is `database`
or `redis`. The inner driver is built lazily on first use from the
context, using the same table, connection and `BlockFor` settings the
framework would have used:

- database: `queue.NewDatabaseDriver(db.From(db.Connection(db.Outside(ctx), name)), table)`.
  `db.Connection` returns a context, not a handle, and keeps any active
  transaction, so the handle must be taken outside the transaction or a
  cached driver could be bound to one.
- redis: `redisqueue.New(redis.Connection(ctx, name), blockFor)`.

These accessors panic when the context carries no application. The
wrapper must turn that into an ordinary error from the driver call rather
than let it escape.

A `redis` queue connection whose Redis connection is not configured is
left unwrapped, so the framework's own startup and `queue:work` error for
it (`queue.Unavailable`, detected by type in `CheckConnection`) still
appears.

`sync` and `discard` are never tracked. For `sqs`, `cloud` and custom
drivers the package exports `queuego.Track(name, driver)` so the app can
wrap its own entry in `Options.QueueConnections`. The name is required
because a driver is never told which connection it serves, and the
tracking row records it.

**First step of the plan must be a proof** that this wrapping works end to
end on the `database` driver in the package's own tests (dispatch, work, retry,
release, failure) before anything is built on it. If lazy construction
from the context turns out not to be possible, stop and return to the
owner.

### What is recorded

Two tables, shipped as package migrations, on the app's default database:

- **Jobs**, one row per job ID: name, connection, queue, status, payload
  data, batch ID, dispatched at, available at (for delays), first reserved
  at, finished at, attempts, last error.
- **Attempts**, one row per attempt: job ID, attempt number, started at,
  duration, outcome, error.

Statuses: `pending`, `delayed`, `running`, `completed`, `failed`. Attempt
outcomes mirror the framework's (`succeeded`, `released`, `deleted`,
`debounced`, `missing_models`, `retrying`, `failed`).

Lifecycle:

| Moment | Seen by | Effect |
| --- | --- | --- |
| Push / PushBulk | wrapper | upsert job as `pending` or `delayed` |
| Reserve | wrapper | job `running`, attempts from `Reserved.Attempts()` |
| Release | wrapped `Reserved` | job back to `pending` / `delayed` |
| `JobProcessed` | listener | attempt row with outcome, duration, error; job `completed` when the outcome is terminal and not a failure |
| `JobFailed` | listener | job `failed` with the error |
| Delete / Fail on the reserved job | wrapped `Reserved` | job `completed` with finished at, unless it is or later becomes `failed` |
| Clear | wrapper | delete that queue's `pending` and `delayed` rows |

`failed` wins over `completed` whichever arrives first, because the worker
deletes a failed job from the queue before `JobFailed` fires.

Some jobs leave the queue with no event at all: the worker deletes an
unreadable payload silently, a tracking write can be lost (the anti-goal
allows that), and a backend can be flushed. To stop such rows lingering,
trimming also removes `pending`, `delayed` and `running` rows that have
not changed for longer than the stale retention (design call; default 7
days, `QUEUE_GO_KEEP_STALE` in minutes).

Project 1 stores raw rows only. With completed jobs kept for an hour,
project 2 must add its own rollup or snapshot step for longer history;
nothing extra is stored for it now (design call).

A retried failed job is pushed again with its original ID, so the upsert
resets the same row to `pending`. A job whose worker crashed is simply
reserved again later; its attempt count rises and no special handling is
needed.

Exact column types, indexes and table names are left to the builder.
Indexes must serve the list screens (status + time) and trimming.

### Trimming

The package registers a scheduled task that deletes completed rows older
than the completed retention and failed rows older than the failed
retention, with their attempts. It is also runnable as a command,
`queue-go:prune`. It does not touch the framework's `failed_jobs` table.

### Dashboard

A single-page app at `/<path>`, built with React, TypeScript and Tailwind
(matching the skeleton), compiled with Vite, committed as `dist/` and
embedded with `go:embed` so installing apps need no Node. It talks to JSON
endpoints under `/<path>/api`. Routes go in the web group so the app's
session is available to `cfg.Authorize`. Lists poll every few seconds.

```
┌ queue-go ────────────────────────────────────────────────────────┐
│ Dashboard │ Pending │ Completed │ Failed                          │
├───────────────────────────────────────────────────────────────────┤
│ Queue      Waiting  Delayed  Running                              │
│ default        12        3        4                               │
│ emails          0        0        1                               │
├───────────────────────────────────────────────────────────────────┤
│ Failed jobs                                        [Retry all]    │
│ Job                    Queue    Failed at   Attempts              │
│ jobs.SendInvoice       default  10:42:07    3      [Retry] [x]    │
│   the payment service timed out                                   │
└───────────────────────────────────────────────────────────────────┘
```

Screens:

- **Dashboard**: per connection and queue, counts of waiting, delayed and
  running jobs, from `queue.Sizes` where the driver reports them and from
  the tracking table otherwise.
- **Pending**: waiting, delayed and running jobs with queue, dispatched
  time and time waited. Newest first, paginated.
- **Completed**: finished jobs with final outcome, attempts and runtime.
- **Failed**: error summary, with Retry and Delete per job and Retry all.
- **Job detail**: payload data, every attempt, full error text.

Failed-job actions use the framework's own store so they behave exactly
like `queue:retry` and `queue:forget`: `queue.From(ctx).Failed()` to find
and forget, `queue.Retry` to retry. The Failed screen lists the
framework's `failed_jobs` rows (so failures from before the package was
installed appear too), enriched with tracking data when a matching row
exists. Where the framework keeps no failed jobs (`Failed.Discard`, or
Laravel Cloud), the screen shows tracked failures read-only and says why
retry is unavailable.

### Access

`cfg.Authorize` runs on every dashboard and API request. When unset, the
dashboard is served only in the local environment and answers 403
elsewhere. This mirrors Horizon's gate.

### Testing

- Package tests use `laraveltest` with in-memory SQLite and
  `laraveltest.Queue("database")` so jobs go through the wrapped driver
  and a real worker (`queue:work --stop-when-empty`).
- `queuetest.TestDriver` runs against `queuego.Track(name, driver)`. It
  calls the driver without an application and with non-JSON payloads, so
  it proves pass-through and tolerance of unparseable payloads only;
  tracking itself is covered by the worker tests above.
- A test proves a failing tracking store does not fail dispatch or work.
- HTTP tests cover each API endpoint, the access rule in local and
  production environments, and retry / delete.
- Frontend: typecheck and lint; no browser test suite in this project.

## Left to the builder

- Table and column names, indexes, and the shape of the JSON API.
- Go package layout inside the module.
- Visual styling of the dashboard beyond the screens and data listed.
- Polling interval and pagination size.
- How tracking writes are kept off the hot path (inline or buffered), as
  long as the anti-goals hold.
