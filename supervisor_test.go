package queuego_test

import (
	"log/slog"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/khalidmaquilang/queue-go"
)

func newSupervisorApp(t *testing.T, supervisors ...queuego.Supervisor) *laraveltest.Client {
	t.Helper()
	options := queuego.AppOptions(queuego.New(func(cfg *queuego.Config) { cfg.Supervisors = supervisors }))
	options.Logger = slog.New(web.LogHandler(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError})))

	return laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	)
}

func dispatchOn(t *testing.T, client *laraveltest.Client, queueName string, job any) queue.JobID {
	t.Helper()
	id, err := queue.OnQueue(queueName).Dispatch(client.Context(), job)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

func assertStatus(t *testing.T, client *laraveltest.Client, id queue.JobID, want queuego.Status) queuego.Job {
	t.Helper()
	job, _ := trackedJob(t, client, id)
	if job.Status != want {
		t.Fatalf("job %s is %s, want %s", id, job.Status, want)
	}

	return job
}

func TestQueueGoRunsAJobToCompletion(t *testing.T) {
	client := newSupervisorApp(t)
	id := dispatchOn(t, client, "default", queuego.Succeeds{})

	client.Command("queue-go --stop-when-empty").AssertSuccessful().
		AssertErrorOutputContains("Running as ").AssertErrorOutputContains("default on database: default, balance off, max jobs 1")

	if job := assertStatus(t, client, id, queuego.StatusCompleted); job.Attempts != 1 {
		t.Fatalf("the job took %d attempts, want 1", job.Attempts)
	}
}

func TestQueueGoRetriesAndFails(t *testing.T) {
	client := newSupervisorApp(t)
	once := dispatchOn(t, client, "default", queuego.FailsOnce{})
	always := dispatchOn(t, client, "default", queuego.AlwaysFails{})

	client.Command("queue-go --stop-when-empty").AssertSuccessful()

	if job := assertStatus(t, client, once, queuego.StatusCompleted); job.Attempts != 2 {
		t.Fatalf("FailsOnce took %d attempts, want 2", job.Attempts)
	}
	assertStatus(t, client, always, queuego.StatusFailed)
}

func TestOffModeTakesTheEarlierQueueFirst(t *testing.T) {
	client := newSupervisorApp(t, queuego.Supervisor{Name: "default", Queues: []string{"high", "default"}})
	low := dispatchOn(t, client, "default", queuego.Succeeds{})
	high := dispatchOn(t, client, "high", queuego.Succeeds{})

	client.Command("queue-go --stop-when-empty").AssertSuccessful()

	_, lowAttempts := trackedJob(t, client, low)
	_, highAttempts := trackedJob(t, client, high)
	if len(lowAttempts) != 1 || len(highAttempts) != 1 {
		t.Fatalf("the jobs ran %d and %d times, want once each", len(lowAttempts), len(highAttempts))
	}
	if highAttempts[0].StartedAt.After(lowAttempts[0].StartedAt) {
		t.Fatalf("the high job started at %v, after the default job at %v", highAttempts[0].StartedAt, lowAttempts[0].StartedAt)
	}
}

func TestAPausedSupervisorTakesNothing(t *testing.T) {
	client := newSupervisorApp(t)
	ctx := client.Context()
	id := dispatchOn(t, client, "default", queuego.Succeeds{})
	if err := queuego.From(ctx).Pause(ctx, ""); err != nil {
		t.Fatal(err)
	}

	client.Command("queue-go --stop-when-empty").AssertSuccessful()
	assertStatus(t, client, id, queuego.StatusPending)

	if err := queuego.From(ctx).Continue(ctx, ""); err != nil {
		t.Fatal(err)
	}
	client.Command("queue-go --stop-when-empty").AssertSuccessful()
	assertStatus(t, client, id, queuego.StatusCompleted)
}

func TestANamedPauseLeavesTheOthersWorking(t *testing.T) {
	client := newSupervisorApp(t,
		queuego.Supervisor{Name: "first", Queues: []string{"first"}},
		queuego.Supervisor{Name: "second", Queues: []string{"second"}},
	)
	ctx := client.Context()
	first := dispatchOn(t, client, "first", queuego.Succeeds{})
	second := dispatchOn(t, client, "second", queuego.Succeeds{})
	if err := queuego.From(ctx).Pause(ctx, "first"); err != nil {
		t.Fatal(err)
	}

	client.Command("queue-go --stop-when-empty").AssertSuccessful()

	assertStatus(t, client, first, queuego.StatusPending)
	assertStatus(t, client, second, queuego.StatusCompleted)
}

func TestQueueGoNeedsItsTables(t *testing.T) {
	client := newSupervisorApp(t)
	id := dispatchOn(t, client, "default", queuego.Succeeds{})
	if err := schema.DropIfExists(client.Context(), "queue_go_signals"); err != nil {
		t.Fatal(err)
	}

	client.Command("queue-go --stop-when-empty").AssertFailed().AssertErrorOutputContains("migrations")

	assertStatus(t, client, id, queuego.StatusPending)
}

func TestQueueGoRejectsAnUnknownConnection(t *testing.T) {
	client := newSupervisorApp(t, queuego.Supervisor{Name: "default", Connection: "nope"})

	client.Command("queue-go --stop-when-empty").AssertFailed().AssertErrorOutputContains("nope")
}

func TestQueueGoLeavesNoRowsBehind(t *testing.T) {
	client := newSupervisorApp(t)
	ctx := client.Context()
	dispatchOn(t, client, "default", queuego.Succeeds{})

	client.Command("queue-go --stop-when-empty").AssertSuccessful()

	o, err := queuego.From(ctx).Supervisors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if o.State != queuego.StateInactive || len(o.Supervisors) != 0 {
		t.Fatalf("after a run the state is %s with %d rows, want inactive with none", o.State, len(o.Supervisors))
	}
}

func TestQueueGoTreatsEmptyQueuesAsTheDefaultQueue(t *testing.T) {
	for _, balance := range []queuego.Balance{queuego.BalanceOff, queuego.BalanceSimple} {
		t.Run(string(balance), func(t *testing.T) {
			client := newSupervisorApp(t, queuego.Supervisor{Name: "default", Queues: []string{}, Balance: balance})
			id := dispatchOn(t, client, "default", queuego.Succeeds{})

			client.Command("queue-go --stop-when-empty").AssertSuccessful()

			assertStatus(t, client, id, queuego.StatusCompleted)
		})
	}
}
