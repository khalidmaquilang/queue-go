# Roadmap

`queue-go` aims to do for Laravel for Go what Horizon does for Laravel PHP.
That is four projects, built in order. Each one is usable before the next
starts, and each gets its own design before any code is written.

| # | Project | Status |
| --- | --- | --- |
| 1 | Job tracking and dashboard | Merged ([#1](https://github.com/khalidmaquilang/queue-go/pull/1)), not yet released |
| 2 | Statistics | Merged ([#2](https://github.com/khalidmaquilang/queue-go/pull/2)), not yet released |
| 3 | Batches, alerts, tags and silencing | Batches merged ([#3](https://github.com/khalidmaquilang/queue-go/pull/3)); alerts merged ([#4](https://github.com/khalidmaquilang/queue-go/pull/4)); tags and silencing merged ([#5](https://github.com/khalidmaquilang/queue-go/pull/5)) |
| 4 | Supervisors | Built on `feature/supervisors`, not yet released |

## 1. Job tracking and dashboard

Status: merged to `main`, not yet released.

- Every job on a `database` or `redis` queue connection is tracked from
  dispatch to finish; `queuego.Track` covers SQS, Laravel Cloud and custom
  drivers.
- Dashboard with queue counts, pending and completed lists, job detail
  with every attempt, and failed jobs with retry, delete and retry all.
- Access check: local only by default, `Authorize` elsewhere.
- Trimming with `queue-go:prune`, scheduled hourly.

### Before the first release (v0.1.0)

- [x] Merge pull request #1.
- [ ] Click through the dashboard in a browser after the final fixes:
      Outcome column, read-only failed rows, polling, Retry all.
- [ ] Run the test suite against PostgreSQL in CI.
- [ ] Run the test suite against MySQL and MariaDB, then list the
      supported databases in the README.
- [ ] Run the Redis queue test in CI (it skips without `REDIS_URL`).
- [ ] Tag `v0.1.0`. After this the migration is frozen: schema changes
      ship as new migrations.

### Known gaps to close

- The Failed screen loads the whole `failed_jobs` table on each refresh.
  Read it a page at a time.
- A dashboard request that never returns stops that screen refreshing.
  Add a request timeout.
- If the write that marks a job failed is lost, a later retry can leave
  the job showing as completed.
- Behind a TLS proxy the application does not trust, the dashboard's
  assets are linked over `http://` and the page stays blank. Document the
  trusted-proxy setting, or link assets with relative URLs.
- Finding the application's default database relies on framework
  behaviour, not a public API. Ask the framework for an accessor.

## 2. Statistics

Status: merged to `main` ([#2](https://github.com/khalidmaquilang/queue-go/pull/2)), not yet released.
Depends on project 1. Design:
[statistics design](docs/superpowers/specs/2026-12-19-queue-go-statistics-design.md).

- Dashboard tiles: jobs per minute, jobs past hour, failed jobs past
  7 days, longest wait, max runtime and max throughput.
- A Wait column in the queue table: how long each queue's oldest ready
  job has waited.
- Metrics screen with throughput and runtime graphs, per job and per
  queue.
- Five-minute snapshots in `queue_go_snapshots`, recorded by
  `queue-go:snapshot` (scheduled every minute, recording each period
  about a minute after it ends) and kept for `KeepSnapshots` periods
  (24, about two hours, by default; at most 2016, a week);
  `queue-go:clear-metrics` deletes them.
- Tried on PostgreSQL in the development application: the migration,
  the snapshots, the tiles and the Metrics screen.

### Follow-ups

- [ ] Verify the statistics queries and the migration on MySQL and
      MariaDB, and the supervisors migration and queries
      (`queue_go_signals`, `queue_go_supervisors`): check how `beat_at`,
      a second NOT NULL TIMESTAMP with no default, is created, and note
      that TIMESTAMP's whole-second precision makes two terminate signals
      in one second read as one.
- [ ] Run the test suite, statistics included, against PostgreSQL in CI.

### Known gaps

- A job settled twice in different five-minute periods (a redelivered
  job on an at-least-once driver) is counted in both, because completing
  re-stamps the row.
- A snapshot of a very busy period loads that period's jobs into memory.
- The lost-failure gap of project 1 (a lost write that marks a job
  failed, then a retry) also leaves that job in throughput.

## 3. Batches, alerts, tags and silencing

Status: three slices, each designed on its own. Depends on project 1;
alerts on wait time are better with project 2.

1. **Batches.** Merged to `main` ([#3](https://github.com/khalidmaquilang/queue-go/pull/3)), not yet released. Design:
   [batches design](docs/superpowers/specs/2026-12-19-queue-go-batches-design.md).
   - Batches screen: progress, failures, created time and status.
   - Batch screen: counts, the batch's jobs, retry failed and cancel,
     using the framework's `RetryBatch` and `CancelBatch`.
   - A batch is listed while queue-go tracks one of its jobs.
2. **Alerts.** Merged to `main` ([#4](https://github.com/khalidmaquilang/queue-go/pull/4)), not yet released. Design:
   [alerts design](docs/superpowers/specs/2026-12-19-queue-go-alerts-design.md).
   - A queue whose wait passes its threshold raises a `LongWait` event,
     and a mail, Slack or SMS notification when routes are set.
   - Checked every minute by `queue-go:alert`; a queue that stays slow
     alerts again every `AlertEvery`.
3. **Tags and silencing.** Merged to `main` ([#5](https://github.com/khalidmaquilang/queue-go/pull/5)), not yet released. Design:
   [tags design](docs/superpowers/specs/2026-12-19-queue-go-tags-design.md).
   - `Config.Tags` returns a job's tags when it is pushed; they show on
     the job page, and the Pending, Completed and Failed screens filter
     by one tag.
   - `Config.Silenced` keeps noisy job types out of the Completed list.
   - Tried on SQLite and PostgreSQL; MySQL and MariaDB are not verified.

## 4. Supervisors

Status: built on `feature/supervisors`, not yet released. Depends on
projects 1 and 2 (balancing reads queue load). Design:
[supervisors design](docs/superpowers/specs/2026-12-19-queue-go-supervisors-design.md).

- `queue-go`, a long-running command in place of `queue:work`, with
  supervisors (worker pools) declared in `Config.Supervisors`: queues in
  priority order, `MaxJobs`, and a balance mode (`off`, `simple` or
  `auto`, which shares slots by pending jobs every three seconds). One
  process, goroutine pools, built on the framework's `Worker.Reserve` and
  `Worker.Process`, so jobs behave as under `queue:work`.
- `queue-go:pause`, `queue-go:continue` (for everything or one
  supervisor), `queue-go:terminate` and `queue-go:status`, through the
  new `queue_go_signals` and `queue_go_supervisors` tables; each process
  beats every two seconds.
- The status in the header and a Supervisors section on the dashboard with the same
  controls, and the `/api/supervisors` endpoints.
- The two open questions were answered: machines do not coordinate, each
  process balances its own slots from the shared queue sizes; and Laravel
  Cloud keeps its own managed workers, where the dashboard shows no
  supervisors.
- Tried in the development application on PostgreSQL only (the
  application is set up for it; SQLite was not run): `migrate`; `queue-go:status` inactive (exit
  1), running (exit 0) and paused; `queue-go:pause` and `continue`, for
  everything and for `default`, which paused and resumed the worker as
  `queue-go:status` and `GET /queue-go/api/supervisors` showed, and a
  running job finishing while paused; `queue-go:pause nope` failing with
  the known supervisors; `demo:dispatch` jobs run to completion by
  `queue-go` (the application's own `queue:work` was running and would
  have taken them, so the run used a separate queue name); the pause,
  continue and terminate POST endpoints with a session cookie and CSRF
  token from `curl`; terminating from the command line and from the API,
  each time the process leaving within about two seconds and
  `queue-go:status` going inactive (the exit status was checked, and was
  0, for the command-line terminate only). `--stop-when-empty` exited at
  once on an empty queue. The dashboard section was not seen in a browser.

### Follow-ups

- [ ] Click through the Supervisors section in a browser.
- [ ] Run the test suite with the race detector (`go test -race ./...`):
      it has not been run on this branch, because the machine that built
      it has no C compiler.

### Known gaps

- Upgrading without running `migrate` makes `GET /api/supervisors` fail
  on each dashboard poll, and the hourly prune fail after it has pruned
  the jobs, until the migration is run.

## Not planned

- Realtime push over websockets. The dashboard polls.
- Managing queues of applications other than the one it is installed in.
