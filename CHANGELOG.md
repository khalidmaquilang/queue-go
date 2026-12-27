# Changelog

## Unreleased

First release of job tracking, the dashboard and statistics.

### Laravel for Go 0.7

- The package now needs `go.laravel.com` v0.7.0 or later. The `LongWait` alert's `Messages` method takes the context first, as notifications have since v0.5.0.

### Dashboard design

- The dashboard has its own look: a blue header with the screens as tabs and the workers' status, larger headings and figures in Work Sans (embedded in the package, nothing is fetched), and light and dark schemes that follow the system.
- The Longest wait tile turns yellow while a job is waiting, and each supervisor shows its slots as a row of squares that fill as jobs run.

### Supervisors

- The `queue-go` command works your queues in place of `queue:work`, with worker pools (`Config.Supervisors`) declared in code. Each supervisor has a name, a connection, queues in priority order, a balance mode (`BalanceOff`, `BalanceSimple` or `BalanceAuto`, which moves slots towards the queues with the most pending jobs) and `MaxJobs`, `MinJobs` and `Sleep`. With none declared it runs one named `default`, sized by `QUEUE_GO_MAX_JOBS`. The `--stop-when-empty` flag exits once the queues are empty.
- The `queue-go:pause`, `queue-go:continue` and `queue-go:terminate` commands, each reaching every running process within a few seconds, and `queue-go:status`, which prints `running`, `paused` or `inactive` and the live supervisors, and exits 1 when inactive. `Pause`, `Continue`, `Terminate` and `Supervisors` on `*Package` do the same from Go.
- The workers' status in the dashboard's header and a Supervisors section on the Dashboard screen, with Pause, Continue, Pause all and Terminate buttons, and `GET /api/supervisors`, `POST /api/supervisors/pause`, `/continue` and `/terminate` under the dashboard path. A supervisor's button stays blocked, reading "Pausing…" or "Continuing…", until its worker confirms.
- A new migration, `2026_12_23_000000_create_queue_go_supervisor_tables`, adds the `queue_go_signals` and `queue_go_supervisors` tables. Run `migrate` after upgrading, before you start `queue-go`.
- The framework's `queue:pause`, `queue:continue` and `queue:restart` do not affect `queue-go`. Use the `queue-go:` commands, and `queue-go:terminate` in a deploy script.

### Tags and silencing

- `Config.Tags` returns a job's tags when it is pushed. They are stored with the job and shown on its detail page, each linking to the Pending list filtered by it.
- A Tag box on the Pending, Completed and Failed screens, and on the Dashboard's failed-jobs panel, filters by one tag (exact, case-sensitive). The tag is kept in the URL. Retry all is hidden on a filtered Failed screen.
- `Config.Silenced` lists full job names whose completed jobs are left out of the Completed list and its total.
- A new migration, `2026_12_22_000000_add_tags_to_queue_go_jobs`, adds a tags column to `queue_go_jobs`. Run `migrate` after upgrading, before you set `Config.Tags`: until then the dashboard's job lists and job pages fail to load.

### Alerts

- A queue whose oldest ready job has waited past its threshold raises a `queuego.LongWait`: an event your application can listen for, and a notification by mail, Slack or SMS when `Config.AlertRoutes` is set.
- The `queue-go:alert` command runs the check. The package schedules it every minute.
- The `QUEUE_GO_ALERT_WAIT` setting (`Config.AlertWait`, default 60 seconds) is the threshold, `Config.AlertWaits` overrides it for single queues, and `QUEUE_GO_ALERT_EVERY` (`Config.AlertEvery`, default 5 minutes) is the shortest gap between two alerts for one queue.

### Batches

- A Batches screen listing the application's job batches with progress, failed count, created time and status, and a batch screen with its counts, its jobs, and Retry failed and Cancel buttons (the framework's `RetryBatch` and `CancelBatch`).
- A job's batch ID on its detail page links to the batch.
- A new migration, `2026_12_21_000000_index_queue_go_jobs_batch`, adds an index on `queue_go_jobs (batch_id, dispatched_at)`. Run `migrate` after upgrading. On a large table, run it while the queue is quiet.

### Statistics

- Dashboard tiles: jobs per minute, jobs past hour, failed jobs past 7 days, longest wait, max runtime and max throughput.
- A Wait column in the queue table showing how long each queue's oldest ready job has waited.
- A Metrics screen listing jobs and queues with their throughput and average runtime, with a graph of each across the kept five-minute periods.
- The `queue-go:snapshot` command records each finished five-minute period once in the new `queue_go_snapshots` table. The package schedules it every minute, so a period is recorded about a minute after it ends.
- The `queue-go:clear-metrics` command deletes every snapshot.
- The `QUEUE_GO_KEEP_SNAPSHOTS` setting (`Config.KeepSnapshots`, default 24, at most 2016) sets how many snapshots are kept.
- A new migration, `2026_12_20_000000_create_queue_go_snapshots_table`, adds the snapshots table and replaces an index on `queue_go_jobs`. Run `migrate` after upgrading. It adds two indexes to `queue_go_jobs` and drops one, which briefly blocks writes to that table on PostgreSQL, so on a large table run it while the queue is quiet.

### Job tracking and the dashboard

- Track every job on `database` and `redis` queue connections from dispatch to finish: status (pending, delayed, running, completed, failed), data, timestamps and each attempt's outcome, duration and error, in the `queue_go_jobs` and `queue_go_attempts` tables.
- `queuego.Track(name, driver)` tracks SQS, Laravel Cloud and custom queue drivers.
- A dashboard at `/queue-go` (`QUEUE_GO_PATH`) with queue counts, pending, completed and failed lists, a job detail page, and Retry, Delete and Retry all for failed jobs.
- Served only in the local environment unless `Config.Authorize` decides who may open it.
- Retention settings `QUEUE_GO_KEEP_COMPLETED`, `QUEUE_GO_KEEP_FAILED` and `QUEUE_GO_KEEP_STALE`, and the `queue-go:prune` command, scheduled hourly.
