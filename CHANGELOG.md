# Changelog

## Unreleased

First release of job tracking and the dashboard.

- Track every job on `database` and `redis` queue connections from dispatch to finish: status (pending, delayed, running, completed, failed), data, timestamps and each attempt's outcome, duration and error, in the `queue_go_jobs` and `queue_go_attempts` tables.
- `queuego.Track(name, driver)` tracks SQS, Laravel Cloud and custom queue drivers.
- A dashboard at `/queue-go` (`QUEUE_GO_PATH`) with queue counts, pending, completed and failed lists, a job detail page, and Retry, Delete and Retry all for failed jobs.
- Served only in the local environment unless `Config.Authorize` decides who may open it.
- Retention settings `QUEUE_GO_KEEP_COMPLETED`, `QUEUE_GO_KEEP_FAILED` and `QUEUE_GO_KEEP_STALE`, and the `queue-go:prune` command, scheduled hourly.
