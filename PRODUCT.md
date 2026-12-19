# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

The primary user is an application developer who is debugging: they open the dashboard to find out why a job failed or why a queue is slow. This happens mostly in local development and occasionally in production. They already know their own application and Laravel for Go's queues; they arrive with a specific question about one job, one queue or one batch.

On-call operation and all-day monitoring are not the leading situations.

## Product Purpose

queue-go is a Go package for Laravel for Go (`go.laravel.com`). It tracks an application's queued jobs from dispatch to finish and serves a dashboard for them. It also provides its own `queue-go` command, which works the queues in place of `queue:work` with worker pools (supervisors) declared in code.

Success for the dashboard is that a developer can go from "something is wrong with my queue" to the job, its data, its attempts and its error, and then retry or delete it, without leaving the page or reading the database.

## Positioning

queue-go covers the ground that Horizon covers for Laravel PHP, and the README and roadmap use Horizon to explain the idea to newcomers. That comparison is a reference only: the product stands as its own thing, and it is free to differ from Horizon in structure and terminology.

What is its own:

- It is embedded in the Go package. The built dashboard ships inside the module, so the host application needs no frontend build.
- It tracks `database` and `redis` connections automatically, and SQS, Laravel Cloud and custom drivers with one `queuego.Track` call.
- Its figures are measurements of tracked jobs, not estimates. "Longest wait" is how long a job waiting now has waited.
- Its workers run in one process as goroutine pools, and jobs behave exactly as under `queue:work` because the framework's own worker settles them.

## Operating Context

- The dashboard is served by the host application at `/queue-go` (configurable with `Path`), behind the host's web middleware and an `Authorize` function. Without `Authorize` it is served only in the `local` environment.
- It is used next to a terminal and an editor: the same state is reachable from commands (`queue-go:status`, `queue-go:pause`, `queue-go:continue`, `queue-go:terminate`, `queue-go:prune`, `queue-go:snapshot`, `queue-go:alert`).
- It polls. Lists refresh every three seconds and the statistics tiles every ten. Realtime push over websockets is not planned.
- Alerts about slow queues go out by event, mail, Slack or SMS, not through the dashboard.

## Capabilities and Constraints

Screens (a single page with hash routes):

- **Dashboard**: six statistics tiles, the queue table (pending, delayed, running, wait), the Supervisors section with pause, continue and terminate, and the failed jobs.
- **Metrics**: throughput and average runtime per job and per queue, each with graphs across the kept five-minute snapshots.
- **Pending**, **Completed**, **Failed**: job lists, 50 a page, filterable by one exact tag. Failed jobs can be retried or deleted, or all retried.
- **Batches** and a batch page: progress, counts, the batch's jobs, retry failed and cancel.
- **Job page**: the job's fields, its data, its tags, and every attempt with start, duration, outcome and error.

Constraints that design work must preserve:

- **No extra dependencies.** The dashboard is React, TypeScript and Tailwind CSS only, built from `frontend/` into `dist/` and embedded in the Go package. It fetches nothing from elsewhere: its one font, Work Sans, is embedded with it.
- **Light and dark.** Both colour schemes work and follow the system setting.
- **It has its own identity.** It is served under someone else's application, but it looks like queue-go, not like an unstyled guest: its own colour, type and character (decided 2026-12-19, replacing the earlier "stay neutral" constraint).
- The JSON API under `/<path>/api` is internal to the dashboard.
- Destructive or far-reaching actions (terminate, cancel a batch) ask for confirmation.

Terminology in use: queue, connection, job, attempt, batch, tag, silenced, supervisor, `MaxJobs`, balance (`off`, `simple`, `auto`), snapshot, wait, throughput, runtime, pending, delayed, running, completed, failed. Queues are named `connection:queue`.

Limits a design must not hide: statistics go back only as far as the kept snapshots (about two hours by default); a gap in a graph means the period was not recorded, a zero means nothing finished; the Failed screen reads the whole failed-jobs table on each refresh.

Undecided: whether the project will have any surface besides the embedded dashboard and the README (a documentation or marketing site).

## Brand Commitments

- The name is `queue-go`, lower case with a hyphen. The Go package name is `queuego`.
- The README's voice is plain and exact: it states what a figure measures, what a command does and what the limits are, without promotion.
- The wordmark is the name set in heavy Work Sans. There is no logo.

## Evidence on Hand

- `README.md`: the full description of every screen, figure, command, setting, cost and known limit.
- `ROADMAP.md`: the four projects and their status, follow-ups and known gaps.
- `CHANGELOG.md`.
- The dashboard source in `frontend/` and its built files in `dist/`.
- Design documents for statistics, batches, alerts, tags and supervisors under `docs/superpowers/specs/`.

Not on hand, and not to be invented: a released version (v0.1.0 is not tagged yet), user counts, testimonials, benchmarks, screenshots, or verification on MySQL and MariaDB.

## Product Principles

1. **Answer the debugging question first.** Every screen serves a developer who wants to know what happened to a job or why a queue is slow.
2. **Say exactly what a figure measures.** A number is a measurement with a named period and source, never an estimate presented as fact.
3. **Be self-contained.** The dashboard lives inside another application, so it is light, loads nothing from outside and never depends on the host's styles.
4. **State the limits.** What is not tracked, not kept or not verified is shown or documented, not hidden.
5. **Stand on its own.** Horizon explains the idea; it does not decide the structure or the words.

## Accessibility & Inclusion

WCAG 2.2 AA throughout: contrast in both colour schemes, full keyboard operation, and labels for screen readers.
