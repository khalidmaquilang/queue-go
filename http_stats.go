package queuego

import (
	"log/slog"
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
		slog.ErrorContext(r, "queuego couldn't read the snapshots", "error", err)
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
