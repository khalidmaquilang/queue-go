package queuego

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
)

const (
	perMinuteWindow    = 5 * time.Minute
	snapshotIsOldAfter = 15 * time.Minute
)

type liveStats struct {
	JobsPerMinute int64
	RecentJobs    int64
	RecentPeriod  time.Duration
	FailedJobs    int64
	FailedPeriod  time.Duration
}

var allStatuses = []string{
	string(StatusPending), string(StatusDelayed), string(StatusRunning), string(StatusCompleted), string(StatusFailed),
}

// liveStats counts the tracked jobs behind the dashboard's tiles. The recent
// period is at most an hour, and no longer than completed jobs are kept, so it
// never counts a period the prune has started emptying. Periods are whole
// minutes, at least one, so a tile's count matches its label.
func (store) liveStats(ctx context.Context, now time.Time, cfg Config) (liveStats, error) {
	ctx = defaultDatabase(ctx)
	stats := liveStats{RecentPeriod: wholeMinutes(min(time.Hour, cfg.KeepCompleted)), FailedPeriod: wholeMinutes(cfg.KeepFailed)}

	completed, err := db.Table(jobsTable).
		WhereEq("status", string(StatusCompleted)).
		WhereGe("updated_at", now.Add(-perMinuteWindow)).
		Count(ctx)
	if err != nil {
		return liveStats{}, err
	}
	minutes := int64(perMinuteWindow / time.Minute)
	stats.JobsPerMinute = (2*int64(completed) + minutes) / (2 * minutes)

	// Every status is named so the (status, dispatched_at) index serves the
	// range.
	recent, err := db.Table(jobsTable).
		WhereIn("status", allStatuses).
		WhereGe("dispatched_at", now.Add(-stats.RecentPeriod)).
		Count(ctx)
	if err != nil {
		return liveStats{}, err
	}
	stats.RecentJobs = int64(recent)

	failed, err := db.Table(jobsTable).
		WhereEq("status", string(StatusFailed)).
		WhereGe("updated_at", now.Add(-stats.FailedPeriod)).
		Count(ctx)
	if err != nil {
		return liveStats{}, err
	}
	stats.FailedJobs = int64(failed)

	return stats, nil
}

func wholeMinutes(d time.Duration) time.Duration {
	return max(time.Minute, d.Truncate(time.Minute))
}

type queueWait struct {
	Connection, Queue string
	Since             time.Time
}

// queueWaits returns, per connection and queue with a waiting job, when its
// longest-waiting job became ready to run: a pending job when it was pushed or
// last released, a delayed one once its delay ran out.
func (store) queueWaits(ctx context.Context, now time.Time) ([]queueWait, error) {
	ctx = defaultDatabase(ctx)
	type row struct {
		Connection, Queue string
		Since             time.Time
	}
	pending, err := db.Table(jobsTable).
		Select("connection", "queue").
		SelectRaw("min(updated_at) as since").
		WhereEq("status", string(StatusPending)).
		GroupBy("connection", "queue").
		Get[row](ctx)
	if err != nil {
		return nil, err
	}
	due, err := db.Table(jobsTable).
		Select("connection", "queue").
		SelectRaw("min(available_at) as since").
		WhereEq("status", string(StatusDelayed)).
		WhereLe("available_at", now).
		GroupBy("connection", "queue").
		Get[row](ctx)
	if err != nil {
		return nil, err
	}

	var waits []queueWait
	for _, r := range append(pending, due...) {
		i := slices.IndexFunc(waits, func(w queueWait) bool { return w.Connection == r.Connection && w.Queue == r.Queue })
		if i < 0 {
			waits = append(waits, queueWait(r))
		} else if r.Since.Before(waits[i].Since) {
			waits[i].Since = r.Since
		}
	}
	slices.SortFunc(waits, func(a, b queueWait) int {
		return cmp.Or(cmp.Compare(a.Connection, b.Connection), cmp.Compare(a.Queue, b.Queue))
	})

	return waits, nil
}

type queueLeader struct {
	Connection, Queue string
	Value             int64
}

// queueLeaders returns when the newest recorded bucket ended and the queues
// that led it in runtime and in throughput, a tie going to the first name.
func (store) queueLeaders(ctx context.Context) (at time.Time, runtime, throughput *queueLeader, ok bool, err error) {
	ctx = defaultDatabase(ctx)
	newest, err := db.Table(snapshotsTable).WhereEq("kind", kindBucket).Max[*time.Time](ctx, "bucket")
	if err != nil || newest == nil {
		return time.Time{}, nil, nil, false, err
	}
	type row struct {
		Name       string
		Throughput int64
		RuntimeMS  *int64 `db:"runtime_ms"`
	}
	rows, err := db.Table(snapshotsTable).
		WhereEq("bucket", *newest).
		WhereEq("kind", kindQueue).
		Get[row](ctx)
	if err != nil {
		return time.Time{}, nil, nil, false, err
	}
	// Sorted here rather than in SQL, whose collation differs per database.
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.Name, b.Name) })

	leader := func(name string, value int64) *queueLeader {
		// Connection names are configuration keys, while queue names may
		// hold a colon.
		connection, queue, _ := strings.Cut(name, ":")

		return &queueLeader{Connection: connection, Queue: queue, Value: value}
	}
	for _, r := range rows {
		if r.RuntimeMS != nil && (runtime == nil || *r.RuntimeMS > runtime.Value) {
			runtime = leader(r.Name, *r.RuntimeMS)
		}
		if throughput == nil || r.Throughput > throughput.Value {
			throughput = leader(r.Name, r.Throughput)
		}
	}

	return newest.Add(bucketSize), runtime, throughput, true, nil
}
