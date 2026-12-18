package queuego_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/khalidmaquilang/queue-go"
)

// newWorkerApp is an application whose queue is the database one. Its logger
// shows errors only: the worker logs a retried job as a warning.
func newWorkerApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	options := queuego.AppOptions(queuego.New())
	options.Logger = slog.New(web.LogHandler(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError})))

	return laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	)
}

func trackedJob(t *testing.T, client *laraveltest.Client, id queue.JobID) (queuego.Job, []queuego.Attempt) {
	t.Helper()
	job, attempts, found, err := queuego.From(client.Context()).Job(client.Context(), string(id))
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("job %s isn't tracked", id)
	}

	return job, attempts
}

func TestASuccessfulJobIsTrackedToCompletion(t *testing.T) {
	client := newWorkerApp(t)

	id, err := queue.Dispatch(client.Context(), queuego.Succeeds{})
	if err != nil {
		t.Fatal(err)
	}
	if job, _ := trackedJob(t, client, id); job.Status != queuego.StatusPending {
		t.Fatalf("a dispatched job is %s, want pending", job.Status)
	}

	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	job, attempts := trackedJob(t, client, id)
	if job.Status != queuego.StatusCompleted || job.Attempts != 1 || job.FinishedAt == nil {
		t.Fatalf("the job is %s after %d attempts, finished at %v; want completed after 1, finished", job.Status, job.Attempts, job.FinishedAt)
	}
	if len(attempts) != 1 || attempts[0].Outcome != queue.Succeeded.String() {
		t.Fatalf("the attempts are %+v, want one that succeeded", attempts)
	}
}

func TestARetriedJobRecordsBothAttempts(t *testing.T) {
	client := newWorkerApp(t)

	id, err := queue.Dispatch(client.Context(), queuego.FailsOnce{})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	job, attempts := trackedJob(t, client, id)
	if job.Status != queuego.StatusCompleted || job.Attempts != 2 {
		t.Fatalf("the job is %s after %d attempts, want completed after 2", job.Status, job.Attempts)
	}
	if len(attempts) != 2 {
		t.Fatalf("the job has %d attempts, want 2", len(attempts))
	}
	if attempts[0].Outcome != queue.Retrying.String() || !strings.Contains(attempts[0].Error, "the first attempt fails") {
		t.Errorf("the first attempt is %+v, want a retry with the job's error", attempts[0])
	}
	if attempts[1].Outcome != queue.Succeeded.String() {
		t.Errorf("the second attempt is %+v, want it to succeed", attempts[1])
	}
}

func failedJob(t *testing.T, client *laraveltest.Client, id queue.JobID) queue.FailedJob {
	t.Helper()
	failed, found, err := queue.From(client.Context()).Failed().Find(client.Context(), id)
	if err != nil || !found {
		t.Fatalf("job %s isn't in the failed jobs: found %t, error %v", id, found, err)
	}

	return failed
}

func TestAPermanentlyFailedJobIsFailed(t *testing.T) {
	client := newWorkerApp(t)

	id, err := queue.Dispatch(client.Context(), queuego.AlwaysFails{})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	job, attempts := trackedJob(t, client, id)
	if job.Status != queuego.StatusFailed || !strings.Contains(job.Error, "the job always fails") || job.FinishedAt == nil {
		t.Fatalf("the job is %s with error %q, finished at %v; want failed with the job's error", job.Status, job.Error, job.FinishedAt)
	}
	if len(attempts) != 1 || attempts[0].Outcome != queue.Failed.String() {
		t.Fatalf("the attempts are %+v, want one that failed", attempts)
	}
}

func TestRetryingAFailedJobTracksItAgain(t *testing.T) {
	client := newWorkerApp(t)

	id, err := queue.Dispatch(client.Context(), queuego.AlwaysFails{})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	if err := queue.Retry(client.Context(), failedJob(t, client, id)); err != nil {
		t.Fatal(err)
	}

	job, _ := trackedJob(t, client, id)
	if job.Status != queuego.StatusPending || job.Attempts != 0 || job.Error != "" || job.FinishedAt != nil {
		t.Fatalf("the retried job is %s after %d attempts with error %q, finished at %v; want a fresh pending job", job.Status, job.Attempts, job.Error, job.FinishedAt)
	}
}

func TestADelayedJobIsDelayed(t *testing.T) {
	client := newWorkerApp(t)

	id, err := queue.Delay(10*time.Minute).Dispatch(client.Context(), queuego.Succeeds{})
	if err != nil {
		t.Fatal(err)
	}

	job, _ := trackedJob(t, client, id)
	if job.Status != queuego.StatusDelayed || job.AvailableAt == nil {
		t.Fatalf("the job is %s, available at %v; want delayed with a time", job.Status, job.AvailableAt)
	}
}

func TestTheQueueWorksWithoutTheTrackingTables(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	client := newWorkerApp(t)
	for _, table := range []string{"queue_go_attempts", "queue_go_jobs"} {
		if _, err := db.Exec(client.Context(), "drop table "+table); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := queue.Dispatch(client.Context(), queuego.Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()
	client.AssertDatabaseCount("jobs", 0)

	for _, what := range []string{"push", "reservation", "settlement", "attempt"} {
		if !strings.Contains(logs.String(), "queuego couldn't record a job's "+what) {
			t.Errorf("the logs don't report the failed %s:\n%s", what, &logs)
		}
	}
}
