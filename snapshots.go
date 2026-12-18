package queuego

import (
	"cmp"
	"context"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schedule"
)

const (
	bucketSize = 5 * time.Minute
	// settleLag is how long a bucket waits after it ends before it is
	// recorded, so the jobs that finished in its last moments are counted.
	settleLag      = 30 * time.Second
	graphsNeedKept = 10 * time.Minute
	kindBucket     = "bucket"
	kindJob        = "job"
	kindQueue      = "queue"
	snapshotsTable = "queue_go_snapshots"
)

func bucketStart(t time.Time) time.Time {
	return t.UTC().Truncate(bucketSize)
}

func queueName(connection, queue string) string {
	return connection + ":" + queue
}

// lastSettledBucket is the newest bucket that ended at least settleLag ago.
func lastSettledBucket(now time.Time) time.Time {
	return bucketStart(now.Add(-settleLag - bucketSize))
}

// Snapshot records the statistics of each settled bucket that isn't recorded
// yet, trims the oldest, and returns how many buckets it recorded. A bucket
// that fails to record doesn't stop the others; the first error is returned.
func (p *Package) Snapshot(ctx context.Context) (int, error) {
	now := date.Now(ctx)
	s := store{}
	buckets, err := s.dueBuckets(ctx, now, p.config)
	if err != nil {
		return 0, err
	}
	recorded := 0
	var first error
	for _, b := range buckets {
		ok, err := s.recordBucket(ctx, b)
		if err != nil {
			first = cmp.Or(first, err)
			continue
		}
		if ok {
			recorded++
		}
	}

	return recorded, cmp.Or(first, s.trimSnapshots(ctx, now, p.config.KeepSnapshots))
}

// dueBuckets returns the settled buckets, oldest first, that aren't recorded
// yet and whose jobs the prune hasn't started deleting.
func (store) dueBuckets(ctx context.Context, now time.Time, cfg Config) ([]time.Time, error) {
	last := lastSettledBucket(now)
	oldest := now.Add(-cfg.KeepCompleted)
	var candidates []time.Time
	for b, i := last, 0; i < cfg.KeepSnapshots && !b.Before(oldest); b, i = b.Add(-bucketSize), i+1 {
		candidates = append(candidates, b)
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	slices.Reverse(candidates)

	recorded, err := db.Table(snapshotsTable).
		WhereEq("kind", kindBucket).
		Where("bucket", ">=", candidates[0]).
		Pluck[time.Time](defaultDatabase(ctx), "bucket")
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(candidates, func(b time.Time) bool {
		return slices.ContainsFunc(recorded, b.Equal)
	}), nil
}

// recordBucket records the jobs that completed in the bucket, unless the
// bucket was recorded already.
func (store) recordBucket(ctx context.Context, bucket time.Time) (bool, error) {
	ctx = defaultDatabase(ctx)
	// Summarised outside the transaction so the reads don't hold its lock.
	rows, err := summarise(ctx, bucket)
	if err != nil {
		return false, err
	}
	recorded := false
	err = db.Transaction(ctx, func(ctx context.Context) error {
		// Of two concurrent runs, only the one whose marker goes in records.
		inserted, err := db.Table(snapshotsTable).InsertOrIgnore(ctx, db.Values{
			"bucket": bucket, "kind": kindBucket, "name": "", "throughput": 0, "runtime_ms": nil,
		})
		if err != nil || inserted == 0 {
			return err
		}
		recorded = true

		for chunk := range slices.Chunk(rows, bulkRows) {
			if err := db.Table(snapshotsTable).Insert(ctx, chunk...); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return false, err
	}

	return recorded, nil
}

// summarise returns a job row per job name and a queue row per connection and
// queue for the jobs that completed in the bucket.
func summarise(ctx context.Context, bucket time.Time) ([]db.Values, error) {
	jobs, err := db.Table(jobsTable).
		Select("id", "name", "connection", "queue").
		WhereEq("status", string(StatusCompleted)).
		Where("updated_at", ">=", bucket).
		WhereLt("updated_at", bucket.Add(bucketSize)).
		Get[struct{ ID, Name, Connection, Queue string }](ctx)
	if err != nil {
		return nil, err
	}

	// A bucket holds five minutes of jobs, so their last attempts are read
	// in chunks of ids rather than ranked in SQL that differs per database.
	durations := make(map[string]int64, len(jobs))
	for chunk := range slices.Chunk(jobs, bulkRows) {
		ids := make([]string, len(chunk))
		for i, j := range chunk {
			ids[i] = j.ID
		}
		last, err := lastAttemptDurations(ctx, ids)
		if err != nil {
			return nil, err
		}
		maps.Copy(durations, last)
	}

	type key struct{ kind, name string }
	type total struct {
		count, timed, ms int64
	}
	totals := map[key]*total{}
	var order []key
	add := func(k key, id string) {
		t, ok := totals[k]
		if !ok {
			t = &total{}
			totals[k] = t
			order = append(order, k)
		}
		t.count++
		if ms, ok := durations[id]; ok {
			t.timed++
			t.ms += ms
		}
	}
	for _, j := range jobs {
		add(key{kindJob, j.Name}, j.ID)
		add(key{kindQueue, queueName(j.Connection, j.Queue)}, j.ID)
	}

	rows := make([]db.Values, 0, len(order))
	for _, k := range order {
		t := totals[k]
		var runtime any
		if t.timed > 0 {
			runtime = int64(math.Round(float64(t.ms) / float64(t.timed)))
		}
		rows = append(rows, db.Values{
			"bucket": bucket, "kind": k.kind, "name": k.name, "throughput": t.count, "runtime_ms": runtime,
		})
	}

	return rows, nil
}

// lastAttemptDurations returns, by job id, how long each job's last attempt
// ran: the one that started latest, the higher number breaking a tie.
func lastAttemptDurations(ctx context.Context, ids []string) (map[string]int64, error) {
	type attempt struct {
		JobID      string
		StartedAt  time.Time
		Number     int
		DurationMS int64 `db:"duration_ms"`
	}
	attempts, err := db.Table(attemptsTable).
		Select("job_id", "started_at", "number", "duration_ms").
		WhereIn("job_id", ids).
		Get[attempt](ctx)
	if err != nil {
		return nil, err
	}

	last := map[string]attempt{}
	for _, a := range attempts {
		l, seen := last[a.JobID]
		if !seen || a.StartedAt.After(l.StartedAt) || a.StartedAt.Equal(l.StartedAt) && a.Number > l.Number {
			last[a.JobID] = a
		}
	}
	durations := make(map[string]int64, len(last))
	for id, a := range last {
		durations[id] = a.DurationMS
	}

	return durations, nil
}

// trimSnapshots deletes the buckets older than the newest keep settled ones.
func (store) trimSnapshots(ctx context.Context, now time.Time, keep int) error {
	cutoff := lastSettledBucket(now).Add(-time.Duration(keep) * bucketSize)
	_, err := db.Table(snapshotsTable).Where("bucket", "<=", cutoff).Delete(defaultDatabase(ctx))

	return err
}

type metricEntry struct {
	Name       string
	Throughput int64
	RuntimeMS  *int64
}

type metricRow struct {
	Bucket     time.Time
	Name       string
	Throughput int64
	RuntimeMS  *int64 `db:"runtime_ms"`
}

// keptSlots is the first and last of the newest cfg.KeepSnapshots bucket
// slots.
func keptSlots(now time.Time, cfg Config) (first, last time.Time) {
	last = lastSettledBucket(now)

	return last.Add(-time.Duration(cfg.KeepSnapshots-1) * bucketSize), last
}

// metricEntries returns when the newest recorded bucket in the kept slots
// ended and every name of the kind with a row in those slots, by name, with
// its figures in that bucket. A name that is absent from it has no throughput
// and no runtime. The (kind, name, bucket) index serves the reads.
func (store) metricEntries(ctx context.Context, now time.Time, cfg Config, kind string) (at time.Time, entries []metricEntry, ok bool, err error) {
	ctx = defaultDatabase(ctx)
	first, last := keptSlots(now, cfg)
	newest, err := db.Table(snapshotsTable).
		WhereEq("kind", kindBucket).
		Where("bucket", ">=", first).
		Where("bucket", "<=", last).
		Max[*time.Time](ctx, "bucket")
	if err != nil || newest == nil {
		return time.Time{}, nil, false, err
	}
	rows, err := db.Table(snapshotsTable).
		Select("bucket", "name", "throughput", "runtime_ms").
		WhereEq("kind", kind).
		Where("bucket", ">=", first).
		Where("bucket", "<=", last).
		Get[metricRow](ctx)
	if err != nil {
		return time.Time{}, nil, false, err
	}

	byName := map[string]*metricEntry{}
	for _, r := range rows {
		e, seen := byName[r.Name]
		if !seen {
			e = &metricEntry{Name: r.Name}
			byName[r.Name] = e
		}
		if r.Bucket.Equal(*newest) {
			e.Throughput, e.RuntimeMS = r.Throughput, r.RuntimeMS
		}
	}
	for _, e := range byName {
		entries = append(entries, *e)
	}
	// Sorted here rather than in SQL, whose collation differs per database.
	slices.SortFunc(entries, func(a, b metricEntry) int { return strings.Compare(a.Name, b.Name) })

	return newest.Add(bucketSize).UTC(), entries, true, nil
}

type metricPoint struct {
	Bucket     time.Time
	Recorded   bool
	Throughput int64
	RuntimeMS  *int64
}

// metricSeries returns a point for each of the newest cfg.KeepSnapshots
// bucket slots, oldest first. A slot whose marker is missing is a gap. Both
// reads are ranges of (bucket, kind, name) and (kind, name, bucket).
func (store) metricSeries(ctx context.Context, now time.Time, cfg Config, kind, name string) (points []metricPoint, found bool, err error) {
	ctx = defaultDatabase(ctx)
	first, last := keptSlots(now, cfg)

	markers, err := db.Table(snapshotsTable).
		WhereEq("kind", kindBucket).
		Where("bucket", ">=", first).
		Where("bucket", "<=", last).
		Pluck[time.Time](ctx, "bucket")
	if err != nil {
		return nil, false, err
	}
	rows, err := db.Table(snapshotsTable).
		Select("bucket", "name", "throughput", "runtime_ms").
		WhereEq("kind", kind).
		WhereEq("name", name).
		Where("bucket", ">=", first).
		Where("bucket", "<=", last).
		Get[metricRow](ctx)
	if err != nil || len(rows) == 0 {
		return nil, false, err
	}

	recorded := make(map[int64]bool, len(markers))
	for _, m := range markers {
		recorded[m.UnixNano()] = true
	}
	figures := make(map[int64]metricRow, len(rows))
	for _, r := range rows {
		figures[r.Bucket.UnixNano()] = r
	}
	for b := first; !b.After(last); b = b.Add(bucketSize) {
		p := metricPoint{Bucket: b, Recorded: recorded[b.UnixNano()]}
		if r, has := figures[b.UnixNano()]; has && p.Recorded {
			p.Throughput, p.RuntimeMS = r.Throughput, r.RuntimeMS
		}
		points = append(points, p)
	}

	return points, true, nil
}

// ClearMetrics deletes every recorded statistic.
func (p *Package) ClearMetrics(ctx context.Context) error {
	_, err := db.Table(snapshotsTable).Delete(defaultDatabase(ctx))

	return err
}

type snapshotCommand struct{ pkg *Package }

func (snapshotCommand) Name() string { return "queue-go:snapshot" }
func (snapshotCommand) Description() string {
	return "Record statistics for the five-minute periods that have finished"
}

func (c snapshotCommand) Run(ctx context.Context, out *console.Console) error {
	n, err := c.pkg.Snapshot(ctx)
	if err != nil {
		return err
	}
	if n == 1 {
		out.Line("Recorded 1 snapshot.")
	} else {
		out.Linef("Recorded %d snapshots.", n)
	}

	return nil
}

type clearMetricsCommand struct{ pkg *Package }

func (clearMetricsCommand) Name() string        { return "queue-go:clear-metrics" }
func (clearMetricsCommand) Description() string { return "Delete every recorded statistic" }

func (c clearMetricsCommand) Run(ctx context.Context, out *console.Console) error {
	if err := c.pkg.ClearMetrics(ctx); err != nil {
		return err
	}
	out.Line("Cleared the metrics.")

	return nil
}

func (p *Package) scheduleSnapshot(ctx context.Context, s *schedule.Schedule) {
	s.Call("queue-go-snapshot", func(ctx context.Context) error {
		_, err := p.Snapshot(ctx)

		return err
	}).EveryMinute()
}
