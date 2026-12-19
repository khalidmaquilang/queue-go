# Roadmap

`queue-go` aims to do for Laravel for Go what Horizon does for Laravel PHP.
That is four projects, built in order. Each one is usable before the next
starts, and each gets its own design before any code is written.

| # | Project | Status |
| --- | --- | --- |
| 1 | Job tracking and dashboard | Merged ([#1](https://github.com/khalidmaquilang/queue-go/pull/1)), not yet released |
| 2 | Statistics | Merged ([#2](https://github.com/khalidmaquilang/queue-go/pull/2)), not yet released |
| 3 | Batches, alerts, tags and silencing | Batches merged ([#3](https://github.com/khalidmaquilang/queue-go/pull/3)); alerts merged ([#4](https://github.com/khalidmaquilang/queue-go/pull/4)); tags and silencing built on `feature/tags` |
| 4 | Supervisors | Planned |

Project 4 is a scope outline, not a design. Details will change when it is
designed.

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
      MariaDB.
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
3. **Tags and silencing.** Built on `feature/tags`, not yet released. Design:
   [tags design](docs/superpowers/specs/2026-12-19-queue-go-tags-design.md).
   - `Config.Tags` returns a job's tags when it is pushed; they show on
     the job page, and the Pending, Completed and Failed screens filter
     by one tag.
   - `Config.Silenced` keeps noisy job types out of the Completed list.
   - Tried on SQLite and PostgreSQL; MySQL and MariaDB are not verified.

## 4. Supervisors

Status: planned. Depends on projects 1 and 2 (balancing reads queue load).

- One command in place of `queue:work`, with worker pools defined in code.
- Balancing between queues by load. A Go worker runs jobs concurrently in
  one process, so this adjusts concurrency per queue, not process counts.
- Pause, continue and terminate from the command line and the dashboard.
- Supervisor and worker status on the dashboard.

Open questions for the design:

- How pools on several machines coordinate.
- How this sits beside Laravel Cloud, which scales workers itself.

## Not planned

- Realtime push over websockets. The dashboard polls.
- Managing queues of applications other than the one it is installed in.
