package queuego

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/web"
)

type recordedCall struct {
	name, connection, queue string
}

type fakeRecorder struct {
	mu    sync.Mutex
	calls []recordedCall
}

func (f *fakeRecorder) record(call recordedCall) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)

	return nil
}

func (f *fakeRecorder) recordPush(_ context.Context, connection, queue string, _ []byte, _ time.Duration) error {
	return f.record(recordedCall{"push", connection, queue})
}

func (f *fakeRecorder) recordPushBulk(_ context.Context, connection, queue string, _ [][]byte) error {
	return f.record(recordedCall{"pushBulk", connection, queue})
}

func (f *fakeRecorder) recordReserve(_ context.Context, connection, queue string, _ []byte, _ int) error {
	return f.record(recordedCall{"reserve", connection, queue})
}

func (f *fakeRecorder) recordRelease(context.Context, []byte, time.Duration) error {
	return f.record(recordedCall{name: "release"})
}

func (f *fakeRecorder) recordSettled(context.Context, []byte) error {
	return f.record(recordedCall{name: "settled"})
}

func (f *fakeRecorder) recordBackendFailure(context.Context, []byte) error {
	return f.record(recordedCall{name: "backendFailure"})
}

func (f *fakeRecorder) recordClear(_ context.Context, connection, queue string) error {
	return f.record(recordedCall{"clear", connection, queue})
}

func (f *fakeRecorder) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, len(f.calls))
	for i, call := range f.calls {
		names[i] = call.name
	}

	return names
}

func (f *fakeRecorder) last() recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[len(f.calls)-1]
}

func newTrackedApp(t *testing.T) (*laraveltest.Client, *fakeRecorder) {
	t.Helper()
	fake := &fakeRecorder{}

	return newAppRecordingTo(t, fake, nil), fake
}

func newAppRecordingTo(t *testing.T, rec recorder, configure func(cfg *config.Config, env *config.Env), with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	pkg := New()
	pkg.rec = rec
	options := AppOptions(pkg)
	options.Configure = configure
	// The worker logs a retried job as a warning, which isn't news here. A
	// logger of our own is how to raise the level: the one laraveltest
	// supplies ignores LOG_LEVEL.
	options.Logger = slog.New(web.LogHandler(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError})))

	return laraveltest.New(t, options, append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	}, with...)...)
}

func TestARedisJobRunsThroughTheWrapper(t *testing.T) {
	if os.Getenv("REDIS_URL") == "" {
		t.Skip("set REDIS_URL to run this test against a Redis server")
	}
	fake := &fakeRecorder{}
	client := newAppRecordingTo(t, fake, func(cfg *config.Config, _ *config.Env) {
		redis := cfg.Queue.Connections["redis"]
		redis.Queue = fmt.Sprintf("queuego-test-%d", time.Now().UnixNano())
		cfg.Queue.Connections["redis"] = redis
	}, laraveltest.Queue("redis"))

	if _, err := queue.Dispatch(client.Context(), FailsOnce{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	assertCalls(t, fake, "push", "reserve", "release", "reserve", "settled")
}

func assertCalls(t *testing.T, fake *fakeRecorder, want ...string) {
	t.Helper()
	if got := fake.names(); !slices.Equal(got, want) {
		t.Fatalf("the recorder saw %v, want %v", got, want)
	}
}

func TestAJobRunsThroughTheWrapper(t *testing.T) {
	client, fake := newTrackedApp(t)

	if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	assertCalls(t, fake, "push", "reserve", "settled")
}

func TestARetriedJobIsReleasedThenSettled(t *testing.T) {
	client, fake := newTrackedApp(t)

	if _, err := queue.Dispatch(client.Context(), FailsOnce{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	assertCalls(t, fake, "push", "reserve", "release", "reserve", "settled")
}

func TestDispatchingInsideATransactionStillWorks(t *testing.T) {
	client, fake := newTrackedApp(t)

	err := db.Transaction(client.Context(), func(ctx context.Context) error {
		_, err := queue.Dispatch(ctx, Succeeds{})

		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	assertCalls(t, fake, "push", "reserve", "settled")
}

func TestClearingAQueueIsRecorded(t *testing.T) {
	client, fake := newTrackedApp(t)

	for range 2 {
		if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
			t.Fatal(err)
		}
	}
	client.Command("queue:clear database --force").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	if got, want := fake.last(), (recordedCall{"clear", "database", "default"}); got != want {
		t.Fatalf("the recorder's last call is %+v, want %+v", got, want)
	}
}

// SQLite can't write outside a transaction that is still open, so the
// driver is built inside one and used after it rolled back.
func TestADriverBuiltInsideATransactionOutlivesIt(t *testing.T) {
	client := newAppRecordingTo(t, noRecorder{}, nil)
	driver := &tracked{connection: "database", inner: databaseDriver("", "jobs"), rec: func(context.Context) recorder { return noRecorder{} }}

	err := db.Transaction(client.Context(), func(ctx context.Context) error {
		if _, err := driver.inner(ctx); err != nil {
			return err
		}

		return errRolledBack
	})
	if !errors.Is(err, errRolledBack) {
		t.Fatalf("the transaction returned %v, want it rolled back", err)
	}
	if err := driver.Push(client.Context(), "default", []byte("{}"), 0); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("jobs", 1)
}

var errRolledBack = errors.New("rolled back")

func TestAConnectionOnANamedDatabaseKeepsItsJobsThere(t *testing.T) {
	fake := &fakeRecorder{}
	client := newAppRecordingTo(t, fake, func(cfg *config.Config, _ *config.Env) {
		cfg.Database.Connections = map[string]config.Connection{"jobs": {URL: "sqlite::memory:"}}
		database := cfg.Queue.Connections["database"]
		database.Connection = "jobs"
		cfg.Queue.Connections["database"] = database
	})
	jobsDB := db.Connection(client.Context(), "jobs")
	if err := queue.CreateTables(jobsDB); err != nil {
		t.Fatal(err)
	}
	countJobs := func() int {
		t.Helper()
		n, err := db.Table("jobs").Count(jobsDB)
		if err != nil {
			t.Fatal(err)
		}

		return n
	}

	if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
		t.Fatal(err)
	}
	if n := countJobs(); n != 1 {
		t.Fatalf("the jobs database holds %d jobs, want 1", n)
	}
	client.AssertDatabaseCount("jobs", 0)

	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	if n := countJobs(); n != 0 {
		t.Fatalf("the jobs database holds %d jobs after the worker ran, want 0", n)
	}
	assertCalls(t, fake, "push", "reserve", "settled")
}

type failingRecorder struct{}

var errDown = errors.New("down")

func (failingRecorder) recordPush(context.Context, string, string, []byte, time.Duration) error {
	return errDown
}

func (failingRecorder) recordPushBulk(context.Context, string, string, [][]byte) error {
	return errDown
}

func (failingRecorder) recordReserve(context.Context, string, string, []byte, int) error {
	return errDown
}

func (failingRecorder) recordRelease(context.Context, []byte, time.Duration) error { return errDown }

func (failingRecorder) recordSettled(context.Context, []byte) error { return errDown }

func (failingRecorder) recordBackendFailure(context.Context, []byte) error { return errDown }

func (failingRecorder) recordClear(context.Context, string, string) error { return errDown }

type panickingRecorder struct{}

func (panickingRecorder) recordPush(context.Context, string, string, []byte, time.Duration) error {
	panic(errDown)
}

func (panickingRecorder) recordPushBulk(context.Context, string, string, [][]byte) error {
	panic(errDown)
}

func (panickingRecorder) recordReserve(context.Context, string, string, []byte, int) error {
	panic(errDown)
}

func (panickingRecorder) recordRelease(context.Context, []byte, time.Duration) error {
	panic(errDown)
}

func (panickingRecorder) recordSettled(context.Context, []byte) error { panic(errDown) }

func (panickingRecorder) recordBackendFailure(context.Context, []byte) error { panic(errDown) }

func (panickingRecorder) recordClear(context.Context, string, string) error { panic(errDown) }

func TestAFailingRecorderDoesNotFailTheQueue(t *testing.T) {
	assertTheQueueWorks(t, failingRecorder{})
}

func TestAPanickingRecorderDoesNotFailTheQueue(t *testing.T) {
	assertTheQueueWorks(t, panickingRecorder{})
}

func assertTheQueueWorks(t *testing.T, rec recorder) {
	t.Helper()
	logs := captureLogs(t)
	client := newAppRecordingTo(t, rec, nil)

	if _, err := queue.Dispatch(client.Context(), FailsOnce{}); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Bulk(client.Context(), Succeeds{}, Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	client.AssertDatabaseCount("jobs", 0)
	client.AssertDatabaseCount("failed_jobs", 0)

	if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:clear database --force").AssertSuccessful()
	client.AssertDatabaseCount("jobs", 0)

	for _, what := range []string{"push", "reservation", "release", "settlement", "clear"} {
		if !strings.Contains(logs.String(), "level=ERROR msg=\"queuego couldn't record a job's "+what+"\" error=") {
			t.Errorf("the logs don't report the failed %s:\n%s", what, logs)
		}
	}
}

// captureLogs sends the default logger, which queuego logs to and which an
// application under test leaves alone, to a buffer for the test's duration.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &logs
}

func TestADriverCallWithoutAnApplicationReturnsAnError(t *testing.T) {
	driver := &tracked{inner: databaseDriver("", "jobs")}

	if err := driver.Push(context.Background(), "default", []byte("a"), 0); err == nil {
		t.Fatal("Push without an application returned nil, want an error")
	}
	if err := driver.Push(context.Background(), "default", []byte("a"), 0); err == nil {
		t.Fatal("a second Push without an application returned nil, want an error")
	}
}

type stubJob struct{}

func (stubJob) Queue() string                                        { return "default" }
func (stubJob) Payload() []byte                                      { return []byte("{}") }
func (stubJob) Attempts() int                                        { return 1 }
func (stubJob) Renew(context.Context) (bool, error)                  { return true, nil }
func (stubJob) Delete(context.Context) (bool, error)                 { return true, nil }
func (stubJob) Release(context.Context, time.Duration) (bool, error) { return true, nil }

type failableStubJob struct{ stubJob }

func (failableStubJob) Fail(context.Context, error) (bool, error) { return true, nil }

type stubDriver struct{ job queue.Reserved }

func (stubDriver) Push(context.Context, string, []byte, time.Duration) error { return nil }

func (d stubDriver) Reserve(context.Context, []string) (queue.Reserved, error) { return d.job, nil }

func (stubDriver) Clear(context.Context, string) (int64, error) { return 0, nil }

func reserveThroughTheWrapper(t *testing.T, job queue.Reserved, rec recorder) queue.Reserved {
	t.Helper()
	driver := &tracked{
		connection: "stub",
		inner:      func(context.Context) (queue.Driver, error) { return stubDriver{job}, nil },
		rec:        func(context.Context) recorder { return rec },
	}
	reserved, err := driver.Reserve(t.Context(), []string{"default"})
	if err != nil {
		t.Fatal(err)
	}

	return reserved
}

func TestAReservedJobIsAFailerOnlyWhenTheDriversJobIs(t *testing.T) {
	if _, ok := reserveThroughTheWrapper(t, stubJob{}, noRecorder{}).(queue.Failer); ok {
		t.Error("the wrapped job is a queue.Failer, but the driver's job isn't")
	}

	fake := &fakeRecorder{}
	failer, ok := reserveThroughTheWrapper(t, failableStubJob{}, fake).(queue.Failer)
	if !ok {
		t.Fatal("the wrapped job isn't a queue.Failer, but the driver's job is")
	}
	if held, err := failer.Fail(t.Context(), errDown); !held || err != nil {
		t.Fatalf("Fail returned %t, %v, want true, nil", held, err)
	}
	assertCalls(t, fake, "reserve", "backendFailure")
}

// withReporting adds a second database, reporting, that has no jobs table.
func withReporting(cfg *config.Config, _ *config.Env) {
	cfg.Database.Connections = map[string]config.Connection{"reporting": {URL: "sqlite::memory:"}}
}

func TestAFirstDispatchOnAnotherDatabaseStillUsesTheDefaultOne(t *testing.T) {
	client := newAppRecordingTo(t, noRecorder{}, withReporting)

	if _, err := queue.Dispatch(db.Connection(client.Context(), "reporting"), Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("jobs", 1)

	if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("jobs", 2)

	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	client.AssertDatabaseCount("jobs", 0)
}

func TestABulkPushIsRecordedOnce(t *testing.T) {
	client, fake := newTrackedApp(t)

	if _, err := queue.Bulk(client.Context(), Succeeds{}, Succeeds{}, Succeeds{}); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("jobs", 3)
	assertCalls(t, fake, "pushBulk")
}

// hangingRecorder holds every call until its context ends, as a recorder on
// a database that stopped answering would.
type hangingRecorder struct{}

func hang(ctx context.Context) error {
	<-ctx.Done()

	return ctx.Err()
}

func (hangingRecorder) recordPush(ctx context.Context, _, _ string, _ []byte, _ time.Duration) error {
	return hang(ctx)
}

func (hangingRecorder) recordPushBulk(ctx context.Context, _, _ string, _ [][]byte) error {
	return hang(ctx)
}

func (hangingRecorder) recordReserve(ctx context.Context, _, _ string, _ []byte, _ int) error {
	return hang(ctx)
}

func (hangingRecorder) recordRelease(ctx context.Context, _ []byte, _ time.Duration) error {
	return hang(ctx)
}

func (hangingRecorder) recordSettled(ctx context.Context, _ []byte) error { return hang(ctx) }

func (hangingRecorder) recordBackendFailure(ctx context.Context, _ []byte) error { return hang(ctx) }

func (hangingRecorder) recordClear(ctx context.Context, _, _ string) error { return hang(ctx) }

func TestAHangingRecorderIsCutOff(t *testing.T) {
	logs := captureLogs(t)
	synctest.Test(t, func(t *testing.T) {
		reserved := func() queue.Reserved {
			start := time.Now()
			job := reserveThroughTheWrapper(t, failableStubJob{}, hangingRecorder{})
			if took := time.Since(start); took != recordTimeout {
				t.Fatalf("the reservation took %s, want %s", took, recordTimeout)
			}

			return job
		}

		start := time.Now()
		held, err := reserved().Delete(context.WithoutCancel(t.Context()))
		if !held || err != nil {
			t.Fatalf("Delete returned %t, %v, want true, nil", held, err)
		}
		if took := time.Since(start); took != 2*recordTimeout {
			t.Fatalf("the reservation and the deletion took %s, want %s", took, 2*recordTimeout)
		}

		start = time.Now()
		swallow(t.Context(), "attempt", hang)
		if took := time.Since(start); took != recordTimeout {
			t.Fatalf("a listener's write took %s, want %s", took, recordTimeout)
		}
	})

	if n := strings.Count(logs.String(), "error=\"context deadline exceeded\""); n != 3 {
		t.Errorf("the logs report %d writes that ran out of time, want 3:\n%s", n, logs)
	}
}

func TestWrapGivesExactlyTheInnerDriversOptionalInterfaces(t *testing.T) {
	for _, bulk := range []bool{false, true} {
		for _, sizes := range []bool{false, true} {
			for _, closes := range []bool{false, true} {
				t.Run(fmt.Sprintf("bulk %t, sizes %t, closer %t", bulk, sizes, closes), func(t *testing.T) {
					var closer io.Closer
					if closes {
						closer = io.NopCloser(nil)
					}
					wrapped := wrap(&tracked{}, bulk, sizes, closer)
					_, isBulk := wrapped.(queue.BulkPusher)
					_, isSizer := wrapped.(queue.Sizer)
					_, isCloser := wrapped.(io.Closer)
					if isBulk != bulk || isSizer != sizes || isCloser != closes {
						t.Fatalf("the wrapper is a BulkPusher %t, Sizer %t, io.Closer %t", isBulk, isSizer, isCloser)
					}
				})
			}
		}
	}
}

func TestThePruneIsScheduledHourly(t *testing.T) {
	client := newStoreClient(t)

	client.Command("schedule:list").AssertSuccessful().
		AssertOutputContains("queue-go-prune").
		AssertOutputContains("0 * * * *")
}
