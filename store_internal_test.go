package queuego

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
)

func newStoreClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := newAppRecordingTo(t, nil, nil)
	client.FreezeSecond()

	return client
}

func newStoreContext(t *testing.T) context.Context {
	t.Helper()

	return newStoreClient(t).Context()
}

func payloadFor(id string) []byte {
	return []byte(`{"version":1,"id":"` + id + `","job":"app/jobs.Send","data":{"A":1},"dispatched_at":1797638400,"batch":"b1"}`)
}

func mustFind(t *testing.T, ctx context.Context, id string) (Job, []Attempt) {
	t.Helper()
	job, attempts, found, err := store{}.findJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("job %s isn't stored", id)
	}

	return job, attempts
}

func push(t *testing.T, ctx context.Context, id string, delay time.Duration) {
	t.Helper()
	if err := (store{}).recordPush(ctx, "database", "default", payloadFor(id), delay); err != nil {
		t.Fatal(err)
	}
}

func assertStatus(t *testing.T, job Job, want Status) {
	t.Helper()
	if job.Status != want {
		t.Fatalf("status is %q, want %q", job.Status, want)
	}
}

func TestAPushedJobIsPending(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)

	job, attempts := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusPending)
	if job.Name != "app/jobs.Send" || job.Connection != "database" || job.Queue != "default" || job.BatchID != "b1" || string(job.Data) != `{"A":1}` {
		t.Fatalf("stored %+v", job)
	}
	if !job.DispatchedAt.Equal(time.Unix(1797638400, 0)) {
		t.Fatalf("dispatched at %v", job.DispatchedAt)
	}
	if job.AvailableAt != nil || job.ReservedAt != nil || job.FinishedAt != nil || job.Attempts != 0 || len(attempts) != 0 {
		t.Fatalf("a new job has no times, attempts or error: %+v", job)
	}
	if !job.UpdatedAt.Equal(date.Now(ctx)) {
		t.Fatalf("updated at %v, want %v", job.UpdatedAt, date.Now(ctx))
	}
}

func TestADelayedPushIsDelayedUntilItsTime(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 10*time.Minute)

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusDelayed)
	if job.AvailableAt == nil || !job.AvailableAt.Equal(date.Now(ctx).Add(10*time.Minute)) {
		t.Fatalf("available at %v", job.AvailableAt)
	}
}

func TestAReservedJobIsRunningWithItsAttemptCount(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	push(t, ctx, "01a", 0)
	if err := (store{}).recordReserve(ctx, "database", "default", payloadFor("01a"), 2); err != nil {
		t.Fatal(err)
	}

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusRunning)
	if job.Attempts != 2 || job.ReservedAt == nil || !job.ReservedAt.Equal(date.Now(ctx)) {
		t.Fatalf("stored %+v", job)
	}

	first := *job.ReservedAt
	client.Travel(time.Minute)
	if err := (store{}).recordReserve(ctx, "database", "default", payloadFor("01a"), 3); err != nil {
		t.Fatal(err)
	}
	job, _ = mustFind(t, ctx, "01a")
	if job.Attempts != 3 || !job.ReservedAt.Equal(first) {
		t.Fatalf("a second reservation keeps the first reserved_at: %+v", job)
	}
}

func TestAReservationOfAnUnseenJobInsertsIt(t *testing.T) {
	ctx := newStoreContext(t)
	if err := (store{}).recordReserve(ctx, "database", "default", payloadFor("01a"), 1); err != nil {
		t.Fatal(err)
	}

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusRunning)
	if job.Name != "app/jobs.Send" || job.Queue != "default" {
		t.Fatalf("stored %+v", job)
	}
}

func TestAReleasedJobGoesBackToPending(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	s := store{}
	if err := s.recordReserve(ctx, "database", "default", payloadFor("01a"), 1); err != nil {
		t.Fatal(err)
	}
	if err := s.recordRelease(ctx, payloadFor("01a"), 0); err != nil {
		t.Fatal(err)
	}
	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusPending)

	if err := s.recordRelease(ctx, payloadFor("01a"), time.Minute); err != nil {
		t.Fatal(err)
	}
	job, _ = mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusDelayed)
	if job.AvailableAt == nil || !job.AvailableAt.Equal(date.Now(ctx).Add(time.Minute)) {
		t.Fatalf("available at %v", job.AvailableAt)
	}
}

func TestASettledJobIsCompleted(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	if err := (store{}).recordSettled(ctx, payloadFor("01a")); err != nil {
		t.Fatal(err)
	}

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusCompleted)
	if job.FinishedAt == nil || !job.FinishedAt.Equal(date.Now(ctx)) {
		t.Fatalf("finished at %v", job.FinishedAt)
	}
}

func failedEvent(id string) queue.JobFailed {
	return queue.JobFailed{Job: queue.JobInfo{ID: queue.JobID(id)}, Err: errors.New("boom")}
}

func TestAFailedJobStaysFailedWhenSettledAfterwards(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	s := store{}
	if err := s.recordFailed(ctx, failedEvent("01a")); err != nil {
		t.Fatal(err)
	}
	if err := s.recordSettled(ctx, payloadFor("01a")); err != nil {
		t.Fatal(err)
	}

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusFailed)
	if job.Error != "boom" || job.FinishedAt == nil {
		t.Fatalf("stored %+v", job)
	}
}

func TestAFailedJobStaysFailedWhenSettledFirst(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	s := store{}
	if err := s.recordSettled(ctx, payloadFor("01a")); err != nil {
		t.Fatal(err)
	}
	if err := s.recordFailed(ctx, failedEvent("01a")); err != nil {
		t.Fatal(err)
	}

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusFailed)
}

func TestProcessedRecordsAnAttempt(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	err := store{}.recordProcessed(ctx, queue.JobProcessed{
		Job:      queue.JobInfo{ID: "01a", Attempt: 1},
		Outcome:  queue.Retrying,
		Duration: 250 * time.Millisecond,
		Err:      errors.New("boom"),
	})
	if err != nil {
		t.Fatal(err)
	}

	job, attempts := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusPending)
	if len(attempts) != 1 {
		t.Fatalf("got %d attempts", len(attempts))
	}
	a := attempts[0]
	if a.JobID != "01a" || a.Number != 1 || a.Duration != 250*time.Millisecond || a.Outcome != "retrying" || a.Error != "boom" {
		t.Fatalf("stored %+v", a)
	}
	if !a.StartedAt.Equal(date.Now(ctx).Add(-250 * time.Millisecond)) {
		t.Fatalf("started at %v", a.StartedAt)
	}
}

func TestProcessedOutcomesSetTheJobStatus(t *testing.T) {
	for outcome, want := range map[queue.Outcome]Status{
		queue.Succeeded:     StatusCompleted,
		queue.Deleted:       StatusCompleted,
		queue.Debounced:     StatusCompleted,
		queue.MissingModels: StatusCompleted,
		queue.Failed:        StatusFailed,
		queue.Released:      StatusPending,
	} {
		t.Run(outcome.String(), func(t *testing.T) {
			ctx := newStoreContext(t)
			push(t, ctx, "01a", 0)
			err := store{}.recordProcessed(ctx, queue.JobProcessed{
				Job:     queue.JobInfo{ID: "01a", Attempt: 1},
				Outcome: outcome,
				Err:     errors.New("boom"),
			})
			if err != nil {
				t.Fatal(err)
			}
			job, _ := mustFind(t, ctx, "01a")
			assertStatus(t, job, want)
			if want == StatusFailed && job.Error != "boom" {
				t.Fatalf("error is %q", job.Error)
			}
		})
	}
}

func TestACompletedOutcomeDoesNotUndoAFailure(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	s := store{}
	if err := s.recordFailed(ctx, failedEvent("01a")); err != nil {
		t.Fatal(err)
	}
	if err := s.recordProcessed(ctx, queue.JobProcessed{Job: queue.JobInfo{ID: "01a", Attempt: 1}, Outcome: queue.Deleted}); err != nil {
		t.Fatal(err)
	}
	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusFailed)
}

func TestPushingAFailedJobAgainResetsIt(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	s := store{}
	if err := s.recordReserve(ctx, "database", "default", payloadFor("01a"), 3); err != nil {
		t.Fatal(err)
	}
	if err := s.recordFailed(ctx, failedEvent("01a")); err != nil {
		t.Fatal(err)
	}
	push(t, ctx, "01a", 0)

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusPending)
	if job.Attempts != 0 || job.Error != "" || job.FinishedAt != nil || job.ReservedAt != nil {
		t.Fatalf("stored %+v", job)
	}
}

func TestClearingRemovesOnlyWaitingJobs(t *testing.T) {
	ctx := newStoreContext(t)
	s := store{}
	push(t, ctx, "pending", 0)
	push(t, ctx, "delayed", time.Minute)
	push(t, ctx, "running", 0)
	push(t, ctx, "done", 0)
	if err := s.recordReserve(ctx, "database", "default", payloadFor("running"), 1); err != nil {
		t.Fatal(err)
	}
	if err := s.recordSettled(ctx, payloadFor("done")); err != nil {
		t.Fatal(err)
	}
	if err := s.recordPush(ctx, "database", "other", payloadFor("elsewhere"), 0); err != nil {
		t.Fatal(err)
	}

	if err := s.recordClear(ctx, "database", "default"); err != nil {
		t.Fatal(err)
	}

	ids, err := db.Table("queue_go_jobs").OrderBy("id").Pluck[string](db.Outside(ctx), "id")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[0] != "done" || ids[1] != "elsewhere" || ids[2] != "running" {
		t.Fatalf("left %v", ids)
	}
}

func TestAnUnparseablePayloadWritesNothing(t *testing.T) {
	ctx := newStoreContext(t)
	s := store{}
	if err := s.recordPush(ctx, "database", "default", []byte("a"), 0); err != nil {
		t.Fatal(err)
	}
	if err := s.recordReserve(ctx, "database", "default", []byte("a"), 1); err != nil {
		t.Fatal(err)
	}
	if err := s.recordRelease(ctx, []byte("a"), 0); err != nil {
		t.Fatal(err)
	}
	if err := s.recordSettled(ctx, []byte("a")); err != nil {
		t.Fatal(err)
	}

	n, err := db.Table("queue_go_jobs").Count(ctx)
	if err != nil || n != 0 {
		t.Fatalf("count %d, err %v", n, err)
	}
}

func TestTrackingFromAnotherDatabasesContextWritesToTheDefaultOne(t *testing.T) {
	client := newAppRecordingTo(t, nil, withReporting)
	ctx := client.Context()

	if err := (store{}).recordPush(db.Connection(ctx, "reporting"), "database", "default", payloadFor("01a"), 0); err != nil {
		t.Fatal(err)
	}
	mustFind(t, ctx, "01a")
	if _, _, found, err := (store{}).findJob(db.Connection(ctx, "reporting"), "01a"); err != nil || !found {
		t.Fatalf("a read from the reporting context found %t, %v; want the default database's job", found, err)
	}

	id, err := queue.Dispatch(db.Connection(ctx, "reporting"), Succeeds{})
	if err != nil {
		t.Fatal(err)
	}
	mustFind(t, ctx, string(id))
}

func reserve(t *testing.T, ctx context.Context, id string, attempts int) {
	t.Helper()
	if err := (store{}).recordReserve(ctx, "database", "default", payloadFor(id), attempts); err != nil {
		t.Fatal(err)
	}
}

func settle(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	if err := (store{}).recordSettled(ctx, payloadFor(id)); err != nil {
		t.Fatal(err)
	}
}

func failFor(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	if err := (store{}).recordFailed(ctx, failedEvent(id)); err != nil {
		t.Fatal(err)
	}
}

func TestAPushRecordedAfterTheReservationKeepsTheJobRunning(t *testing.T) {
	ctx := newStoreContext(t)
	reserve(t, ctx, "01a", 1)
	push(t, ctx, "01a", 0)

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusRunning)
	if job.Attempts != 1 || job.ReservedAt == nil {
		t.Fatalf("a late push reset the running job: %+v", job)
	}
}

func TestAPushRecordedAfterTheJobFinishedKeepsItCompleted(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	reserve(t, ctx, "01a", 1)
	settle(t, ctx, "01a")
	push(t, ctx, "01a", 0)

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusCompleted)
	if job.FinishedAt == nil || job.Attempts != 1 {
		t.Fatalf("a late push reset the completed job: %+v", job)
	}
}

func TestAReleaseRecordedAfterTheJobFinishedKeepsItFinished(t *testing.T) {
	for _, finish := range []struct {
		name string
		want Status
		fn   func(t *testing.T, ctx context.Context, id string)
	}{
		{"completed", StatusCompleted, settle},
		{"failed", StatusFailed, failFor},
	} {
		t.Run(finish.name, func(t *testing.T) {
			ctx := newStoreContext(t)
			push(t, ctx, "01a", 0)
			reserve(t, ctx, "01a", 1)
			finish.fn(t, ctx, "01a")
			if err := (store{}).recordRelease(ctx, payloadFor("01a"), 0); err != nil {
				t.Fatal(err)
			}

			job, _ := mustFind(t, ctx, "01a")
			assertStatus(t, job, finish.want)
		})
	}
}

func TestAReservationRecordedAfterTheJobFinishedKeepsItFinished(t *testing.T) {
	for _, finish := range []struct {
		name string
		want Status
		fn   func(t *testing.T, ctx context.Context, id string)
	}{
		{"completed", StatusCompleted, settle},
		{"failed", StatusFailed, failFor},
	} {
		t.Run(finish.name, func(t *testing.T) {
			ctx := newStoreContext(t)
			push(t, ctx, "01a", 0)
			reserve(t, ctx, "01a", 1)
			finish.fn(t, ctx, "01a")
			reserve(t, ctx, "01a", 2)

			job, _ := mustFind(t, ctx, "01a")
			assertStatus(t, job, finish.want)
			if job.Attempts != 1 {
				t.Fatalf("a late reservation changed the finished job: %+v", job)
			}
		})
	}
}

func countAttempts(t *testing.T, ctx context.Context) int {
	t.Helper()
	n, err := db.Table(attemptsTable).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func TestAnAttemptOfAnUntrackedJobIsNotRecorded(t *testing.T) {
	ctx := newStoreContext(t)
	err := store{}.recordProcessed(ctx, queue.JobProcessed{Job: queue.JobInfo{ID: "untracked", Attempt: 1}, Outcome: queue.Succeeded})
	if err != nil {
		t.Fatal(err)
	}

	if n := countAttempts(t, ctx); n != 0 {
		t.Fatalf("there are %d attempts, want none for a job that isn't tracked", n)
	}
}

func TestClearingDeletesTheAttemptsOfTheClearedJobs(t *testing.T) {
	ctx := newStoreContext(t)
	s := store{}
	push(t, ctx, "cleared", 0)
	push(t, ctx, "kept", 0)
	reserve(t, ctx, "kept", 1)
	for _, id := range []string{"cleared", "kept"} {
		err := s.recordProcessed(ctx, queue.JobProcessed{Job: queue.JobInfo{ID: queue.JobID(id), Attempt: 1}, Outcome: queue.Retrying})
		if err != nil {
			t.Fatal(err)
		}
	}

	if err := s.recordClear(ctx, "database", "default"); err != nil {
		t.Fatal(err)
	}

	ids, err := db.Table(attemptsTable).Pluck[string](ctx, "job_id")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "kept" {
		t.Fatalf("the attempts left belong to %v, want only kept's", ids)
	}
}

func TestABulkPushRecordsEveryJobInOneGo(t *testing.T) {
	ctx := newStoreContext(t)
	reserve(t, ctx, "running", 1)
	payloads := [][]byte{payloadFor("running"), []byte("unreadable")}
	for i := range 1001 {
		payloads = append(payloads, payloadFor(fmt.Sprintf("bulk-%04d", i)))
	}

	if err := (store{}).recordPushBulk(ctx, "database", "default", payloads); err != nil {
		t.Fatal(err)
	}

	n, err := db.Table(jobsTable).WhereEq("status", string(StatusPending)).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1001 {
		t.Fatalf("%d jobs are pending, want 1001", n)
	}
	job, _ := mustFind(t, ctx, "bulk-1000")
	if job.Name != "app/jobs.Send" || job.Connection != "database" || job.Queue != "default" {
		t.Fatalf("stored %+v", job)
	}
	running, _ := mustFind(t, ctx, "running")
	assertStatus(t, running, StatusRunning)
}

func TestTheCompletedListIsOrderedByLastChange(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	push(t, ctx, "first", 0)
	push(t, ctx, "second", 0)
	settle(t, ctx, "first")
	client.Travel(time.Minute)
	settle(t, ctx, "second")
	if _, err := db.Table(jobsTable).WhereEq("id", "second").Update(ctx, db.Values{"finished_at": nil}); err != nil {
		t.Fatal(err)
	}

	jobs, total, err := store{}.listJobs(ctx, []Status{StatusCompleted}, 1, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(jobs) != 2 || jobs[0].ID != "second" || jobs[1].ID != "first" {
		t.Fatalf("the completed list is %+v, want second then first", jobs)
	}
}

func TestAFailureTheBackendKeptIsFlaggedUntilTheJobIsRetried(t *testing.T) {
	ctx := newStoreContext(t)
	s := store{}
	push(t, ctx, "01a", 0)
	reserve(t, ctx, "01a", 1)
	if err := s.recordBackendFailure(ctx, payloadFor("01a")); err != nil {
		t.Fatal(err)
	}
	failFor(t, ctx, "01a")

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusFailed)
	if !job.BackendFailed {
		t.Fatalf("the job isn't flagged as kept by its backend: %+v", job)
	}

	push(t, ctx, "01a", 0)
	job, _ = mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusPending)
	if job.BackendFailed {
		t.Fatalf("the retried job is still flagged as kept by its backend: %+v", job)
	}
}

func TestAFailureTheBackendKeptBeforeTheEventIsCompletedThenFailed(t *testing.T) {
	ctx := newStoreContext(t)
	push(t, ctx, "01a", 0)
	if err := (store{}).recordBackendFailure(ctx, payloadFor("01a")); err != nil {
		t.Fatal(err)
	}

	job, _ := mustFind(t, ctx, "01a")
	assertStatus(t, job, StatusCompleted)
	if !job.BackendFailed || job.FinishedAt == nil {
		t.Fatalf("stored %+v", job)
	}
}

func insertBatched(t *testing.T, ctx context.Context, id, batch string, dispatched time.Time) {
	t.Helper()
	row := newRow(jobPayload{ID: id, Name: "app/jobs.Send", BatchID: batch, DispatchedAt: dispatched}, "database", "default", date.Now(ctx))
	if err := db.Table(jobsTable).Insert(ctx, row); err != nil {
		t.Fatal(err)
	}
}

func TestBatchIDsNewestFirst(t *testing.T) {
	ctx := newStoreContext(t)
	ten := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	insertBatched(t, ctx, "a1", "a", ten)
	insertBatched(t, ctx, "a2", "a", ten.Add(5*time.Minute))
	insertBatched(t, ctx, "b1", "b", ten.Add(2*time.Minute))
	insertBatched(t, ctx, "u1", "", ten.Add(time.Hour))

	ids, total, err := store{}.batchIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(ids) != 2 || ids[0] != "b" || ids[1] != "a" {
		t.Fatalf("batch ids are %v, total %d, want [b a], 2", ids, total)
	}
}

func TestBatchIDsTieBreak(t *testing.T) {
	ctx := newStoreContext(t)
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	for _, b := range []string{"a", "b", "c"} {
		insertBatched(t, ctx, "job-"+b, b, at)
	}

	ids, _, err := store{}.batchIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ids) != "[c b a]" {
		t.Fatalf("batch ids are %v, want [c b a]", ids)
	}
}

func TestBatchIDsPaging(t *testing.T) {
	ctx := newStoreContext(t)
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	for i := range 51 {
		insertBatched(t, ctx, fmt.Sprintf("job-%02d", i), fmt.Sprintf("batch-%02d", i), at.Add(time.Duration(i)*time.Second))
	}

	for page, want := range map[int]int{1: 50, 2: 1, 3: 0} {
		ids, total, err := store{}.batchIDs(ctx, page)
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) != want || total != 51 {
			t.Fatalf("page %d has %d ids, total %d, want %d, 51", page, len(ids), total, want)
		}
	}
}

func TestBatchJobs(t *testing.T) {
	ctx := newStoreContext(t)
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	insertBatched(t, ctx, "old", "a", at)
	insertBatched(t, ctx, "new", "a", at.Add(time.Minute))
	insertBatched(t, ctx, "other", "b", at)

	jobs, total, err := store{}.batchJobs(ctx, "a", 1)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(jobs) != 2 || jobs[0].ID != "new" || jobs[1].ID != "old" {
		t.Fatalf("batch jobs are %+v, total %d, want new then old, 2", jobs, total)
	}

	jobs, total, err = store{}.batchJobs(ctx, "zzz", 1)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(jobs) != 0 {
		t.Fatalf("an unknown batch has %d jobs, total %d", len(jobs), total)
	}
}

func TestALatePushStillStoresItsTags(t *testing.T) {
	for _, settle := range []bool{false, true} {
		ctx := newStoreContext(t)
		s := store{tags: func(Job) []string { return []string{"late"} }}
		if err := s.recordReserve(ctx, "database", "default", payloadFor("01a"), 1); err != nil {
			t.Fatal(err)
		}
		want := StatusRunning
		if settle {
			want = StatusCompleted
			if err := s.recordSettled(ctx, payloadFor("01a")); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.recordPush(ctx, "database", "default", payloadFor("01a"), 0); err != nil {
			t.Fatal(err)
		}

		job, _ := mustFind(t, ctx, "01a")
		assertStatus(t, job, want)
		if !slices.Equal(job.Tags, []string{"late"}) {
			t.Fatalf("settled=%v: tags are %q, want [late]", settle, job.Tags)
		}
	}
}
