# queue-go: supervisors (project 4 of 4)

Date: 2026-12-19
Status: approved

## Intent

Give queue-go its own long-running worker command, as `php artisan
horizon` is for Laravel PHP. An application runs `queue-go` in place of
`queue:work`, declares its worker pools in code, lets them balance
between queues by load, controls them from the command line and the
dashboard, and sees what is running where.

## What the owner decided

- queue-go has its own command. `queue:work` is not used, and is not run
  underneath.
- It should be like Horizon: same ideas, same command names where Go
  allows.
- One process, with supervisors as pools of goroutines (approach A
  below).

Everything else here is a call made on the owner's behalf.

## Goals

- `queue-go` works every configured supervisor until it is stopped, and
  works a sensible default when none is configured.
- A job run by `queue-go` behaves exactly as under `queue:work`: same
  retries, timeouts, events, tracking and failure handling.
- A supervisor with `auto` balance moves its job slots towards the queue
  with the most pending jobs, within a minimum per queue.
- `queue-go:pause`, `queue-go:continue` and `queue-go:terminate` work
  from any machine and from the dashboard, and reach every running
  `queue-go` process within a few seconds.
- `queue-go:status` and the dashboard show whether queue-go is running,
  paused or inactive, and each supervisor on each machine with its
  slots per queue.
- Several machines can each run `queue-go` against the same queues.

## Non-goals

- Child worker processes. Go runs jobs concurrently on every core from
  one process.
- Machines balancing between each other. Each process balances its own
  slots from the shared queue sizes, as each Horizon master does.
- Honouring the framework's `queue:pause`, `queue:continue` and
  `queue:restart`. Their cache keys are private to the framework. The
  README says to use the `queue-go:` commands instead, and
  `queue-go:terminate` in a deploy script.
- Per-environment supervisor lists as a config feature. Config is Go
  code: the application branches on its own environment.
- Balancing by runtime (Horizon's `time` strategy). Pending count only.
- Scaling on Laravel Cloud. Cloud scales its own managed workers; an
  application there keeps using them and the dashboard shows no
  supervisors.
- `--max-jobs`, `--max-time` and memory limits. A Go worker does not
  need recycling.

## Anti-goals

- A job lost or run twice because of a pause, a terminate or a
  rebalance. A slot is only taken away between jobs; a job already
  reserved runs to its end. The one exception is the framework's own: a
  second Ctrl+C or SIGTERM kills the process at once, as it does for
  `queue:work`, and the cut-off jobs run again when their reservation
  lapses. The command does not trap signals to prevent that.
- A dashboard or database outage stopping the workers. A failed
  heartbeat or signal read is logged and the workers keep their last
  known state.
- A `queue-go` that exits on the first reserve error. It backs off and
  tries again, as `queue:work` does.

## Approaches

- **A. One process, supervisors as goroutine pools (picked).** Each
  supervisor owns a budget of concurrent jobs and splits it between its
  queues. Built on the framework's public `queue.Worker.Reserve` and
  `Worker.Process`. Small, works the same on Windows, and jobs behave
  exactly as under `queue:work` because the same code settles them.
- **B. A master that spawns child worker processes, as Horizon does.**
  Closest mirror and gives crash isolation, but the framework already
  recovers a panicking job, the children would have to be `queue:work`
  or a second hidden command, and it is about twice the code with
  awkward process signals on Windows.
- **C. Status and buttons over `queue:work`.** Rejected by the owner:
  queue-go must have its own command.

## Design

### Config

```go
queuego.New(func(cfg *queuego.Config) {
	cfg.Supervisors = []queuego.Supervisor{
		{Name: "default", Queues: []string{"high", "default"}, Balance: queuego.BalanceAuto, MaxJobs: 10},
		{Name: "mail", Connection: "redis", Queues: []string{"emails"}, MaxJobs: 4},
	}
})
```

| Field | Default | Meaning |
| --- | --- | --- |
| `Name` | required | Unique. Letters, digits, `-` and `_`. |
| `Connection` | the default queue connection | Any configured connection, tracked or not. |
| `Queues` | the connection's default queue | In priority order. |
| `Balance` | `BalanceOff` | `BalanceOff`, `BalanceSimple` or `BalanceAuto`. |
| `MaxJobs` | 1 | Jobs the supervisor runs at once, across its queues. |
| `MinJobs` | 1 | With `auto`, the slots each queue always keeps. |
| `Sleep` | 3s | Wait before looking again when a queue is empty. |

With no `Supervisors`, `queue-go` runs one supervisor named `default` on
the default connection and its default queue, with `MaxJobs`
from `QUEUE_GO_MAX_JOBS` (default 1). That is the only environment
variable.

Validation when the package registers: names unique and well formed; no empty or repeated queue; `MaxJobs` at least 1; with `simple`
or `auto`, `MaxJobs` at least the number of queues; with `auto`,
`MinJobs` at least 1 and `MinJobs` times the number of queues at most
`MaxJobs`. Two supervisors may work the same queue.

Whether each connection exists is checked when `queue-go` starts, with
`queue.CheckConnection`, because connections added by other packages
are not known when this one registers. A missing one stops the command
with an error before any job is taken.

### Balance modes

- **Off.** One pool of `MaxJobs` slots. Each free slot reserves from all
  the queues in priority order, which is `queue:work --queue=a,b
  --concurrency=N`.
- **Simple.** `MaxJobs` split evenly between the queues, the remainder
  going to the earlier queues. Each queue reserves only for itself.
- **Auto.** Every queue keeps `MinJobs`. Every three seconds the
  remaining slots are shared in proportion to each queue's pending
  count from `queue.Queue.Sizes`, the remainder going to the earlier
  queues. If every queue is empty, or the driver cannot report sizes,
  or the call fails, the split is the simple one. A queue over its new
  share gives slots up as its running jobs finish; nothing is
  interrupted.

A paused supervisor has no slots; its running jobs finish.

### The command

`queue-go` is a long-running command with `WithTicks() true`, so the
application's ticks run in it. They run with host kind `HostCommand`,
not `HostWorker`: a tick filtered with `host.IsWorker()` does not run
under `queue-go`. The README says so.

On start it names itself `<hostname>-<4 random characters>` (the
"process name" below), prints its supervisors, and starts them. It
prints one line per finished job in the framework's style.

It stops on Ctrl+C, SIGTERM or a terminate signal: supervisors stop
reserving, running jobs run to their end with a context that is not
cancelled, its rows are deleted, and it exits with status 0. A process
manager such as systemd restarts it; the README carries the unit file.

### Signals

Stored in the application's default database, which every process
already shares, not the cache: the framework's default cache store is
per process.

Table `queue_go_signals`: `name` (primary key), `at`.

| Command | Row |
| --- | --- |
| `queue-go:pause` | insert `pause` |
| `queue-go:pause <supervisor>` | insert `pause:<supervisor>` |
| `queue-go:continue` | delete `pause` |
| `queue-go:continue <supervisor>` | delete `pause:<supervisor>` |
| `queue-go:terminate` | upsert `terminate` with the current time |

Every process reads the table every two seconds. A supervisor is paused
while `pause` or its own `pause:<name>` row exists. A process remembers
the `terminate` row's value when it starts and terminates when that
value changes, as the framework's `queue:restart` does. No clocks are
compared, so machines with different clocks agree, and a restarted
process ignores the signal that stopped its predecessor.
`queue-go:continue` with no name does not remove per-supervisor pauses.
A pause outlives restarts until it is continued.

### Status

Table `queue_go_supervisors`, one row per supervisor per process:
`process`, `name` (together the primary key), `connection`, `balance`,
`max_jobs`, `queues` (JSON: each queue's name, slots and running jobs),
`paused`, `started_at`, `beat_at`.

Each process upserts its rows on the same two-second tick. A row whose
`beat_at` is older than 15 seconds is treated as gone by every reader,
and the existing `queue-go:prune` (hourly) also deletes rows older than
a minute, which only matters after a crash: a clean stop deletes its
own rows. The 15 seconds compare the reader's clock with the writer's,
so machines need roughly synchronised clocks; the README says so.

Overall status, from the live rows: **inactive** with none, **paused**
when every one is paused, otherwise **running**.

`queue-go:status` prints the status and a table of the live rows. It
exits 0 when running or paused and 1 when inactive, so a health check
can use it.

Both tables ship as one new migration.

### Dashboard

A Status tile joins the tiles, and a Supervisors section sits under the
queue table on the Dashboard screen:

```
Status: Running                              [Pause all] [Terminate]

Supervisors
web-1-k3f9
  default   database   auto    high 7/7 · default 2/3    10    [Pause]
  mail      redis      off     emails 1/4                 4    [Pause]
web-2-x81c
  default   database   auto    high 6/7 · default 3/3    10    [Pause]
```

Each queue shows running jobs over slots. A paused supervisor shows
"Paused" and a Continue button. Pause and Continue for one supervisor
apply to that name on every machine. While everything is paused the
header button reads "Continue all" and the per-supervisor buttons are
disabled, because a named continue does not lift the pause of
everything. Terminate asks for confirmation.
With no live rows the section says that `queue-go` is not running and
names the command.

API, under the existing access check:

- `GET /api/supervisors`: status, whether everything is paused, and the
  live rows grouped by process.
- `POST /api/supervisors/pause` and `/continue`, with an optional
  `supervisor` field.
- `POST /api/supervisors/terminate`.

The package's Go API gains `Pause`, `Continue`, `Terminate` and
`Supervisors` on `*Package`, which the commands and handlers share.

## Tests

- A supervisor works a pushed job to completion and the job is tracked
  as completed; a failing job is retried and failed as its options say.
- Off mode takes the earlier queue first. Simple mode splits evenly.
  Auto mode gives the busier queue more slots and never drops a queue
  below `MinJobs`; with no sizes it falls back to the even split.
- A supervisor never runs more than `MaxJobs` at once.
- A pause stops new jobs and lets a running one finish; continue
  resumes. A named pause leaves other supervisors working.
- Terminate stops a running process and not one started after it. Stopping waits for a running job.
- Rows appear while a process runs, are gone after it stops, and a row
  with an old heartbeat is not listed and is pruned.
- `queue-go:status` exit codes and the three overall states.
- The API endpoints, including the access check.
- Config validation rejects each bad value above.

## Left to the builder

- How slots are counted inside a supervisor (semaphores, counters).
- The reserve-error backoff figures; the framework's are a fine model.
- The wording of console lines and the look of the dashboard section,
  following the existing screens.
- README, CHANGELOG and ROADMAP entries. The ROADMAP also needs tags
  and silencing corrected to merged (#5).
- Checking the new migration on MySQL and MariaDB joins the existing
  follow-up list; it is tried on SQLite and PostgreSQL.
