# queue-go: statistics (project 2 of 4)

Date: 2026-12-19
Status: awaiting approval

## Intent

Give the `queue-go` dashboard the numbers and graphs Laravel Horizon has:
summary tiles on the dashboard and a Metrics screen with throughput and
runtime over time, per job type and per queue.

The owner's instruction was to follow Horizon's metrics. Where this
document departs from Horizon it says so and why.

## What Horizon does (checked against its 5.x source)

- **Dashboard tiles:** Jobs Per Minute, Jobs Past Hour, Failed Jobs Past
  7 Days, Status, Total Processes, Max Wait Time, Max Runtime, Max
  Throughput.
- **Metrics screen:** a Jobs list and a Queues list; each entry opens
  throughput and runtime line charts.
- **Snapshots:** `horizon:snapshot`, scheduled every five minutes, stores
  per job `{throughput, runtime, time}` and per queue
  `{throughput, runtime, wait, time}`, then resets its running counters.
  It keeps the latest 24 snapshots of each (`trim_snapshots`), about two
  hours at that cadence. `horizon:clear-metrics` deletes all metric data.
- **Jobs Per Minute** is the throughput since the last snapshot divided
  by the minutes since it. **Max Runtime / Max Throughput** name the
  queue that leads in the latest snapshot.

## What the owner decided

- Follow Horizon's metrics.

Everything else here is a call made on the owner's behalf.

## Goals

- Dashboard tiles: Jobs per minute, Jobs past hour, Failed jobs past 7
  days, Longest wait, Max runtime, Max throughput.
- A Metrics screen with Jobs and Queues lists, each entry opening
  throughput and runtime charts.
- A snapshot command the package schedules itself every minute, recording
  each finished five-minute bucket and keeping the latest 24 by default.
- No change to how jobs are tracked, and no extra write per job.

## Non-goals

- **Status and Total Processes tiles.** They describe supervisors, which
  are project 4. The tiles are left out until then, not shown empty.
- **Horizon's wait estimate.** Horizon estimates how long a queue will
  take to clear from its process count. Without supervisors there is no
  process count, so "Longest wait" here is a measurement: the age of the
  oldest job that is ready and not yet picked up.
- Per-tag metrics (project 3) and alerts on wait time (project 3).
- History beyond the configured number of buckets; exporting
  metrics to other systems.

## Anti-goals

- **Statistics must never break the queue or slow a job.** Nothing in
  this project runs on the dispatch or worker path.
- **A number that is wrong is worse than a number that is missing.**
  When the scheduler has not run, the screen says there are no snapshots
  yet; it does not show stale figures as current.
- The dashboard's polling must stay cheap: every statistics request is
  bounded by indexes or by the small snapshot table.

## Constraints

- Builds on project 1 as merged to `main`: tables `queue_go_jobs`
  (`status`, `dispatched_at`, `available_at`, `reserved_at`,
  `finished_at`, `updated_at`, `connection`, `queue`, `name`) and
  `queue_go_attempts` (`job_id`, `started_at`, `duration_ms`, `outcome`).
- Completed jobs are kept for `KeepCompleted` (default 60 minutes) and
  failed jobs for `KeepFailed` (default 7 days). Raw rows cannot serve
  history beyond that.
- All reads and writes use the application's default database through
  the existing `defaultDatabase` helper.
- The dashboard has no charting library and must not need Node in
  installing applications; `dist/` stays two files, `app.js` and
  `style.css`.
- Project 1's migration is left as it is. New tables ship as a new
  migration.
- Framework `go.laravel.com` v0.4.0; SQL must be valid on SQLite and
  PostgreSQL.
- Read the time with `date.Now(ctx)`.

## Approaches

**A. Running counters, as Horizon does.** Each finished job increments a
throughput counter and a runtime total for its job name and its queue;
the snapshot reads the counters and resets them. Matches Horizon exactly,
and the snapshot is a tiny read. Costs: one or two more writes per job
on the worker path, which project 1's review already flagged as heavy;
counters and resets must be atomic; counts drift if a write is lost.

**B. Compute each snapshot from the tracked rows (chosen).** For each
finished five-minute period the snapshot aggregates the jobs that finished
in it, grouped by job name and by queue. No write per job, nothing on
the worker path, and nothing to drift: the tracked rows are the single
source. Costs: the snapshot query reads five minutes of rows (indexed),
and a snapshot that runs later than `KeepCompleted` after the previous
one misses the jobs trimmed in between.

**C. Compute everything live from tracked rows, no snapshots.** Simplest,
but graphs could only ever cover `KeepCompleted` and every poll would
re-aggregate. Rejected: it cannot give history and is the expensive way
to draw a chart.

B is chosen because it adds nothing to the per-job cost and cannot
disagree with the job lists, which matters more here than matching
Horizon's internals.

## Design

### Snapshots

Time is cut into fixed five-minute buckets aligned to the clock (10:00,
10:05, ...). A snapshot is the figures for one bucket. Buckets, not "the
time since the last run", are what is stored, so a late, early, manual or
duplicate run can never produce an uneven or double-counted point (design
call).

For one bucket, counting jobs whose status is `completed` and whose finish
time (`updated_at`, which is written together with `finished_at` and is
the indexed column) falls in the bucket:

- per job name: `throughput` (number of jobs) and `runtime_ms` (average
  duration of each job's last attempt);
- per queue (connection and queue together): the same two figures.

A job with no attempt record counts toward throughput and is left out of
the runtime average. Failed jobs are not counted, as in Horizon.

A snapshot run records every bucket that is all of:

- **complete and settled:** it ended at least 30 seconds ago, so each
  job's attempt record, written just after the job is marked finished, is
  present;
- **still fully in the tracked rows:** it started no earlier than
  `KeepCompleted` ago, so trimming cannot have removed part of it;
- **wanted:** it is among the newest `KeepSnapshots` buckets;
- **not recorded yet.**

So the first run after install, after an outage or after
`queue-go:clear-metrics` fills in the recent buckets it can still compute
(up to an hour's worth at the default retention), and buckets it cannot
compute reliably are left unrecorded. An unrecorded bucket is a gap on the
chart; a recorded bucket in which nothing finished is a zero. The two must
stay distinguishable, so every recorded bucket is stored even when it is
empty.

Recording is idempotent on the bucket: two servers running the scheduler
at once, or a manual run beside a scheduled one, store each bucket once.
No shared cache or single-server scheduling is required.

A bucket is due from 30 seconds after it ends until `KeepCompleted` after
it starts. With `KeepCompleted` under about seven minutes no scheduled run
falls in that window, and under ten minutes the window is too short to be
relied on, so there are no graphs. `KeepCompleted`'s validation is not tightened (that
would break existing configurations); the Metrics screen and the README
say that graphs need `KeepCompleted` of at least ten minutes.

Stored in a new table, `queue_go_snapshots`, shipped as a second
migration. Table and column layout is left to the builder; it must serve
"all entries of the latest bucket", "one entry's series across buckets",
"which buckets are recorded" and "delete buckets older than the newest N"
cheaply, and make double recording of a bucket impossible.

### Trimming and commands

- `queue-go:snapshot` records the buckets described above, then deletes
  buckets older than the newest `KeepSnapshots` buckets. Scheduled by the
  package every minute, so a bucket is recorded about a minute after it
  ends; a run with nothing due costs one small query. (A five-minute
  schedule fired just after each mark, when the newest settled bucket had
  started a few milliseconds more than ten minutes ago, so with
  `KeepCompleted` of ten minutes it never recorded anything.) It prints
  how many buckets it recorded. A bucket that fails to record does not
  stop the others.
- `queue-go:clear-metrics` deletes all snapshot data.
- New setting `KeepSnapshots` (`QUEUE_GO_KEEP_SNAPSHOTS`, default 24, a
  number of buckets, an integer from 1 to 2016, a week of buckets; an
  invalid value stops the application at startup, as the existing
  settings do).

Snapshots depend on the application's scheduler running, as Horizon's
do. Without it there are no graphs; the tiles that read live rows still
work.

### Dashboard tiles

Shown above the existing queue table.

| Tile | Value | Source |
| --- | --- | --- |
| Jobs per minute | Jobs completed in the last 5 minutes, divided by 5, rounded | live rows |
| Jobs past hour | Jobs dispatched in the past hour, any status | live rows |
| Failed jobs past 7 days | Tracked jobs that failed in the period | live rows |
| Longest wait | The queue whose oldest ready job has waited longest, and that age | live rows |
| Max runtime | The queue with the highest average runtime in the latest snapshot | snapshot |
| Max throughput | The queue with the highest throughput in the latest snapshot | snapshot |

- **Jobs past hour** counts tracked rows dispatched in the period that
  still exist. The period is `min(1 hour, KeepCompleted)` and the label
  states it. Jobs removed with `queue:clear` are not counted, and a failed
  job that is retried counts once. Accepted and documented.
- **Failed jobs past 7 days** counts tracked rows whose status is `failed`
  and that failed within `KeepFailed` (by `updated_at`); the label states
  the period. Like Horizon's figure it is a count of failures in the
  period, not the length of the Failed screen: a failure later deleted
  from the Failed screen still counts, and one retried successfully no
  longer does. Documented.
- **Waiting.** A job is waiting when its status is `pending`, or its
  status is `delayed` and its available time has passed (a delayed row
  keeps that status until a worker picks it up). Its wait counts from its
  available time when it was delayed, and otherwise from the row's last
  change (`updated_at`: the push, or the release that put it back), so a
  job released after a long run does not show that run as waiting.
- **A wait is shown only for a queue that has waiting jobs.** Tracked rows
  can linger after a job has left the queue. Where the queue's driver
  reports its sizes and reports nothing pending, that queue shows no wait,
  the same rule the queue table already uses for its counts. The stats
  request reuses the size lookups the queue table makes; it adds none.
- Max runtime and Max throughput read the newest recorded bucket. They
  show a dash when there is none, and say how old that bucket is when it
  is more than 15 minutes old.
- The existing queue table gains a **Wait** column: that queue's longest
  current wait, by the same rules.

```
┌ queue-go ─────────────────────────────────────────────────────────┐
│ Dashboard │ Metrics │ Pending │ Completed │ Failed                 │
├────────────────────────────────────────────────────────────────────┤
│ Jobs per minute   Jobs past hour   Failed jobs past 7 days         │
│       42               1,930                 17                    │
│ Longest wait      Max runtime      Max throughput                  │
│ emails  1m 12s    reports  8.4s    default  212                    │
├────────────────────────────────────────────────────────────────────┤
│ Queue      Waiting  Delayed  Running  Wait                         │
│ default        12        3        4   4s                           │
│ emails          0        0        1   —                            │
└────────────────────────────────────────────────────────────────────┘
```

### Metrics screen

A new navigation entry, Metrics, with two tabs.

- **Jobs:** every job name in the kept snapshots, with its throughput and
  average runtime in the newest recorded bucket.
- **Queues:** the same per queue.
- Opening an entry shows two line charts across the kept buckets, on a
  real time axis: throughput per bucket and average runtime per bucket. A
  recorded bucket in which the entry had no finished jobs plots as zero
  throughput and no runtime point. An unrecorded bucket is a visible gap
  in both lines.
- With no snapshots the screen says so and names the scheduler and the
  `queue-go:snapshot` command; when `KeepCompleted` is under ten minutes
  it says that instead.

```
Metrics › jobs.SendInvoice
Throughput (jobs per 5 min)          Runtime (average)
 60 ┤        ╭─╮                     2s ┤      ╭╮
 40 ┤   ╭────╯ ╰──╮                  1s ┤ ╭────╯╰───╮
 20 ┤───╯         ╰────              0  ┤─╯         ╰──
    └──────────────────                 └───────────────
    10:00        11:55                  10:00       11:55
```

Charts are drawn by a small SVG component in the dashboard's own code,
with no charting dependency (design call: 24 points need no library, and
the bundle stays small). Each chart has axis labels, a readable value on
hover or focus, and the same numbers available as a table for people who
cannot read the chart.

### API

Internal, under the existing guarded group, same conventions as project
1 (snake_case, RFC 3339 times, 404 for unknown names, never a 500 for
sloppy input). Job names contain slashes, so an entry is named by a
query parameter, not a path segment. Exact routes and shapes are left to
the builder, covering: the tile values; the two lists; one entry's
series.

### Testing

- Snapshot tests seed tracked rows at known times with the test clock
  and assert: the aggregated figures; bucket alignment; the 30-second
  settle rule; backfill on the first run; a bucket older than
  `KeepCompleted` left unrecorded; an empty bucket recorded as zero; a
  second run of the same bucket changing nothing; trimming to
  `KeepSnapshots`.
- Wait tests cover a due delayed job counting as waiting, a not-yet-due
  one not counting, a released job's wait starting at its release, and a
  queue whose driver reports nothing pending showing no wait.
- Tile tests assert each value and each boundary (a job exactly at the
  edge of the hour, a delayed job not counted as waiting).
- API tests cover the access check on the new routes and sloppy input.
- A test proves a snapshot run does not write to `queue_go_jobs` or
  `queue_go_attempts`.
- Frontend: typecheck and build; `dist/` rebuilt and committed. No
  browser test suite.

## Left to the builder

- Table layout and indexes for snapshots; route paths and JSON shapes.
- Whether the tile queries need a new index on the existing tables; if
  so, add it in the new migration.
- Chart styling, within the dashboard's existing look.
- How the five tiles lay out at narrow widths.

## Documentation

README: the two commands, `KeepSnapshots`, that graphs need the
scheduler, and what each tile measures (including that Longest wait is a
measurement, not Horizon's estimate). ROADMAP: mark project 2 built.
