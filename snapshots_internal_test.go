package queuego

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

type snapshotRow struct {
	Bucket     time.Time
	Kind, Name string
	Throughput int64
	RuntimeMS  *int64 `db:"runtime_ms"`
}

func at(hour, minute, second int) time.Time {
	return time.Date(2026, 12, 19, hour, minute, second, 0, time.UTC)
}

// seedFinished stores a job that finished with status at the time, and one
// attempt per duration, the last one ending when the job finished.
func seedFinished(t *testing.T, ctx context.Context, id, name string, status Status, finished time.Time, durations ...time.Duration) {
	t.Helper()
	row := newRow(jobPayload{ID: id, Name: name}, "database", "default", finished)
	row["status"] = string(status)
	row["finished_at"] = finished
	if err := db.Table(jobsTable).Insert(ctx, row); err != nil {
		t.Fatal(err)
	}
	for i, d := range durations {
		err := db.Table(attemptsTable).Insert(ctx, db.Values{
			"job_id":      id,
			"number":      i + 1,
			"started_at":  finished.Add(-time.Duration(len(durations)-i) * time.Minute),
			"duration_ms": d.Milliseconds(),
			"outcome":     "succeeded",
			"error":       "",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func snapshots(t *testing.T, ctx context.Context, kind string) []snapshotRow {
	t.Helper()
	rows, err := db.Table(snapshotsTable).WhereEq("kind", kind).OrderBy("bucket").OrderBy("name").Get[snapshotRow](ctx)
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func countSnapshots(t *testing.T, ctx context.Context) int {
	t.Helper()
	n, err := db.Table(snapshotsTable).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func record(t *testing.T, ctx context.Context, bucket time.Time) bool {
	t.Helper()
	recorded, err := store{}.recordBucket(ctx, bucket)
	if err != nil {
		t.Fatal(err)
	}

	return recorded
}

func snapshot(t *testing.T, ctx context.Context) int {
	t.Helper()
	n, err := From(ctx).Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func markers(t *testing.T, ctx context.Context) []time.Time {
	t.Helper()
	var buckets []time.Time
	for _, r := range snapshots(t, ctx, kindBucket) {
		buckets = append(buckets, r.Bucket)
	}

	return buckets
}

func every(from, to time.Time) []time.Time {
	var buckets []time.Time
	for b := from; !b.After(to); b = b.Add(bucketSize) {
		buckets = append(buckets, b)
	}

	return buckets
}

func assertBuckets(t *testing.T, got, want []time.Time) {
	t.Helper()
	if !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Fatalf("buckets are %v, want %v", got, want)
	}
}

func assertSnapshot(t *testing.T, got snapshotRow, name string, throughput int64, runtime *int64) {
	t.Helper()
	sameRuntime := (got.RuntimeMS == nil) == (runtime == nil) && (runtime == nil || *got.RuntimeMS == *runtime)
	if got.Name != name || got.Throughput != throughput || !sameRuntime {
		t.Fatalf("snapshot is %+v (runtime %v), want %s with throughput %d and runtime %v", got, deref(got.RuntimeMS), name, throughput, deref(runtime))
	}
}

func deref(n *int64) any {
	if n == nil {
		return nil
	}

	return *n
}

func ms(n int64) *int64 { return &n }

func TestBucketStartAlignsToFiveMinutesInUTC(t *testing.T) {
	plus8 := time.FixedZone("+08:00", 8*60*60)

	if got := bucketStart(time.Date(2026, 12, 19, 10, 7, 31, 0, plus8)); !got.Equal(at(2, 5, 0)) || got.Location() != time.UTC {
		t.Fatalf("bucket of 10:07:31+08:00 is %v, want 02:05:00Z", got)
	}
	if got := bucketStart(at(10, 5, 0)); !got.Equal(at(10, 5, 0)) {
		t.Fatalf("bucket of 10:05:00 is %v, want itself", got)
	}
}

func TestABucketIsDueOnlyOnceItHasSettled(t *testing.T) {
	ctx := newStoreContext(t)
	cfg := From(ctx).Config()

	due, err := store{}.dueBuckets(ctx, at(10, 5, 29), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(due, at(10, 0, 0).Equal) {
		t.Fatalf("at 10:05:29 the due buckets %v include 10:00", due)
	}

	due, err = store{}.dueBuckets(ctx, at(10, 5, 30), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) == 0 || !due[len(due)-1].Equal(at(10, 0, 0)) {
		t.Fatalf("at 10:05:30 the due buckets %v don't end with 10:00", due)
	}
}

// recordsByJobAndQueue seeds the jobs of the 10:00 bucket with times in loc,
// snapshots them with the clock in loc, and checks the figures.
func recordsByJobAndQueue(t *testing.T, loc *time.Location) {
	t.Helper()
	client := newStoreClient(t)
	ctx := client.Context()
	ten := at(10, 0, 0).In(loc)
	seedFinished(t, ctx, "a1", "A", StatusCompleted, ten.Add(1*time.Minute), 100*time.Millisecond)
	seedFinished(t, ctx, "a2", "A", StatusCompleted, ten.Add(2*time.Minute), 300*time.Millisecond)
	seedFinished(t, ctx, "b1", "B", StatusCompleted, ten.Add(4*time.Minute), 50*time.Millisecond)
	seedFinished(t, ctx, "c1", "C", StatusCompleted, ten.Add(5*time.Minute), 10*time.Millisecond)
	seedFinished(t, ctx, "f1", "A", StatusFailed, ten.Add(3*time.Minute), 10*time.Millisecond)
	client.TravelTo(ten.Add(5*time.Minute + settleLag))

	snapshot(t, ctx)

	var jobs, queues []snapshotRow
	for _, r := range snapshots(t, ctx, kindJob) {
		if r.Bucket.Equal(at(10, 0, 0)) {
			jobs = append(jobs, r)
		}
	}
	for _, r := range snapshots(t, ctx, kindQueue) {
		if r.Bucket.Equal(at(10, 0, 0)) {
			queues = append(queues, r)
		}
	}
	if len(jobs) != 2 || len(queues) != 1 {
		t.Fatalf("the 10:00 bucket has job rows %+v and queue rows %+v", jobs, queues)
	}
	assertSnapshot(t, jobs[0], "A", 2, ms(200))
	assertSnapshot(t, jobs[1], "B", 1, ms(50))
	assertSnapshot(t, queues[0], queueName("database", "default"), 3, ms(150))
	if queues[0].Name != "database:default" {
		t.Fatalf("the queue is named %q", queues[0].Name)
	}
	if n := len(snapshots(t, ctx, kindJob)); n != 2 {
		t.Fatalf("there are %d job rows, want only the 10:00 bucket's two", n)
	}
}

func TestRecordingABucketAggregatesByJobAndByQueue(t *testing.T) {
	recordsByJobAndQueue(t, time.UTC)
}

func TestAJobWithNoAttemptCountsButHasNoRuntime(t *testing.T) {
	ctx := newStoreContext(t)
	seedFinished(t, ctx, "a1", "A", StatusCompleted, at(10, 1, 0))

	if !record(t, ctx, at(10, 0, 0)) {
		t.Fatal("the bucket wasn't recorded")
	}

	jobs := snapshots(t, ctx, kindJob)
	queues := snapshots(t, ctx, kindQueue)
	if len(jobs) != 1 || len(queues) != 1 {
		t.Fatalf("job rows %+v, queue rows %+v", jobs, queues)
	}
	assertSnapshot(t, jobs[0], "A", 1, nil)
	assertSnapshot(t, queues[0], "database:default", 1, nil)
}

func TestOnlyTheLastAttemptCountsTowardRuntime(t *testing.T) {
	ctx := newStoreContext(t)
	seedFinished(t, ctx, "a1", "A", StatusCompleted, at(10, 3, 0), 5000*time.Millisecond, 100*time.Millisecond)

	record(t, ctx, at(10, 0, 0))

	jobs := snapshots(t, ctx, kindJob)
	if len(jobs) != 1 {
		t.Fatalf("job rows %+v", jobs)
	}
	assertSnapshot(t, jobs[0], "A", 1, ms(100))
}

func TestAnEmptyBucketIsStillRecorded(t *testing.T) {
	ctx := newStoreContext(t)

	if !record(t, ctx, at(10, 0, 0)) {
		t.Fatal("the bucket wasn't recorded")
	}

	rows, err := db.Table(snapshotsTable).Get[snapshotRow](ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Kind != kindBucket || rows[0].Name != "" || !rows[0].Bucket.Equal(at(10, 0, 0)) {
		t.Fatalf("rows are %+v, want one bucket marker", rows)
	}
}

func TestRecordingTheSameBucketTwiceChangesNothing(t *testing.T) {
	ctx := newStoreContext(t)
	seedFinished(t, ctx, "a1", "A", StatusCompleted, at(10, 1, 0), 100*time.Millisecond)
	record(t, ctx, at(10, 0, 0))
	before := countSnapshots(t, ctx)

	seedFinished(t, ctx, "a2", "A", StatusCompleted, at(10, 2, 0), 300*time.Millisecond)
	if record(t, ctx, at(10, 0, 0)) {
		t.Fatal("the bucket was recorded twice")
	}

	if n := countSnapshots(t, ctx); n != before {
		t.Fatalf("there are %d rows, want %d", n, before)
	}
	jobs := snapshots(t, ctx, kindJob)
	if len(jobs) != 1 {
		t.Fatalf("job rows %+v", jobs)
	}
	assertSnapshot(t, jobs[0], "A", 1, ms(100))
}

func TestTheFirstRunBackfillsWhatItStillCan(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepCompleted = 60 * time.Minute
	From(ctx).config.KeepSnapshots = 24
	client.TravelTo(at(12, 2, 0))

	if n := snapshot(t, ctx); n != 11 {
		t.Fatalf("recorded %d buckets, want 11", n)
	}
	assertBuckets(t, markers(t, ctx), every(at(11, 5, 0), at(11, 55, 0)))
}

func TestABacklogIsBoundedByKeepSnapshots(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepCompleted = 24 * time.Hour
	From(ctx).config.KeepSnapshots = 24
	client.TravelTo(at(12, 2, 0))

	if n := snapshot(t, ctx); n != 24 {
		t.Fatalf("recorded %d buckets, want 24", n)
	}
	assertBuckets(t, markers(t, ctx), every(at(10, 0, 0), at(11, 55, 0)))
}

func TestABucketOlderThanKeepCompletedIsLeftUnrecorded(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepCompleted = 20 * time.Minute
	client.TravelTo(at(12, 2, 0))

	snapshot(t, ctx)

	assertBuckets(t, markers(t, ctx), []time.Time{at(11, 45, 0), at(11, 50, 0), at(11, 55, 0)})
}

// runSnapshotsEveryMinute calls Snapshot as the scheduler does, a few hundred
// milliseconds past each minute from 10:00 to 12:00, and returns the final
// time.
func runSnapshotsEveryMinute(t *testing.T, client *laraveltest.Client) time.Time {
	t.Helper()
	ctx := client.Context()
	var now time.Time
	for now = at(10, 0, 0).Add(300 * time.Millisecond); now.Before(at(12, 0, 1)); now = now.Add(time.Minute) {
		client.TravelTo(now)
		snapshot(t, ctx)
	}

	return now.Add(-time.Minute)
}

func TestScheduledRunsRecordEveryKeptBucketWithTenMinutesKept(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepCompleted = graphsNeedKept

	last := runSnapshotsEveryMinute(t, client)

	first, newest := keptSlots(last, From(ctx).Config())
	assertBuckets(t, markers(t, ctx), every(first, newest))
}

func TestScheduledRunsRecordNothingWithSixMinutesKept(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepCompleted = 6 * time.Minute

	runSnapshotsEveryMinute(t, client)

	// A bucket settles 5m30s after it starts and is due only while it started
	// within KeepCompleted, so no run a moment past a minute catches it, and
	// the Metrics screen says graphs are unavailable.
	if got := markers(t, ctx); len(got) != 0 {
		t.Fatalf("recorded %v, want no bucket", got)
	}
	if From(ctx).Config().KeepCompleted >= graphsNeedKept {
		t.Fatal("graphs are available with 6 minutes kept")
	}
}

func TestABucketThatFailsToRecordDoesNotStopTheOthers(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepCompleted = 20 * time.Minute
	seedSnapshot(t, ctx, at(9, 0, 0), kindBucket, "", 0, nil)
	seedFinished(t, ctx, "p1", "Poison", StatusCompleted, at(11, 46, 0))
	seedFinished(t, ctx, "a1", "A", StatusCompleted, at(11, 56, 0), 100*time.Millisecond)
	_, err := db.Exec(ctx, `create trigger refuse_poison before insert on queue_go_snapshots
		when new.name = 'Poison' begin select raise(abort, 'poison refused'); end`)
	if err != nil {
		t.Fatal(err)
	}
	client.TravelTo(at(12, 2, 0))

	n, err := From(ctx).Snapshot(ctx)

	if err == nil || !strings.Contains(err.Error(), "poison refused") {
		t.Fatalf("the error is %v, want the refused insert", err)
	}
	if n != 2 {
		t.Fatalf("recorded %d buckets, want 2", n)
	}
	assertBuckets(t, markers(t, ctx), []time.Time{at(11, 50, 0), at(11, 55, 0)})
}

func TestSnapshotsAreTrimmedToTheNewestBuckets(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	From(ctx).config.KeepSnapshots = 2
	seedFinished(t, ctx, "a1", "A", StatusCompleted, at(11, 46, 0), 100*time.Millisecond)
	seedFinished(t, ctx, "a2", "A", StatusCompleted, at(11, 51, 0), 100*time.Millisecond)
	seedFinished(t, ctx, "a3", "A", StatusCompleted, at(11, 56, 0), 100*time.Millisecond)
	for _, b := range []time.Time{at(11, 45, 0), at(11, 50, 0), at(11, 55, 0)} {
		record(t, ctx, b)
	}
	client.TravelTo(at(12, 2, 0))

	snapshot(t, ctx)

	want := []time.Time{at(11, 50, 0), at(11, 55, 0)}
	for _, kind := range []string{kindBucket, kindJob, kindQueue} {
		var got []time.Time
		for _, r := range snapshots(t, ctx, kind) {
			got = append(got, r.Bucket)
		}
		assertBuckets(t, got, want)
	}
}

func TestASnapshotDoesNotTouchTheTrackingTables(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	seedFinished(t, ctx, "a1", "A", StatusCompleted, at(11, 46, 0), 100*time.Millisecond)
	seedFinished(t, ctx, "f1", "A", StatusFailed, at(11, 51, 0), 100*time.Millisecond)
	client.TravelTo(at(12, 2, 0))

	state := func() []any {
		t.Helper()
		var values []any
		for _, table := range []struct{ name, column string }{{jobsTable, "updated_at"}, {attemptsTable, "started_at"}} {
			n, err := db.Table(table.name).Count(ctx)
			if err != nil {
				t.Fatal(err)
			}
			latest, err := db.Table(table.name).Max[*time.Time](ctx, table.column)
			if err != nil || latest == nil {
				t.Fatalf("max %s of %s is %v, %v", table.column, table.name, latest, err)
			}
			values = append(values, n, latest.UTC())
		}

		return values
	}
	before := state()

	if n := snapshot(t, ctx); n == 0 {
		t.Fatal("nothing was recorded")
	}

	if after := state(); !slices.Equal(after, before) {
		t.Fatalf("the tracking tables went from %v to %v", before, after)
	}
}

func TestBucketsMatchOnAServerThatIsNotInUTC(t *testing.T) {
	// The framework has no application time zone: a server outside UTC hands
	// out times in its own location, as the clock does here.
	manila, err := time.LoadLocation("Asia/Manila")
	if err != nil {
		t.Fatal(err)
	}

	recordsByJobAndQueue(t, manila)
}
