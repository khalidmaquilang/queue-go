package queuego

import (
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

type statsJSON struct {
	JobsPerMinute       int64              `json:"jobs_per_minute"`
	RecentJobs          int64              `json:"recent_jobs"`
	RecentPeriodMinutes int64              `json:"recent_period_minutes"`
	FailedJobs          int64              `json:"failed_jobs"`
	FailedPeriodMinutes int64              `json:"failed_period_minutes"`
	SnapshotAt          *time.Time         `json:"snapshot_at"`
	SnapshotIsOld       bool               `json:"snapshot_is_old"`
	MaxRuntime          *maxRuntimeJSON    `json:"max_runtime"`
	MaxThroughput       *maxThroughputJSON `json:"max_throughput"`
}

type maxRuntimeJSON struct {
	Connection string `json:"connection"`
	Queue      string `json:"queue"`
	RuntimeMS  int64  `json:"runtime_ms"`
}

type maxThroughputJSON struct {
	Connection string `json:"connection"`
	Queue      string `json:"queue"`
	Throughput int64  `json:"throughput"`
}

func (p *Package) stats(r *web.Request) *web.Response {
	now := date.Now(r)
	s := store{}
	live, err := s.liveStats(r, now, p.config)
	if err != nil {
		return web.Fail(err)
	}
	body := statsJSON{
		JobsPerMinute:       live.JobsPerMinute,
		RecentJobs:          live.RecentJobs,
		RecentPeriodMinutes: int64(live.RecentPeriod / time.Minute),
		FailedJobs:          live.FailedJobs,
		FailedPeriodMinutes: int64(live.FailedPeriod / time.Minute),
	}

	// The live figures stand without the snapshots, whose table is missing
	// until migrate runs after an upgrade.
	at, runtime, throughput, ok, err := s.queueLeaders(r)
	if err != nil {
		p.logSnapshotReadError(r, err)
	}
	if err == nil && ok {
		at = at.UTC()
		body.SnapshotAt = &at
		body.SnapshotIsOld = now.Sub(at) > snapshotIsOldAfter
		if runtime != nil {
			body.MaxRuntime = &maxRuntimeJSON{Connection: runtime.Connection, Queue: runtime.Queue, RuntimeMS: runtime.Value}
		}
		if throughput != nil {
			body.MaxThroughput = &maxThroughputJSON{Connection: throughput.Connection, Queue: throughput.Queue, Throughput: throughput.Value}
		}
	}

	return web.JSON(body)
}

type metricEntryJSON struct {
	Name       string `json:"name"`
	Throughput int64  `json:"throughput"`
	RuntimeMS  *int64 `json:"runtime_ms"`
}

type metricsJSON struct {
	Kind            string            `json:"kind"`
	SnapshotAt      *time.Time        `json:"snapshot_at"`
	GraphsAvailable bool              `json:"graphs_available"`
	Entries         []metricEntryJSON `json:"entries"`
}

// logSnapshotReadError logs only the first failed snapshot read of the
// package value: a table missing until migrate runs would otherwise log on
// every poll. The response stands without the snapshots either way.
func (p *Package) logSnapshotReadError(r *web.Request, err error) {
	p.snapshotReadLogged.Do(func() {
		slog.ErrorContext(r, "queuego couldn't read the snapshots", "error", err)
	})
}

// metricKind reads the kind in the URL, which is jobs unless it is queues, and
// returns the kind the snapshots store.
func metricKind(r *web.Request) (url, stored string) {
	if r.URL.Query().Get("kind") == "queues" {
		return "queues", kindQueue
	}

	return "jobs", kindJob
}

func (p *Package) metrics(r *web.Request) *web.Response {
	kind, stored := metricKind(r)
	body := metricsJSON{Kind: kind, GraphsAvailable: p.config.KeepCompleted >= graphsNeedKept, Entries: []metricEntryJSON{}}

	at, entries, ok, err := store{}.metricEntries(r, date.Now(r), p.config, stored)
	if err != nil {
		p.logSnapshotReadError(r, err)
	}
	if err == nil && ok {
		body.SnapshotAt = &at
		for _, e := range entries {
			body.Entries = append(body.Entries, metricEntryJSON(e))
		}
	}

	return web.JSON(body)
}

type metricPointJSON struct {
	Bucket     time.Time `json:"bucket"`
	Recorded   bool      `json:"recorded"`
	Throughput int64     `json:"throughput"`
	RuntimeMS  *int64    `json:"runtime_ms"`
}

type metricSeriesJSON struct {
	Kind          string            `json:"kind"`
	Name          string            `json:"name"`
	BucketMinutes int64             `json:"bucket_minutes"`
	Points        []metricPointJSON `json:"points"`
}

func (p *Package) metricSeries(r *web.Request) *web.Response {
	kind, stored := metricKind(r)
	name := r.URL.Query().Get("name")
	points, found, err := store{}.metricSeries(r, date.Now(r), p.config, stored, name)
	if err != nil {
		p.logSnapshotReadError(r, err)
	}
	if err != nil || !found {
		return web.Abort(http.StatusNotFound)
	}

	body := metricSeriesJSON{Kind: kind, Name: name, BucketMinutes: int64(bucketSize / time.Minute), Points: make([]metricPointJSON, len(points))}
	for i, pt := range points {
		body.Points[i] = metricPointJSON(pt)
	}

	return web.JSON(body)
}
