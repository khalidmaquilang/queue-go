package queuego_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/logging"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/khalidmaquilang/queue-go"
)

// newAPIApp is a worker application in the local environment, where the
// dashboard needs no Authorize function.
func newAPIApp(t *testing.T, pkg *queuego.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	options := queuego.AppOptions(pkg)
	options.Logger = slog.New(web.LogHandler(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError})))

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_ENV": "local"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	}, with...)

	return laraveltest.New(t, options, with...)
}

func work(client *laraveltest.Client) {
	client.Command("queue:work --stop-when-empty").AssertSuccessful()
}

func dispatch(t *testing.T, client *laraveltest.Client, job any) queue.JobID {
	t.Helper()
	id, err := queue.Dispatch(client.Context(), job)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

type jobsBody struct {
	Data    []map[string]any `json:"data"`
	Page    int              `json:"page"`
	PerPage int              `json:"per_page"`
	Total   int              `json:"total"`
}

func TestQueuesReportCounts(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	dispatch(t, client, queuego.Succeeds{})
	dispatch(t, client, queuego.Succeeds{})
	if _, err := queue.Delay(10*time.Minute).Dispatch(client.Context(), queuego.Succeeds{}); err != nil {
		t.Fatal(err)
	}

	client.GetJSON("/queue-go/api/queues").AssertOK().
		AssertJSONPath("queues.0.connection", "database").
		AssertJSONPath("queues.0.queue", "default").
		AssertJSONPath("queues.0.pending", 2).
		AssertJSONPath("queues.0.delayed", 1).
		AssertJSONPath("queues.0.running", 0)
}

func TestPendingAndCompletedLists(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	done := dispatch(t, client, queuego.Succeeds{})
	work(client)
	waiting := dispatch(t, client, queuego.Succeeds{})

	pending := client.GetJSON("/queue-go/api/jobs?status=pending").AssertOK().JSON[jobsBody]()
	if pending.Total != 1 || len(pending.Data) != 1 || pending.Data[0]["id"] != string(waiting) || pending.Data[0]["status"] != "pending" {
		t.Fatalf("the pending list is %+v, want only job %s", pending, waiting)
	}
	if pending.Data[0]["outcome"] != "" || pending.Data[0]["duration_ms"] != nil {
		t.Errorf("a job that never ran has outcome %v and duration %v, want none", pending.Data[0]["outcome"], pending.Data[0]["duration_ms"])
	}
	if pending.Page != 1 || pending.PerPage != 50 {
		t.Errorf("the page is %d of %d per page, want 1 of 50", pending.Page, pending.PerPage)
	}

	completed := client.GetJSON("/queue-go/api/jobs?status=completed").AssertOK().JSON[jobsBody]()
	if completed.Total != 1 || len(completed.Data) != 1 || completed.Data[0]["id"] != string(done) || completed.Data[0]["finished_at"] == nil {
		t.Fatalf("the completed list is %+v, want only job %s, finished", completed, done)
	}
	if _, ok := completed.Data[0]["duration_ms"].(float64); !ok || completed.Data[0]["outcome"] != "succeeded" {
		t.Errorf("the completed job has outcome %v and duration %v, want succeeded and a number", completed.Data[0]["outcome"], completed.Data[0]["duration_ms"])
	}
}

func TestTheCompletedListShowsTheLastAttempt(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	dispatch(t, client, queuego.FailsOnce{})
	work(client)

	client.GetJSON("/queue-go/api/jobs?status=completed").AssertOK().
		AssertJSONPath("data.0.attempts", 2).
		AssertJSONPath("data.0.outcome", "succeeded")
}

func TestSloppyPagingNeverErrors(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	dispatch(t, client, queuego.Succeeds{})

	for _, page := range []string{"0", "-3", "abc", ""} {
		body := client.GetJSON("/queue-go/api/jobs?page=" + page).AssertOK().JSON[jobsBody]()
		if body.Page != 1 || len(body.Data) != 1 {
			t.Errorf("page=%q answers page %d with %d jobs, want page 1 with 1", page, body.Page, len(body.Data))
		}
	}
	for _, page := range []string{"999", "9223372036854775807"} {
		body := client.GetJSON("/queue-go/api/jobs?page=" + page).AssertOK().JSON[jobsBody]()
		if len(body.Data) != 0 || body.Total != 1 || body.Data == nil {
			t.Errorf("page=%s answers %+v, want an empty list of 1 job in total", page, body)
		}
	}
	body := client.GetJSON("/queue-go/api/jobs?status=nonsense").AssertOK().JSON[jobsBody]()
	if len(body.Data) != 1 {
		t.Errorf("an unknown status lists %d jobs, want the pending one", len(body.Data))
	}
	client.GetJSON("/queue-go/api/failed?page=-1").AssertOK().AssertJSONPath("page", 1).AssertJSONCount("data", 0)
}

func TestJobDetailIncludesDataAndAttempts(t *testing.T) {
	pkg := queuego.New()
	client := newAPIApp(t, pkg)
	id := dispatch(t, client, queuego.FailsOnce{})
	work(client)

	job, _, found, err := pkg.Job(client.Context(), string(id))
	if err != nil || !found {
		t.Fatalf("the job isn't tracked: %t, %v", found, err)
	}
	var want any
	if err := json.Unmarshal(job.Data, &want); err != nil {
		t.Fatal(err)
	}

	body := client.GetJSON("/queue-go/api/jobs/" + string(id)).AssertOK().JSON[map[string]any]()
	if !reflect.DeepEqual(body["data"], want) {
		t.Errorf("data is %#v, want the job's JSON %#v", body["data"], want)
	}
	if body["status"] != "completed" || body["attempts"] != float64(2) {
		t.Errorf("the job is %v after %v attempts, want completed after 2", body["status"], body["attempts"])
	}
	log, _ := body["attempt_log"].([]any)
	if len(log) != 2 {
		t.Fatalf("attempt_log has %d entries, want 2: %v", len(log), body["attempt_log"])
	}
	first := log[0].(map[string]any)
	if first["number"] != float64(1) || first["outcome"] != "retrying" || first["error"] != "the first attempt fails" {
		t.Errorf("the first attempt is %v, want number 1, retrying, with the job's error", first)
	}

	client.GetJSON("/queue-go/api/jobs/nope").AssertNotFound()
}

func TestFailedJobsCanBeRetriedAndDeleted(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatch(t, client, queuego.AlwaysFails{})
	work(client)

	client.GetJSON("/queue-go/api/failed").AssertOK().
		AssertJSONPath("retryable", true).
		AssertJSONPath("data.0.id", string(id)).
		AssertJSONPath("data.0.name", failedJob(t, client, id).Name()).
		AssertJSONPath("data.0.attempts", 1).
		AssertJSONPath("data.0.connection", "database")

	client.PostJSON("/queue-go/api/failed/"+string(id)+"/retry", nil).AssertNoContent()
	client.AssertDatabaseCount("failed_jobs", 0)
	if job, _ := trackedJob(t, client, id); job.Status != queuego.StatusPending {
		t.Fatalf("the retried job is %s, want pending", job.Status)
	}

	work(client)
	client.AssertDatabaseCount("failed_jobs", 1)
	client.DeleteJSON("/queue-go/api/failed/" + string(id)).AssertNoContent()
	client.AssertDatabaseCount("failed_jobs", 0)

	client.PostJSON("/queue-go/api/failed/nope/retry", nil).AssertNotFound()
	client.DeleteJSON("/queue-go/api/failed/nope").AssertNotFound()
}

func TestRetryAllRetriesEveryFailedJob(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	for range 3 {
		dispatch(t, client, queuego.AlwaysFails{})
	}
	work(client)
	client.AssertDatabaseCount("failed_jobs", 3)

	client.PostJSON("/queue-go/api/failed/retry", nil).AssertOK().AssertExactJSON(map[string]any{"retried": 3, "failed": 0})
	client.AssertDatabaseCount("failed_jobs", 0)
}

func insertFailed(t *testing.T, client *laraveltest.Client, id, connection, payload string) {
	t.Helper()
	err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
		"job_id": id, "connection": connection, "queue": "default", "payload": payload,
		"error": "it broke before the package was installed", "failed_at": time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFailuresFromBeforeInstallAreListed(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	insertFailed(t, client, "old-1", "database", `{"job":"app.OldJob"}`)

	client.GetJSON("/queue-go/api/failed").AssertOK().
		AssertJSONPath("total", 1).
		AssertJSONPath("data.0.id", "old-1").
		AssertJSONPath("data.0.name", "app.OldJob").
		AssertJSONPath("data.0.attempts", 0).
		AssertJSONPath("data.0.error", "it broke before the package was installed")
}

func TestARefusedRetryIsReported(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	insertFailed(t, client, "orphan", "gone", `{"job":"app.OldJob"}`)

	res := client.PostJSON("/queue-go/api/failed/orphan/retry", nil).AssertConflict()
	if body := res.JSON[map[string]string](); body["message"] == "" {
		t.Errorf("the refusal has no message: %v", body)
	}
	client.PostJSON("/queue-go/api/failed/retry", nil).AssertOK().AssertExactJSON(map[string]any{"retried": 0, "failed": 1})
}

func TestDiscardedFailedJobsAreReadOnly(t *testing.T) {
	// With nowhere to store the failure, the worker logs it.
	var logs bytes.Buffer
	client := newAPIApp(t, queuego.New(), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		configure := options.Configure
		options.Configure = func(cfg *config.Config, env *config.Env) {
			configure(cfg, env)
			cfg.Queue.Failed.Discard = true
		}
		options.Logger = slog.New(web.LogHandler(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError})))
	}))
	id := dispatch(t, client, queuego.AlwaysFails{})
	work(client)
	if !strings.Contains(logs.String(), "the job always fails") {
		t.Errorf("the worker didn't log the failure:\n%s", &logs)
	}

	client.GetJSON("/queue-go/api/failed").AssertOK().
		AssertJSONPath("retryable", false).
		AssertJSONPath("reason", "This application does not store failed jobs.").
		AssertJSONPath("total", 1).
		AssertJSONPath("data.0.id", string(id)).
		AssertJSONPath("data.0.attempts", 1).
		AssertJSONPath("data.0.retryable", false).
		AssertJSONPath("retryable_total", 0)

	client.PostJSON("/queue-go/api/failed/"+string(id)+"/retry", nil).AssertConflict()
	client.PostJSON("/queue-go/api/failed/retry", nil).AssertConflict()
	client.DeleteJSON("/queue-go/api/failed/" + string(id)).AssertConflict()
}

// backendKeepsFailures is a queue on the jobs table whose backend records
// permanent failures itself, as Laravel Cloud's does: its jobs are
// queue.Failers.
type backendKeepsFailures struct{}

func (backendKeepsFailures) jobs(ctx context.Context) *queue.DatabaseDriver {
	return queue.NewDatabaseDriver(db.From(ctx), "jobs")
}

func (b backendKeepsFailures) Push(ctx context.Context, name string, payload []byte, delay time.Duration) error {
	return b.jobs(ctx).Push(ctx, name, payload, delay)
}

func (b backendKeepsFailures) Reserve(ctx context.Context, queues []string) (queue.Reserved, error) {
	job, err := b.jobs(ctx).Reserve(ctx, queues)
	if job == nil || err != nil {
		return job, err
	}

	return keptFailure{job}, nil
}

func (b backendKeepsFailures) Clear(ctx context.Context, name string) (int64, error) {
	return b.jobs(ctx).Clear(ctx, name)
}

type keptFailure struct{ queue.Reserved }

func (j keptFailure) Fail(ctx context.Context, _ error) (bool, error) { return j.Delete(ctx) }

var withBackendKeepingFailures = laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
	options.QueueConnections = map[string]queue.Connection{
		"backend": {Driver: queuego.Track("backend", backendKeepsFailures{}), Queue: "default"},
	}
})

func TestAFailureTheBackendKeptIsListedReadOnly(t *testing.T) {
	client := newAPIApp(t, queuego.New(), withBackendKeepingFailures)
	stored := dispatch(t, client, queuego.AlwaysFails{})
	work(client)
	kept, err := queue.OnConnection("backend").Dispatch(client.Context(), queuego.AlwaysFails{})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work backend --stop-when-empty").AssertSuccessful()
	client.AssertDatabaseCount("failed_jobs", 1)

	client.GetJSON("/queue-go/api/failed").AssertOK().
		AssertJSONPath("retryable", true).
		AssertJSONPath("retryable_total", 1).
		AssertJSONPath("total", 2).
		AssertJSONPath("data.0.id", string(stored)).
		AssertJSONPath("data.0.retryable", true).
		AssertJSONPath("data.1.id", string(kept)).
		AssertJSONPath("data.1.connection", "backend").
		AssertJSONPath("data.1.attempts", 1).
		AssertJSONPath("data.1.error", "the job always fails").
		AssertJSONPath("data.1.retryable", false)

	client.PostJSON("/queue-go/api/failed/"+string(kept)+"/retry", nil).AssertNotFound()
	client.DeleteJSON("/queue-go/api/failed/" + string(kept)).AssertNotFound()
	client.PostJSON("/queue-go/api/failed/retry", nil).AssertOK().AssertExactJSON(map[string]any{"retried": 1, "failed": 0})
	client.GetJSON("/queue-go/api/failed").AssertOK().
		AssertJSONPath("total", 1).
		AssertJSONPath("retryable_total", 0).
		AssertJSONPath("data.0.id", string(kept))
}

func assertNoFailedJobsListed(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	client.GetJSON("/queue-go/api/failed").AssertOK().
		AssertJSONPath("total", 0).
		AssertJSONPath("retryable_total", 0).
		AssertJSONCount("data", 0)
}

func TestADeletedFailedJobIsNoLongerListed(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatch(t, client, queuego.AlwaysFails{})
	work(client)

	client.DeleteJSON("/queue-go/api/failed/" + string(id)).AssertNoContent()

	assertNoFailedJobsListed(t, client)
	trackedJob(t, client, id)
}

func TestAFailedJobForgottenByTheApplicationIsNoLongerListed(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	forgotten := dispatch(t, client, queuego.AlwaysFails{})
	flushed := dispatch(t, client, queuego.AlwaysFails{})
	work(client)

	failed := queue.From(client.Context()).Failed()
	if ok, err := failed.Forget(client.Context(), forgotten); err != nil || !ok {
		t.Fatalf("Forget returned %t, %v", ok, err)
	}
	client.Command("queue:flush").AssertSuccessful()
	client.AssertDatabaseCount("failed_jobs", 0)

	assertNoFailedJobsListed(t, client)
	trackedJob(t, client, flushed)
}

var production = laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com"})

func TestAccess(t *testing.T) {

	newAPIApp(t, queuego.New(), production).GetJSON("/queue-go/api/queues").AssertForbidden()

	allow := queuego.New(func(cfg *queuego.Config) { cfg.Authorize = func(*web.Request) bool { return true } })
	newAPIApp(t, allow, production).GetJSON("/queue-go/api/queues").AssertOK()

	deny := queuego.New(func(cfg *queuego.Config) { cfg.Authorize = func(*web.Request) bool { return false } })
	denied := newAPIApp(t, deny)
	denied.GetJSON("/queue-go/api/queues").AssertForbidden()
	denied.PostJSON("/queue-go/api/failed/retry", nil).AssertForbidden()
}

func TestAccessOnlyGuardsThePackagesRoutes(t *testing.T) {
	client := newAPIApp(t, queuego.New(), production,
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.Routes.Web = func(route *routing.Router, _ *config.Config) {
				route.Get("/host", func(*web.Request) *web.Response { return web.Text("host") })
			}
		}))

	client.Get("/host").AssertOK()
	client.GetJSON("/queue-go/api/queues").AssertForbidden()
}

func TestWritesKeepCSRFProtection(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/queue-go/api/failed/retry", url.Values{}).AssertForbidden()
}

func TestAnUnusedConnectionIsNotListed(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	client.GetJSON("/queue-go/api/queues").AssertOK().
		AssertJSONCount("queues", 1).
		AssertJSONPath("queues.0.connection", "database").
		AssertJSONPath("queues.0.queue", "default")
}

func TestAnUnreachableBackendFallsBackToTableCounts(t *testing.T) {
	// The Redis client reports its failed dials on a logger of its own.
	var logs redisLogs
	goredis.SetLogger(&logs)
	t.Cleanup(func() {
		goredis.SetLogger(logging.NewBlacklistLogger([]string{"push: pre-command drain failed, retiring conn: EOF"}))
	})

	client := newAPIApp(t, queuego.New(), laraveltest.Env(map[string]string{"REDIS_URL": "redis://127.0.0.1:1"}))
	now := time.Now()
	err := db.Table("queue_go_jobs").Insert(client.Context(), db.Values{
		"id": "redis-1", "name": "app.Job", "connection": "redis", "queue": "default", "status": "pending",
		"data": "null", "batch_id": "", "dispatched_at": now, "attempts": 0, "error": "", "updated_at": now,
	})
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	client.GetJSON("/queue-go/api/queues").AssertOK().
		AssertJSONCount("queues", 2).
		AssertJSONPath("queues.1.connection", "redis").
		AssertJSONPath("queues.1.pending", 1)
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the queues took %s to answer, want less than 3s", took)
	}
	if !strings.Contains(logs.String(), "failed to dial") {
		t.Errorf("the Redis client didn't report the failed dial: %q", logs.String())
	}
}

type redisLogs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *redisLogs) Printf(_ context.Context, format string, v ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(&l.buf, format, v...)
}

func (l *redisLogs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.String()
}
