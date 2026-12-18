# queue-go

queue-go is a package for [Laravel for Go](https://go.laravel.com) (`go.laravel.com` v0.4.0) that tracks your application's queued jobs from dispatch to finish and serves a dashboard for them. The dashboard lists your queues with their pending, delayed and running counts, the pending and completed jobs, and the failed jobs, which you can retry or delete. Each job has a detail page with its data and a log of its attempts. Jobs on `database` and `redis` queue connections are tracked automatically; other drivers can be tracked with one call.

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

2. Run the migrations. The package adds two tables, `queue_go_jobs` and `queue_go_attempts`, on your default database connection:

    ```shell
    laravel migrate
    ```

3. Start your server and a worker (`laravel dev`, or `laravel serve` and `laravel queue:work`), then open `/queue-go`.

The dashboard is a single page with four screens:

- **Dashboard**: each queue with its pending, delayed and running counts, and the failed jobs below it.
- **Pending**: jobs that are waiting, delayed or running, with how long they have waited or run.
- **Completed**: finished jobs, newest first, with their last attempt's outcome and runtime, and their attempts.
- **Failed**: the jobs in your failed-jobs table, with their error. Retry one, delete one, or retry them all. Failures that Laravel Cloud's managed queues keep in place of that table follow them, read-only. When your application keeps no failed jobs at all (`Discard`), every tracked failure is listed read-only.

Lists show 50 jobs a page and refresh every three seconds. Clicking a job opens its detail page: its fields, its data, and every attempt with its start, duration, outcome and error.

### Configuration

The environment sets the package's settings, and the functions you pass to `New` change them afterwards:

| Field | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `Path` | `QUEUE_GO_PATH` | `queue-go` | Where the dashboard is served |
| `KeepCompleted` | `QUEUE_GO_KEEP_COMPLETED` (minutes) | 60 minutes | How long completed jobs are kept |
| `KeepFailed` | `QUEUE_GO_KEEP_FAILED` (minutes) | 10080 minutes (7 days) | How long failed jobs are kept |
| `KeepStale` | `QUEUE_GO_KEEP_STALE` (minutes) | 10080 minutes (7 days) | How long jobs that never finished are kept, counted from their last change |
| `Authorize` | none | nil | Decides who may open the dashboard |

`Path` must not be empty or contain whitespace, and every `Keep` duration must be more than zero; otherwise the application fails to start with an error naming the setting.

The `queue-go:prune` command deletes tracked jobs that are past their retention and prints how many it deleted. The package schedules it hourly, so it runs wherever your scheduler runs. Without the scheduler (`laravel schedule:run` every minute, or `laravel schedule:work`), the tables are never trimmed unless you run the command yourself:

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
- This release has no statistics, tags, batch screen or worker supervision yet. See the [roadmap](ROADMAP.md).

### Rebuilding the dashboard

The dashboard's built files in `dist/` are embedded in the Go package, so applications need no frontend build. Its source lives in `frontend/` (React, TypeScript and Tailwind CSS). After changing it, rebuild `dist/` and commit the result:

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
