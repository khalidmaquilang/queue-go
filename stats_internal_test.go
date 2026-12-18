package queuego

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
)

// seedJob stores a job of the status on database:default, dispatched and last
// changed at the times.
func seedJob(t *testing.T, ctx context.Context, id string, status Status, dispatched, updated time.Time) {
	t.Helper()
	row := newRow(jobPayload{ID: id, Name: "A", DispatchedAt: dispatched}, "database", "default", updated)
	row["status"] = string(status)
	if err := db.Table(jobsTable).Insert(ctx, row); err != nil {
		t.Fatal(err)
	}
}

func live(t *testing.T, ctx context.Context, now time.Time) liveStats {
	t.Helper()
	stats, err := store{}.liveStats(ctx, now, From(ctx).Config())
	if err != nil {
		t.Fatal(err)
	}

	return stats
}

func TestJobsPerMinuteAveragesTheLastFiveMinutes(t *testing.T) {
	ctx := newStoreContext(t)
	now := at(10, 20, 0)

	if got := live(t, ctx, now).JobsPerMinute; got != 0 {
		t.Fatalf("with no completed job, jobs per minute is %d, want 0", got)
	}

	for i := range 12 {
		seedJob(t, ctx, fmt.Sprintf("recent-%02d", i), StatusCompleted, at(10, 15, 0), at(10, 16, 0))
	}
	for i := range 3 {
		seedJob(t, ctx, fmt.Sprintf("older-%02d", i), StatusCompleted, at(10, 13, 0), at(10, 14, 0))
	}
	if got := live(t, ctx, now).JobsPerMinute; got != 2 {
		t.Fatalf("12 completed in 5 minutes give %d jobs per minute, want 2", got)
	}

	seedJob(t, ctx, "recent-12", StatusCompleted, at(10, 18, 0), at(10, 19, 0))
	if got := live(t, ctx, now).JobsPerMinute; got != 3 {
		t.Fatalf("13 completed in 5 minutes give %d jobs per minute, want 3", got)
	}
}

func TestRecentJobsCountEveryStatusInThePeriod(t *testing.T) {
	ctx := newStoreContext(t)
	now := at(11, 0, 0)
	dispatched := now.Add(-59 * time.Minute)
	seedJob(t, ctx, "pending", StatusPending, dispatched, dispatched)
	seedJob(t, ctx, "completed", StatusCompleted, dispatched, now)
	seedJob(t, ctx, "failed", StatusFailed, dispatched, now)
	seedJob(t, ctx, "older", StatusCompleted, now.Add(-61*time.Minute), now)

	stats := live(t, ctx, now)
	if stats.RecentJobs != 3 || stats.RecentPeriod != 60*time.Minute {
		t.Fatalf("recent jobs are %d in %s, want 3 in 1h0m0s", stats.RecentJobs, stats.RecentPeriod)
	}
}

func TestTheRecentPeriodShrinksWithKeepCompleted(t *testing.T) {
	ctx := newStoreContext(t)
	From(ctx).config.KeepCompleted = 20 * time.Minute
	now := at(11, 0, 0)
	seedJob(t, ctx, "inside", StatusCompleted, now.Add(-15*time.Minute), now)
	seedJob(t, ctx, "outside", StatusCompleted, now.Add(-25*time.Minute), now)

	stats := live(t, ctx, now)
	if stats.RecentJobs != 1 || stats.RecentPeriod != 20*time.Minute {
		t.Fatalf("recent jobs are %d in %s, want 1 in 20m0s", stats.RecentJobs, stats.RecentPeriod)
	}
}

func TestFailedJobsCountFailuresInTheirPeriod(t *testing.T) {
	ctx := newStoreContext(t)
	now := at(11, 0, 0)
	day := 24 * time.Hour
	seedJob(t, ctx, "counted", StatusFailed, now.Add(-6*day), now.Add(-6*day))
	seedJob(t, ctx, "too-old", StatusFailed, now.Add(-8*day), now.Add(-8*day))
	seedJob(t, ctx, "completed", StatusCompleted, now.Add(-time.Hour), now.Add(-time.Hour))

	stats := live(t, ctx, now)
	if stats.FailedJobs != 1 || stats.FailedPeriod != 7*day {
		t.Fatalf("failed jobs are %d in %s, want 1 in 168h0m0s", stats.FailedJobs, stats.FailedPeriod)
	}
}

func waits(t *testing.T, ctx context.Context, now time.Time) []queueWait {
	t.Helper()
	list, err := store{}.queueWaits(ctx, now)
	if err != nil {
		t.Fatal(err)
	}

	return list
}

func assertWaitingSince(t *testing.T, got []queueWait, want time.Time) {
	t.Helper()
	if len(got) != 1 || got[0].Connection != "database" || got[0].Queue != "default" || !got[0].Since.Equal(want) {
		t.Fatalf("the waits are %+v, want database:default since %v", got, want)
	}
}

func TestAPendingJobWaitsFromItsLastChange(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	client.TravelTo(at(10, 0, 0))
	push(t, ctx, "01a", 0)
	assertWaitingSince(t, waits(t, ctx, at(10, 0, 30)), at(10, 0, 0))

	client.TravelTo(at(10, 1, 0))
	reserve(t, ctx, "01a", 1)
	client.TravelTo(at(10, 10, 0))
	if err := (store{}).recordRelease(ctx, payloadFor("01a"), 0); err != nil {
		t.Fatal(err)
	}

	assertWaitingSince(t, waits(t, ctx, at(10, 20, 0)), at(10, 10, 0))
}

func TestADueDelayedJobIsWaitingFromItsAvailableTime(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	client.TravelTo(at(10, 0, 0))
	push(t, ctx, "delayed", 5*time.Minute)
	client.TravelTo(at(10, 10, 0))
	push(t, ctx, "pending", 0)

	assertWaitingSince(t, waits(t, ctx, at(10, 20, 0)), at(10, 5, 0))
}

func TestADelayedJobThatIsNotDueIsNotWaiting(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	client.TravelTo(at(10, 0, 0))
	push(t, ctx, "01a", 30*time.Minute)

	if got := waits(t, ctx, at(10, 20, 0)); len(got) != 0 {
		t.Fatalf("the waits are %+v, want none before 10:30", got)
	}
}

func TestRunningAndFinishedJobsAreNotWaiting(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	client.TravelTo(at(10, 0, 0))
	for _, id := range []string{"running", "completed", "failed"} {
		push(t, ctx, id, 0)
		reserve(t, ctx, id, 1)
	}
	settle(t, ctx, "completed")
	failFor(t, ctx, "failed")

	if got := waits(t, ctx, at(10, 20, 0)); len(got) != 0 {
		t.Fatalf("the waits are %+v, want none", got)
	}
}

func seedSnapshot(t *testing.T, ctx context.Context, bucket time.Time, kind, name string, throughput int64, runtime *int64) {
	t.Helper()
	var runtimeMS any
	if runtime != nil {
		runtimeMS = *runtime
	}
	err := db.Table(snapshotsTable).Insert(ctx, db.Values{
		"bucket": bucket, "kind": kind, "name": name, "throughput": throughput, "runtime_ms": runtimeMS,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func leaders(t *testing.T, ctx context.Context) (time.Time, *queueLeader, *queueLeader, bool) {
	t.Helper()
	end, runtime, throughput, ok, err := store{}.queueLeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return end, runtime, throughput, ok
}

func assertLeader(t *testing.T, what string, got *queueLeader, connection, queue string, value int64) {
	t.Helper()
	if got == nil || got.Connection != connection || got.Queue != queue || got.Value != value {
		t.Fatalf("the %s leader is %+v, want %s:%s with %d", what, got, connection, queue, value)
	}
}

func TestTheLeadersComeFromTheNewestRecordedBucket(t *testing.T) {
	ctx := newStoreContext(t)
	if _, _, _, ok := leaders(t, ctx); ok {
		t.Fatal("with no bucket recorded, the leaders are ok")
	}

	seedSnapshot(t, ctx, at(10, 0, 0), kindBucket, "", 0, nil)
	seedSnapshot(t, ctx, at(10, 0, 0), kindQueue, "database:old", 500, ms(5000))
	seedSnapshot(t, ctx, at(10, 5, 0), kindBucket, "", 0, nil)
	seedSnapshot(t, ctx, at(10, 5, 0), kindQueue, "database:a", 3, ms(900))
	seedSnapshot(t, ctx, at(10, 5, 0), kindQueue, "database:b", 40, ms(100))
	seedSnapshot(t, ctx, at(10, 5, 0), kindQueue, "database:c", 40, nil)

	end, runtime, throughput, ok := leaders(t, ctx)
	if !ok || !end.Equal(at(10, 10, 0)) {
		t.Fatalf("the leaders are of the bucket ending %v (ok %t), want 10:10", end, ok)
	}
	assertLeader(t, "runtime", runtime, "database", "a", 900)
	assertLeader(t, "throughput", throughput, "database", "b", 40)
}

func TestALeadingQueueNameMayHoldAColon(t *testing.T) {
	ctx := newStoreContext(t)
	seedSnapshot(t, ctx, at(10, 5, 0), kindBucket, "", 0, nil)
	seedSnapshot(t, ctx, at(10, 5, 0), kindQueue, queueName("redis", "emails:high"), 7, nil)

	_, runtime, throughput, _ := leaders(t, ctx)
	if runtime != nil {
		t.Fatalf("the runtime leader is %+v, want none when no queue has a runtime", runtime)
	}
	assertLeader(t, "throughput", throughput, "redis", "emails:high", 7)
}
