# Changelog

## Unreleased

First release of job tracking, the dashboard and statistics.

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
