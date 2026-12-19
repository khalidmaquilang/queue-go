# queue-go

queue-go is a package for [Laravel for Go](https://go.laravel.com) (`go.laravel.com` v0.4.0) that tracks your application's queued jobs from dispatch to finish and serves a dashboard for them. The dashboard lists your queues with their pending, delayed and running counts and how long their oldest job has waited, the pending and completed jobs, and the failed jobs, which you can retry or delete. Each job has a detail page with its data and a log of its attempts. Statistics tiles and graphs of throughput and runtime, per job and per queue, show how the queues have been doing. Jobs on `database` and `redis` queue connections are tracked automatically; other drivers can be tracked with one call. Its own `queue-go` command works your queues in place of `queue:work`, with worker pools you declare in code, balancing between queues by load, and pause, continue and terminate from the command line and the dashboard.

## Installation

Add the module to your application:

```shell
go get github.com/khalidmaquilang/queue-go
```

When you work on the package next to an application, use a Go workspace instead, from the application's directory:

```shell
go work init . ./path/to/queue-go
```

If your application's `go.mod` requires the module at a version that doesn't exist yet (such as `v0.0.0`), Go 1.27 still tries to download it while resolving the workspace's other imports. Point that version at your checkout in `go.work`:

```shell
go work edit -replace github.com/khalidmaquilang/queue-go@v0.0.0=./path/to/queue-go
```

## Usage

### Setting up

1. Add the package to `Packages` in `bootstrap/app.go`:

    ```go
    import queuego "github.com/khalidmaquilang/queue-go"

    func Options() laravel.Options {
    	return laravel.Options{
    		Packages: []laravel.Package{queuego.New()},
    		// ...
    	}
    }
    ```

2. Run the migrations. The package adds five tables, `queue_go_jobs`, `queue_go_attempts`, `queue_go_snapshots`, `queue_go_signals` and `queue_go_supervisors`, on your default database connection:

    ```shell
    laravel migrate
    ```

    Run `migrate` again after upgrading the package: a release can ship new migrations. The tags migration adds a column to `queue_go_jobs`; run it before you set `cfg.Tags`. The statistics migration adds two indexes to `queue_go_jobs` and drops one, which briefly blocks writes to that table on PostgreSQL, so on a large table run `migrate` while the queue is quiet.

3. Start your server and a worker (`npm run dev` or `laravel dev` starts the server, a worker and Vite; otherwise `laravel serve` and `laravel queue:work`), then open `/queue-go`. To use queue-go's own workers instead of `queue:work`, run `laravel serve` and `laravel queue-go`; see [Running the workers](#running-the-workers).

4. Run the scheduler alongside them: `npm run dev` and `laravel dev` do not start it. Use `laravel schedule:work` in development and `laravel schedule:run` every minute in production. The scheduler records the statistics, checks for alerts and trims the tracked jobs; without it, run `laravel queue-go:snapshot`, `laravel queue-go:alert` and `laravel queue-go:prune` yourself.

The dashboard is a single page with five screens:

- **Dashboard**: the statistics tiles, each queue with its pending, delayed and running counts and its wait, the supervisors that are running (see [Running the workers](#running-the-workers)), and the failed jobs below.
- **Metrics**: throughput and runtime per job and per queue, with a graph of each. See [Statistics](#statistics).
- **Pending**: jobs that are waiting, delayed or running, with how long they have waited or run.
- **Completed**: finished jobs, newest first, with their last attempt's outcome and runtime, and their attempts.
- **Failed**: the jobs in your failed-jobs table, with their error. Retry one, delete one, or retry them all. Failures that Laravel Cloud's managed queues keep in place of that table follow them, read-only. When your application keeps no failed jobs at all (`Discard`), every tracked failure is listed read-only.

Lists show 50 jobs a page and refresh every three seconds; the statistics tiles refresh every ten seconds. Clicking a job opens its detail page: its fields, its data, and every attempt with its start, duration, outcome and error.

### Statistics

The Dashboard screen opens with six tiles:

| Tile | What it measures |
| --- | --- |
| Jobs per minute | Jobs completed in the last 5 minutes, divided by 5 and rounded. |
| Jobs past hour | Jobs dispatched in the period, whatever their status. The period is the shorter of one hour and `KeepCompleted`, in whole minutes and at least one, and the label names it. Jobs removed from the queue (for example with `queue:clear`) are not counted, and a job that is retried counts once. |
| Failed jobs past 7 days | Jobs that failed within `KeepFailed` (in whole minutes, at least one), which the label names. This is a count of failures in the period, not the length of the Failed screen: a failure you later delete there still counts, and one that is retried successfully no longer does. |
| Longest wait | The queue whose oldest job that is ready to run has waited longest, and how long. This is a measurement of a job that is waiting now, not an estimate of how long a new job would wait, as Horizon shows. A delayed job whose delay has run out counts as waiting. |
| Max runtime | The queue with the highest average runtime in the newest snapshot. |
| Max throughput | The queue that completed the most jobs in the newest snapshot, and how many: a count per five minutes. |

The three queue tiles name the queue as `connection:queue`. The first four tiles read the tracked jobs on every refresh. The last two read the newest snapshot, and say when it ended once it is more than 15 minutes old.

Longest wait is read from the tracked jobs, so a job that left the queue without being recorded (for example one deleted from the queue's storage by hand) can show as waiting until it is trimmed as stale (`QUEUE_GO_KEEP_STALE`).

The queue table's **Wait** column shows the same measurement for each queue: how long its oldest ready job has waited. A queue with nothing waiting shows none, and so does a queue whose driver reports no pending jobs, even when tracked rows say otherwise.

The **Metrics** screen lists each job (**Jobs**) or each queue (**Queues**) that completed jobs within the kept snapshots, with how many completed in the newest snapshot (**Throughput (per 5 min)**) and their average runtime. Click one to see two graphs across the kept snapshots: throughput per five minutes and average runtime. A gap in a graph means that five-minute period was not recorded; a zero means it was recorded and nothing finished. Failed jobs are counted in neither.

The figures come from snapshots: one record of each finished five-minute period (from :00 to :05, :05 to :10, and so on, in UTC) with the completed jobs' count and average runtime per job and per queue. The `queue-go:snapshot` command records each period that ended at least 30 seconds ago and is not recorded yet, then deletes the periods older than the newest `KeepSnapshots`. It prints how many it recorded. A period that fails to record does not stop the others; the command reports the error after recording the rest. The package schedules it every minute: it looks every minute for a five-minute period that has finished, so a period is recorded about a minute after it ends, and a run with nothing to record costs one small query. Each period is recorded once, so it is safe to run by hand, or on several servers at once:

```shell
laravel queue-go:snapshot
```

A period can only be recorded while its completed jobs are still kept, so on its first run, or after the scheduler has been stopped, the command fills in the missed periods that started within `KeepCompleted` (at most `KeepSnapshots` of them) and leaves older ones as gaps.

`queue-go:clear-metrics` deletes every snapshot. The graphs fill again from the next run:

```shell
laravel queue-go:clear-metrics
```

Graphs need:

- the application's scheduler running (`laravel schedule:work`, or `laravel schedule:run` every minute), or `queue-go:snapshot` run some other way every minute;
- `QUEUE_GO_KEEP_COMPLETED` of at least 10 minutes. With less, a finished period's jobs are not kept long enough for it to be recorded reliably, and the Metrics screen says graphs need more.

The tiles that read the tracked jobs work without either. Statistics add no further work to dispatching or running a job: the tiles read the tracked rows, and the snapshot reads each finished five-minute period's rows once.

### Alerts

Every minute, queue-go compares each queue's wait (the figure in the dashboard's Wait column: how long its oldest ready job has waited) with a threshold, 60 seconds unless you change it. A queue over its threshold raises one alert, and a queue that stays slow raises another every `AlertEvery` (5 minutes by default). There is no notice when the queue recovers.

An alert is a `queuego.LongWait` with the connection, the queue and the wait. It is always dispatched as an event, and it is also sent as a notification when you set `AlertRoutes`:

```go
queuego.New(func(cfg *queuego.Config) {
	cfg.AlertRoutes = notification.Routes{
		"mail":  mail.Addr("ops@example.com", "Operations"),
		"slack": slack.Route{Channel: "C0123ABCDEF"},
	}
	cfg.AlertWaits = map[string]time.Duration{
		"database:reports": 10 * time.Minute, // slow by design
		"database:low":     0,                // never alerts
	}
})
```

The routes are the framework's on-demand notification routes: `"mail"`, `"slack"` and `"sms"`. Each channel you name must be set up in your application, and the notification is sent at once, not queued, so a slow queue cannot delay the news that it is slow. To do something else with an alert (other recipients per queue, a pager, a metric), listen for the event:

```go
laravel.Listen(func(ctx context.Context, alert queuego.LongWait) error {
	// alert.Connection, alert.Queue, alert.Wait
	return nil
})
```

The check runs in your scheduler; without it, run it yourself every minute. It prints how many alerts it raised:

```shell
laravel queue-go:alert
```

A failure (a listener returns an error, or a channel cannot be reached) does not stop the other channels or the other queues' alerts; the command reports it after doing the rest. An alert that reached no one is tried again on the next run: with routes set, that means no channel accepted it, and your listeners then receive the event again.

Things to know:

- Repeats are held back with a key in your application's cache, so set `CACHE_STORE` to `database` or `redis`. The default `memory` store lives in one process: it works under the long-running `laravel schedule:work`, but with `laravel schedule:run` every minute, or `queue-go:alert` from cron, each run starts with an empty cache and a slow queue alerts every minute. Servers that each run the scheduler need a store they share for the same reason.
- When the cache itself fails, the alert is still raised, so a slow queue can alert every minute until the cache is back.
- The wait is the tracked one. A job its backend lost still counts as waiting until `queue-go:prune` removes it as stale, so it can raise alerts.
- Alerts cover wait time only, not failures or throughput.

### Tags and silencing

A tag is a label you give a job when it is dispatched, so you can list the jobs that carry it. Set `cfg.Tags` to a function that returns a job's tags. It receives a `queuego.Job` with the job's `ID`, `Name`, `Connection`, `Queue`, `Data`, `BatchID` and `DispatchedAt`. `Data` holds the job's exported fields as JSON, and a model field is stored as its ID:

```go
import (
	"encoding/json"
	"strconv"
)

queuego.New(func(cfg *queuego.Config) {
	cfg.Tags = func(job queuego.Job) []string {
		var data struct{ UserID int }
		if err := json.Unmarshal(job.Data, &data); err != nil || data.UserID == 0 {
			return nil
		}

		return []string{"user:" + strconv.Itoa(data.UserID)}
	}
})
```

Each tag is trimmed. An empty tag, a repeat and a tag that contains a newline or a NUL byte or isn't valid UTF-8 are dropped.

`Tags` runs once for each job when it is pushed (for each job of a bulk push too), in the process that dispatches it, and never when a worker picks the job up. Keep it quick and free of side effects. A panic in it is logged and the job is tracked without tags. A job retried from Failed is tagged again, and a job pushed before you set the function has no tags.

On the Pending, Completed and Failed screens, the **Tag** box shows only the jobs that carry one tag. The match is the whole tag, exact and case-sensitive, and `%` and `_` mean themselves. The tag is kept in the URL (`#/pending?tag=user:5`), and the Pending, Completed and Failed links keep it while you move between those three screens. The failed-jobs panel on the Dashboard screen has the same box; submitting it opens the filtered Failed screen. A job's tags are shown on its detail page, each one a link to the Pending list filtered by it. The job tables have no tags column.

On a filtered Failed screen, **Retry all** is hidden, because it retries every failed job, and a failed job that queue-go no longer tracks is not listed, because its tags are gone.

The filter scans the tracked jobs without an index, so on a very large `queue_go_jobs` table it is slower; the retention settings keep that table small.

`cfg.Silenced` lists full job names, for jobs that are noisy and rarely worth reading: `app/jobs.SendEmail`, or the job's `JobName`. A job's full name is the tooltip on its name in the tables and the Name on its job page.

```go
cfg.Silenced = []string{"app/jobs.SendEmail"}
```

Silenced jobs are left out of the Completed list and its total, and only there. They still appear in Pending and Failed, in a batch's jobs, in the statistics, and on their own job page.

### Batches

The **Batches** screen lists the job batches your application dispatches, newest first, 50 a page. Each row shows the batch's name (its ID when it has none), a progress bar with its percentage, how many jobs failed, when it was created and its status: running, finished or cancelled. Click a batch to see its total, pending, processed and failed counts, and its jobs in the same table as the Pending screen. A job's detail page links to its batch.

**Retry failed** and **Cancel** call the framework's `queue.RetryBatch` and `queue.CancelBatch`, so they do what the same calls from your code do. Retry failed is enabled when the batch has failed jobs and is running or finished. Cancel is enabled while the batch is running, and asks to confirm. When the framework refuses (for example, retrying a cancelled batch), the screen shows its message.

The figures are the framework's. It counts a failed job as still pending, so a batch dispatched with `AllowFailures` where one of two jobs failed shows as finished at 50%.

A batch is listed while queue-go still tracks one of its jobs, and leaves the list when `queue-go:prune` removes the last of them. Batches dispatched before queue-go was installed are not listed, and queue-go does not prune the framework's batch tables: use `queue.PruneBatches`. A listed batch the framework no longer stores shows as "No longer stored". A batch is ordered by its earliest job that queue-go still tracks, so after older jobs are pruned and a failed one is retried, an old batch can move to the top of the list. Batches add no extra write to dispatching or running a job, only one more index entry when a job is inserted; the lists read the tracked jobs and the framework's batch store when the screen refreshes.

### Running the workers

`queue-go` is a long-running command that works your queues in place of `queue:work`, as `php artisan horizon` does in Laravel PHP. It runs in one process: its supervisors are pools of goroutines, each with a budget of jobs it runs at once. A job behaves exactly as under `queue:work`: the same retries, timeouts, events, tracking and failure handling, because the framework's own worker settles it. It prints a line per finished job, as `queue:work` does. It never starts `queue:work`.

```shell
laravel queue-go
```

It runs until you press Ctrl+C or send SIGTERM, or until `queue-go:terminate` is run. Then it stops taking jobs, waits for the jobs it is running, removes its status rows and exits with status 0. The `--stop-when-empty` flag makes it exit once nothing is running and the queues of every supervisor that is not paused are empty (so at once when every supervisor is paused), which suits a script or a test:

```shell
laravel queue-go --stop-when-empty
```

Each process names itself `<hostname>-<4 random characters>`. Several machines (or several processes on one) can run `queue-go` against the same queues.

#### Supervisors

A supervisor is one pool of workers. Declare them with `cfg.Supervisors`:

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
| `Balance` | `queuego.BalanceOff` | `BalanceOff`, `BalanceSimple` or `BalanceAuto`. |
| `MaxJobs` | 1 | Jobs the supervisor runs at once, across its queues. |
| `MinJobs` | 1 | With `BalanceAuto`, the slots each queue always keeps. |
| `Sleep` | 3 seconds | How long to wait before looking again when a queue is empty. |

With no `Supervisors`, `queue-go` runs one supervisor named `default` on the default connection and its default queue, with `MaxJobs` from `QUEUE_GO_MAX_JOBS` (default 1). That is queue-go's only worker setting in the environment: the lists are Go code, so branch on your own environment to vary them. Two supervisors may work the same queue.

The application fails to start, naming the supervisor, when a name is empty, badly formed or used twice; a queue is empty or repeated; `MaxJobs`, `MinJobs` or `Sleep` is below its minimum (1, 1 and 0); `Balance` is not one of the three; with `BalanceSimple`, `MaxJobs` is less than the number of queues; or with `BalanceAuto`, `MinJobs` times the number of queues is more than `MaxJobs`. Whether each connection exists is checked when `queue-go` starts, and a missing one stops the command before it takes a job.

The three balance modes say how a supervisor shares its `MaxJobs` slots between its queues:

- **`BalanceOff`** keeps one pool of `MaxJobs` slots. Each free slot looks for a job in the queues in the order you listed them, so an earlier queue is always taken first. This is `queue:work --queue=a,b --concurrency=N`.
- **`BalanceSimple`** splits `MaxJobs` evenly between the queues, the remainder going to the earlier ones. Each queue takes jobs only for itself.
- **`BalanceAuto`** gives every queue `MinJobs` slots and, every three seconds, shares the rest in proportion to each queue's pending jobs, the remainder going to the earlier queues. When every queue is empty, or the driver cannot report queue sizes (or the call fails), the split is the simple one. A queue over its new share gives slots up as its running jobs finish: a job that has been taken is never interrupted.

A paused supervisor has no slots, and its running jobs finish.

#### Pause, continue, terminate and status

These commands work from any machine that shares your database, and reach every running process within a few seconds:

| Command | Does |
| --- | --- |
| `laravel queue-go:pause [supervisor]` | Stops every supervisor, or the named one, taking jobs. Running jobs finish. |
| `laravel queue-go:continue [supervisor]` | Lifts the pause of everything, or of the named supervisor. |
| `laravel queue-go:terminate` | Asks every running `queue-go` process to finish its jobs and exit. |
| `laravel queue-go:status` | Prints `running`, `paused` or `inactive`, and a table of the live supervisors: each one's status (`running` or `paused`) and each queue's running jobs over its slots, just the running jobs for `BalanceOff`, and just the queue names for a paused supervisor. |

`queue-go:status` exits with 0 when running or paused and 1 when inactive, so a health check can use it. `queue-go:pause` with a name that is neither configured nor running fails with an error that lists the known supervisors. `queue-go:continue` takes any name, so the pause of a supervisor you have since removed can still be lifted. `queue-go:continue` with no name lifts only the pause of everything: a supervisor paused by name stays paused until continued by name. A pause outlives restarts until it is continued. A process terminates only for a `queue-go:terminate` made after it started, so a process you start afterwards keeps running.

The signals live in the `queue_go_signals` table, and each process reports every supervisor it runs in `queue_go_supervisors` every two seconds. The status is read from the rows beaten in the last 15 seconds: **inactive** when there are none, **paused** when every one is paused, otherwise **running**. A stopping process stays listed, with no slots, until its running jobs finish; then it deletes its own rows, and `queue-go:prune` deletes rows left by a crash. The status in the dashboard's header, shown on every screen, is the same, and a Supervisors section on the Dashboard screen lists each process with its supervisors: connection, balance mode, a row of squares for its slots that fill as jobs run, each queue's running jobs over its slots (just the running jobs for `BalanceOff`, which does not split slots between queues), and `MaxJobs`. It has Pause and Continue buttons for each supervisor, which act on that name on every machine, and Pause all (or Continue all) and Terminate buttons; terminating asks for confirmation. While everything is paused the per-supervisor buttons are disabled, because continuing one name does not lift the pause of everything. With nothing running, the section says that `queue-go` is not running and names the command. The buttons use the dashboard's access check.

#### In production

Run `queue-go` under a process supervisor so it restarts when it exits, such as systemd:

```ini
# /etc/systemd/system/app-worker.service
[Unit]
Description=Queue worker
After=network.target

[Service]
WorkingDirectory=/srv/app
ExecStart=/srv/app/app queue-go
Restart=always
KillSignal=SIGTERM
TimeoutStopSec=150

[Install]
WantedBy=multi-user.target
```

On SIGTERM the process stops taking jobs and waits for the ones it is running. Set the stop timeout to more than twice your longest job's `Timeout`, so a job that times out on its last attempt still has time to run its `Failed` method.

In a deploy script, run `laravel queue-go:terminate` after the new release is in place: every process finishes its jobs and exits, and the process supervisor starts it again on the new code. This replaces `queue:restart`.

Limits to know:

- The framework's `queue:pause`, `queue:continue` and `queue:restart` do not affect `queue-go`: their state is private to the framework. Use the `queue-go:` commands.
- Your application's scheduled ticks run inside `queue-go`, with the command host kind rather than the worker kind, so a tick filtered with `host.IsWorker()` does not run there.
- The status rows are judged by the reader's clock against the writer's, so machines need roughly synchronised clocks.
- A second Ctrl+C or SIGTERM stops the process at once, as it does for `queue:work`; the jobs it cut off run again when their reservation lapses.
- A failed status write or signal read is logged, and the workers keep their last known state: a dashboard or database outage does not stop them. A reserve error makes a lane back off and try again; with `--stop-when-empty` the command exits with the error instead.
- At the debug log level, the queries `queue-go` makes every two and three seconds (signals and status rows, and the queue sizes for `BalanceAuto`) are logged continuously.
- On Laravel Cloud, keep the managed workers: Cloud scales them itself, and the dashboard then shows no supervisors.

### Configuration

The environment sets the package's settings, and the functions you pass to `New` change them afterwards:

| Field | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `Path` | `QUEUE_GO_PATH` | `queue-go` | Where the dashboard is served |
| `KeepCompleted` | `QUEUE_GO_KEEP_COMPLETED` (minutes) | 60 minutes | How long completed jobs are kept |
| `KeepFailed` | `QUEUE_GO_KEEP_FAILED` (minutes) | 10080 minutes (7 days) | How long failed jobs are kept |
| `KeepStale` | `QUEUE_GO_KEEP_STALE` (minutes) | 10080 minutes (7 days) | How long jobs that never finished are kept, counted from their last change |
| `KeepSnapshots` | `QUEUE_GO_KEEP_SNAPSHOTS` (a count) | 24 (about two hours) | How many five-minute snapshots are kept, which is how far back the graphs go; at most 2016 (a week) |
| `AlertWait` | `QUEUE_GO_ALERT_WAIT` (seconds) | 60 seconds | How long a queue's oldest ready job may wait before the queue alerts |
| `AlertWaits` | none | nil | Thresholds for single queues, keyed `connection:queue`; zero turns that queue's alerts off |
| `AlertEvery` | `QUEUE_GO_ALERT_EVERY` (minutes) | 5 minutes | The shortest gap between two alerts for one queue |
| `AlertRoutes` | none | nil | Who an alert is sent to; nil sends no notification |
| `Tags` | none | nil | Returns a job's tags when it is pushed; nil stores none |
| `Silenced` | none | nil | Full job names left out of the Completed list |
| `Supervisors` | `QUEUE_GO_MAX_JOBS` (a count) for the default one | one named `default` | The worker pools `queue-go` runs; see [Running the workers](#running-the-workers) |
| `Authorize` | none | nil | Decides who may open the dashboard |

`Path` must not be empty or contain whitespace, every `Keep` duration, `AlertWait` and `AlertEvery` must be more than zero, an `AlertWaits` value must not be negative, `AlertRoutes` may only name `mail` (a `mail.Address`), `slack` (a `slack.Route`) and `sms` (a phone number string), and `KeepSnapshots` must be from 1 to 2016; otherwise the application fails to start with an error naming the setting.

The `queue-go:prune` command deletes tracked jobs that are past their retention and prints how many it deleted. The package schedules it hourly, so it runs wherever your scheduler runs. Without the scheduler (`laravel schedule:run` every minute, or `laravel schedule:work`; `npm run dev` does not start it), the tables are never trimmed unless you run the command yourself:

```shell
laravel queue-go:prune
```

Pruning only touches the package's own tables. Your failed-jobs table is managed by the framework: trim it with `queue:flush`.

### Authorizing the dashboard

Without `Authorize`, the dashboard and its API are served only when the application runs in the `local` environment, and answer `403` everywhere else. To open it in other environments, give it an `Authorize` function. It runs on every dashboard request, after your web middleware, so it can read the logged-in user:

```go
queuego.New(func(cfg *queuego.Config) {
	cfg.Path = "admin/queues"
	cfg.Authorize = func(r *web.Request) bool {
		user := models.CurrentUser(r)

		return user != nil && user.IsAdmin
	}
})
```

`user.IsAdmin` stands for whatever your application uses to tell who may see the dashboard. With `Authorize` set, the environment no longer matters: the function alone decides.

### Tracking SQS, Laravel Cloud and custom drivers

The package tracks every `database` and `redis` queue connection on its own. It can't wrap the `sqs` and `cloud` drivers, or a driver of your own, so wrap them yourself with `queuego.Track(name, driver)`. Pass the connection's name, because a driver is never told which connection it serves. Register the wrapped connection in your options' `Register` function:

```go
Register: func(app *laravel.Registrar) error {
	sqs := app.Config().Queue.Connections["sqs"]
	app.QueueConnection("sqs", queue.Connection{
		Driver: queuego.Track("sqs", sqsqueue.New(sqs.SQS, sqsqueue.Options{})),
		Queue:  sqs.Queue,
	})

	cloud := app.Config().Queue.Connections["cloud"]
	app.QueueConnection("cloud", queue.Connection{
		Driver: queuego.Track("cloud", sqsqueue.NewCloud(cloud.SQS, cloud.Cloud, sqsqueue.Options{})),
		Queue:  cloud.Queue,
	})

	return nil
},
```

When you build an SQS driver yourself, give `sqsqueue.Options` a shared `Cache` if you use payload overflow. A driver of your own is wrapped the same way, for example `queuego.Track("cloudflare", cloudflare.New(accountID, token))`.

The wrapped driver keeps exactly the optional interfaces of the driver inside it (`queue.BulkPusher`, `queue.Sizer`, `io.Closer`), so the queue and the worker treat it as they treat the original. `sync` and `discard` connections are never tracked.

### What it costs

- Every write goes to your default database. A job that succeeds on its first attempt adds five small writes: its push, its reservation, its settlement, its attempt and its completion. Each retry adds three more.
- On `redis` and SQS queues, which otherwise need no SQL, those writes add database work to every dispatch and every job a worker runs.
- Statistics add no further writes to dispatching or running a job. The tiles run a few counting queries on each dashboard refresh, and `queue-go:snapshot` reads the jobs completed in each five-minute period once and writes one row per job name and per queue in it.
- `queue_go_jobs` keeps a plaintext copy of each job's data for as long as the retention settings keep the job, and anyone `Authorize` lets in can read it on the job's detail page.

### Known limits

- The Failed screen reads the whole failed-jobs table on each refresh, because the framework's failed-jobs store offers no paging. A very large table makes the screen slow; trim it with `queue:flush` (for example `laravel queue:flush --hours=48` on a schedule).
- Jobs dispatched in tests run on the `sync` connection and are not tracked.
- Tracing spans of tracked jobs report the wrapper's package, `queue-go`, as `messaging.system`, instead of `database`, `redis` or `aws_sqs`.
- The package reads the framework's queue payload, whose format is internal to the framework. A framework upgrade may need a package update.
- Only jobs that a worker with the package installed reserves and finishes are tracked to the end. A job run by a worker built without the package stays pending in the tracked lists until `queue-go:prune` removes it as stale.
- Deleting a failed job (from the dashboard, `queue:forget` or `queue:flush`) removes it from your failed-jobs table and from the Failed screen. Its tracked record stays until it is pruned, reachable only by its detail URL (`#/jobs/<id>`).
- The JSON API under `/<path>/api` serves the dashboard. It is internal and may change in any release.
- Databases: developed and tested on SQLite and PostgreSQL. MySQL and MariaDB are not yet verified.
- The tiles split a queue's name into connection and queue at its first colon, so a queue connection whose configured name contains a colon is shown with the wrong connection and queue on the Max runtime and Max throughput tiles.
- Statistics go back only as far as the kept snapshots (`KeepSnapshots`, two hours by default). There is no longer history.
- The tags filter was tried on SQLite and PostgreSQL, like the rest of the package; MySQL and MariaDB are not verified.
- Until you run the tags migration after upgrading, jobs are still tracked (while `cfg.Tags` is not set), but the dashboard's job lists and job pages fail to load.
- The supervisor tables and queries were tried on SQLite and PostgreSQL; MySQL and MariaDB are not verified. The race detector has not been run on the supervisors.
- Balancing is per process, from the shared queue sizes: machines do not balance between each other. It weighs pending jobs, not runtime.

### Rebuilding the dashboard

The dashboard's built files in `dist/` are embedded in the Go package, so applications need no frontend build. Its source lives in `frontend/` (React, TypeScript and Tailwind CSS, with one font file, Work Sans, that is built into `dist/` too; nothing is loaded from another server). After changing it, rebuild `dist/` and commit the result:

```shell
cd frontend
npm install
npm run build
```

## Testing

```shell
gofmt -l .
go vet ./...
go test ./...
```

The tests run on an in-memory SQLite database and need no services. The Redis driver test runs only when `REDIS_URL` names a Redis server. To check the frontend's types, run `npm run types:check` in `frontend/`.

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for what has changed recently.

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
