package queuego_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/khalidmaquilang/queue-go"
)

var statsNow = time.Date(2026, 12, 19, 10, 12, 0, 0, time.UTC)

func insertTracked(t *testing.T, client *laraveltest.Client, id, queue string, status queuego.Status, dispatched, updated time.Time) {
	t.Helper()
	err := db.Table("queue_go_jobs").Insert(client.Context(), db.Values{
		"id": id, "name": "app.Job", "connection": "database", "queue": queue, "status": string(status),
		"data": "null", "batch_id": "", "dispatched_at": dispatched, "attempts": 0, "error": "", "updated_at": updated,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func insertSnapshot(t *testing.T, client *laraveltest.Client, bucket time.Time, kind, name string, throughput int64, runtime any) {
	t.Helper()
	err := db.Table("queue_go_snapshots").Insert(client.Context(), db.Values{
		"bucket": bucket, "kind": kind, "name": name, "throughput": throughput, "runtime_ms": runtime,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func stats(client *laraveltest.Client) map[string]any {
	return client.GetJSON("/queue-go/api/stats").AssertOK().JSON[map[string]any]()
}

func seedLiveFigures(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	for i := range 13 {
		insertTracked(t, client, fmt.Sprintf("done-%02d", i), "default", queuego.StatusCompleted, statsNow.Add(-2*time.Minute), statsNow.Add(-time.Minute))
	}
	insertTracked(t, client, "waiting", "default", queuego.StatusPending, statsNow.Add(-30*time.Minute), statsNow.Add(-30*time.Minute))
	for i := range 2 {
		day := statsNow.Add(-24 * time.Hour)
		insertTracked(t, client, fmt.Sprintf("failed-%d", i), "default", queuego.StatusFailed, day, day)
	}
}

func TestStatsReportTheLiveFigures(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	seedLiveFigures(t, client)
	bucket := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	insertSnapshot(t, client, bucket, "bucket", "", 0, nil)
	insertSnapshot(t, client, bucket, "queue", "database:reports", 3, 8400)
	insertSnapshot(t, client, bucket, "queue", "database:default", 212, 120)

	client.GetJSON("/queue-go/api/stats").AssertOK().AssertExactJSON(map[string]any{
		"jobs_per_minute": 3,
		"recent_jobs":     14, "recent_period_minutes": 60,
		"failed_jobs": 2, "failed_period_minutes": 10080,
		"snapshot_at":     "2026-12-19T10:05:00Z",
		"snapshot_is_old": false,
		"max_runtime":     map[string]any{"connection": "database", "queue": "reports", "runtime_ms": 8400},
		"max_throughput":  map[string]any{"connection": "database", "queue": "default", "throughput": 212},
	})
}

func assertNoSnapshotValues(t *testing.T, body map[string]any) {
	t.Helper()
	for _, field := range []string{"snapshot_at", "max_runtime", "max_throughput"} {
		if v, ok := body[field]; !ok || v != nil {
			t.Errorf("%s is %v (present %t), want null", field, v, ok)
		}
	}
	if body["snapshot_is_old"] != false {
		t.Errorf("snapshot_is_old is %v, want false", body["snapshot_is_old"])
	}
}

func TestStatsHaveNoSnapshotValuesBeforeTheFirstSnapshot(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	assertNoSnapshotValues(t, stats(client))
}

func TestStatsMarkAnOldSnapshot(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	bucket := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	insertSnapshot(t, client, bucket, "bucket", "", 0, nil)
	end := bucket.Add(5 * time.Minute)

	client.TravelTo(end.Add(16 * time.Minute))
	if body := stats(client); body["snapshot_is_old"] != true {
		t.Errorf("16 minutes after the snapshot, snapshot_is_old is %v, want true", body["snapshot_is_old"])
	}
	client.TravelTo(end.Add(14 * time.Minute))
	if body := stats(client); body["snapshot_is_old"] != false || body["max_throughput"] != nil {
		t.Errorf("14 minutes after an empty snapshot, the stats are %v, want a fresh snapshot with no leader", body)
	}
}

func TestASnapshotIsOldOnlyPastFifteenMinutes(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	bucket := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	insertSnapshot(t, client, bucket, "bucket", "", 0, nil)
	end := bucket.Add(5 * time.Minute)

	client.TravelTo(end.Add(15 * time.Minute))
	if body := stats(client); body["snapshot_is_old"] != false {
		t.Errorf("exactly 15 minutes after the snapshot, snapshot_is_old is %v, want false", body["snapshot_is_old"])
	}
	client.TravelTo(end.Add(15*time.Minute + time.Second))
	if body := stats(client); body["snapshot_is_old"] != true {
		t.Errorf("15 minutes and a second after the snapshot, snapshot_is_old is %v, want true", body["snapshot_is_old"])
	}
}

func TestStatsSurviveAMissingSnapshotTable(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	seedLiveFigures(t, client)
	if _, err := db.Exec(client.Context(), "drop table queue_go_snapshots"); err != nil {
		t.Fatal(err)
	}

	for range 3 {
		body := stats(client)
		if body["jobs_per_minute"] != float64(3) || body["recent_jobs"] != float64(14) || body["failed_jobs"] != float64(2) {
			t.Errorf("the live figures are %v, want 3 per minute, 14 recent and 2 failed", body)
		}
		assertNoSnapshotValues(t, body)
	}
	if n := strings.Count(logs.String(), `level=ERROR msg="queuego couldn't read the snapshots"`); n != 1 {
		t.Errorf("the logs report %d failed snapshot reads across three polls, want exactly 1:\n%s", n, &logs)
	}

	client.GetJSON("/queue-go/api/queues").AssertOK()
	client.GetJSON("/queue-go/api/jobs").AssertOK()
	client.GetJSON("/queue-go/api/failed").AssertOK()
}

func TestQueuesReportTheirWait(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.FreezeSecond()
	dispatch(t, client, queuego.Succeeds{})
	insertTracked(t, client, "busy", "busy", queuego.StatusRunning, client.Now(), client.Now())
	client.Travel(90 * time.Second)

	client.GetJSON("/queue-go/api/queues").AssertOK().
		AssertJSONPath("queues.0.queue", "busy").
		AssertJSONPath("queues.0.wait_seconds", nil).
		AssertJSONPath("queues.1.queue", "default").
		AssertJSONPath("queues.1.wait_seconds", 90)
}

func TestAQueueTheDriverSaysIsEmptyShowsNoWait(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.FreezeSecond()
	insertTracked(t, client, "lingering", "default", queuego.StatusPending, client.Now(), client.Now())
	client.Travel(time.Minute)

	client.GetJSON("/queue-go/api/queues").AssertOK().
		AssertJSONPath("queues.0.queue", "default").
		AssertJSONPath("queues.0.pending", 0).
		AssertJSONPath("queues.0.wait_seconds", nil)
}

// sizesFail is a backend whose Sizes always errors.
type sizesFail struct{ backendKeepsFailures }

func (sizesFail) Sizes(context.Context, string) (queue.Sizes, error) {
	return queue.Sizes{}, errors.New("the backend can't count")
}

func TestAQueueWhoseDriverCannotCountStillShowsItsWait(t *testing.T) {
	for name, driver := range map[string]queue.Driver{
		"sizes not supported": backendKeepsFailures{},
		"sizes failing":       sizesFail{},
	} {
		t.Run(name, func(t *testing.T) {
			client := newAPIApp(t, queuego.New(), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
				options.QueueConnections = map[string]queue.Connection{
					"backend": {Driver: queuego.Track("backend", driver), Queue: "default"},
				}
			}))
			client.FreezeSecond()
			err := db.Table("queue_go_jobs").Insert(client.Context(), db.Values{
				"id": "waiting", "name": "app.Job", "connection": "backend", "queue": "default", "status": "pending",
				"data": "null", "batch_id": "", "dispatched_at": client.Now(), "attempts": 0, "error": "", "updated_at": client.Now(),
			})
			if err != nil {
				t.Fatal(err)
			}
			client.Travel(time.Minute)

			client.GetJSON("/queue-go/api/queues").AssertOK().
				AssertJSONPath("queues.0.connection", "backend").
				AssertJSONPath("queues.0.pending", 1).
				AssertJSONPath("queues.0.wait_seconds", 60)
		})
	}
}

func TestStatsAreBehindTheAccessCheck(t *testing.T) {
	newAPIApp(t, queuego.New(), production).GetJSON("/queue-go/api/stats").AssertForbidden()
}

func metricsBody(client *laraveltest.Client, kind string) map[string]any {
	return client.GetJSON("/queue-go/api/metrics?kind=" + url.QueryEscape(kind)).AssertOK().JSON[map[string]any]()
}

func seriesPath(kind, name string) string {
	return "/queue-go/api/metrics/series?kind=" + url.QueryEscape(kind) + "&name=" + url.QueryEscape(name)
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &logs
}

var (
	slot1000 = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	slot1005 = slot1000.Add(5 * time.Minute)
	slot1010 = slot1000.Add(10 * time.Minute)
	slot1015 = slot1000.Add(15 * time.Minute)
)

func TestTheMetricsListShowsTheNewestBucket(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1000, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.A", 5, 100)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.B", 2, 70)
	insertSnapshot(t, client, slot1005, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1005, "job", "app/jobs.A", 12, 840)
	insertSnapshot(t, client, slot1005, "queue", "database:default", 12, 840)

	client.GetJSON("/queue-go/api/metrics?kind=jobs").AssertOK().AssertExactJSON(map[string]any{
		"kind": "jobs", "snapshot_at": "2026-12-19T10:10:00Z", "graphs_available": true,
		"entries": []any{
			map[string]any{"name": "app/jobs.A", "throughput": 12, "runtime_ms": 840},
			map[string]any{"name": "app/jobs.B", "throughput": 0, "runtime_ms": nil},
		},
	})
}

func TestTheQueuesListUsesConnectionAndQueue(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1000, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.A", 3, 100)
	insertSnapshot(t, client, slot1000, "queue", "database:default", 3, 100)
	insertSnapshot(t, client, slot1000, "queue", "database:reports", 1, nil)

	client.GetJSON("/queue-go/api/metrics?kind=queues").AssertOK().AssertExactJSON(map[string]any{
		"kind": "queues", "snapshot_at": "2026-12-19T10:05:00Z", "graphs_available": true,
		"entries": []any{
			map[string]any{"name": "database:default", "throughput": 3, "runtime_ms": 100},
			map[string]any{"name": "database:reports", "throughput": 1, "runtime_ms": nil},
		},
	})
}

func TestTheMetricsListIsEmptyWhenEveryMarkerIsOutsideTheKeptSlots(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 2 }))
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1000.Add(-time.Hour), "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1000.Add(-time.Hour), "job", "app/jobs.Old", 1, 1)

	client.GetJSON("/queue-go/api/metrics?kind=jobs").AssertOK().AssertExactJSON(map[string]any{
		"kind": "jobs", "snapshot_at": nil, "graphs_available": true, "entries": []any{},
	})
}

func TestPeriodsAreWholeMinutesOfAtLeastOne(t *testing.T) {
	for _, keep := range []time.Duration{90 * time.Second, 30 * time.Second} {
		t.Run(keep.String(), func(t *testing.T) {
			client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) {
				cfg.KeepCompleted, cfg.KeepFailed = keep, keep
			}))
			client.TravelTo(statsNow)
			for _, ago := range []time.Duration{50 * time.Second, 75 * time.Second} {
				when := statsNow.Add(-ago)
				insertTracked(t, client, fmt.Sprintf("pending-%s", ago), "default", queuego.StatusPending, when, when)
				insertTracked(t, client, fmt.Sprintf("failed-%s", ago), "default", queuego.StatusFailed, when, when)
			}

			body := stats(client)
			want := map[string]float64{"recent_period_minutes": 1, "recent_jobs": 2, "failed_period_minutes": 1, "failed_jobs": 1}
			for field, n := range want {
				if body[field] != n {
					t.Errorf("%s is %v, want %v", field, body[field], n)
				}
			}
		})
	}
}

func TestTheMetricsListIsEmptyBeforeTheFirstSnapshot(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	client.GetJSON("/queue-go/api/metrics?kind=jobs").AssertOK().AssertExactJSON(map[string]any{
		"kind": "jobs", "snapshot_at": nil, "graphs_available": true, "entries": []any{},
	})
}

func TestGraphsAreUnavailableWithAShortRetention(t *testing.T) {
	for keep, want := range map[time.Duration]bool{5 * time.Minute: false, 10 * time.Minute: true} {
		client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepCompleted = keep }))
		if got := metricsBody(client, "jobs")["graphs_available"]; got != want {
			t.Errorf("with %s kept, graphs_available is %v, want %v", keep, got, want)
		}
	}
}

func TestASeriesCoversEveryKeptSlot(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 4 }))
	client.TravelTo(slot1015.Add(6 * time.Minute))
	insertSnapshot(t, client, slot1000, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.A", 3, 200)
	insertSnapshot(t, client, slot1005, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1015, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1015, "job", "app/jobs.A", 1, 50)

	client.GetJSON(seriesPath("jobs", "app/jobs.A")).AssertOK().AssertExactJSON(map[string]any{
		"kind": "jobs", "name": "app/jobs.A", "bucket_minutes": 5,
		"points": []any{
			map[string]any{"bucket": "2026-12-19T10:00:00Z", "recorded": true, "throughput": 3, "runtime_ms": 200},
			map[string]any{"bucket": "2026-12-19T10:05:00Z", "recorded": true, "throughput": 0, "runtime_ms": nil},
			map[string]any{"bucket": "2026-12-19T10:10:00Z", "recorded": false, "throughput": 0, "runtime_ms": nil},
			map[string]any{"bucket": "2026-12-19T10:15:00Z", "recorded": true, "throughput": 1, "runtime_ms": 50},
		},
	})
}

func TestAQueueSeriesUsesTheQueuesKind(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 1 }))
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1005, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1005, "queue", "database:default", 4, 90)

	client.GetJSON(seriesPath("queues", "database:default")).AssertOK().AssertExactJSON(map[string]any{
		"kind": "queues", "name": "database:default", "bucket_minutes": 5,
		"points": []any{map[string]any{"bucket": "2026-12-19T10:05:00Z", "recorded": true, "throughput": 4, "runtime_ms": 90}},
	})
}

func TestASeriesForAnUnknownNameIsNotFound(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1005, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1005, "job", "app/jobs.A", 1, 1)

	client.GetJSON(seriesPath("jobs", "app/jobs.Nope")).AssertNotFound()
	client.GetJSON(seriesPath("queues", "app/jobs.A")).AssertNotFound()
}

func TestASeriesWithNoRecordedBucketIsNotFound(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)

	client.GetJSON(seriesPath("jobs", "app/jobs.A")).AssertNotFound()
}

func TestASeriesIgnoresANameOnlyInTrimmedBuckets(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 2 }))
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1000.Add(-time.Hour), "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1000.Add(-time.Hour), "job", "app/jobs.Old", 1, 1)

	client.GetJSON(seriesPath("jobs", "app/jobs.Old")).AssertNotFound()
}

func TestAwkwardNamesNeverError(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1005, "bucket", "", 0, nil)
	seeded := []string{"app/jobs.Send Invoice", "100%", "作业"}
	for _, name := range seeded {
		insertSnapshot(t, client, slot1005, "job", name, 1, 10)
	}

	for _, name := range append(seeded, strings.Repeat("x", 300), "") {
		res := client.GetJSON(seriesPath("jobs", name))
		if slices.Contains(seeded, name) {
			res.AssertOK().AssertJSONPath("name", name)
		} else {
			res.AssertNotFound()
		}
	}
	client.GetJSON("/queue-go/api/metrics/series?kind=jobs").AssertNotFound()
}

func TestAnUnknownKindIsTreatedAsJobs(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1005, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1005, "job", "app/jobs.A", 1, 10)
	insertSnapshot(t, client, slot1005, "queue", "database:default", 1, 10)

	for _, kind := range []string{"", "bogus", "job"} {
		body := metricsBody(client, kind)
		entries := body["entries"].([]any)
		if body["kind"] != "jobs" || len(entries) != 1 || entries[0].(map[string]any)["name"] != "app/jobs.A" {
			t.Errorf("kind %q answered %v, want the jobs list", kind, body)
		}
		client.GetJSON(seriesPath(kind, "app/jobs.A")).AssertOK().AssertJSONPath("kind", "jobs")
	}
}

func TestMetricsSurviveAMissingSnapshotTable(t *testing.T) {
	logs := captureLogs(t)
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	if _, err := db.Exec(client.Context(), "drop table queue_go_snapshots"); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		client.GetJSON("/queue-go/api/metrics?kind=jobs").AssertOK().AssertExactJSON(map[string]any{
			"kind": "jobs", "snapshot_at": nil, "graphs_available": true, "entries": []any{},
		})
		client.GetJSON(seriesPath("jobs", "app/jobs.A")).AssertNotFound()
		stats(client)
	}
	if n := strings.Count(logs.String(), `level=ERROR msg="queuego couldn't read the snapshots"`); n != 1 {
		t.Errorf("the logs report %d failed snapshot reads across six requests, want exactly 1:\n%s", n, logs)
	}
}

func TestMetricsAreBehindTheAccessCheck(t *testing.T) {
	client := newAPIApp(t, queuego.New(), production)

	client.GetJSON("/queue-go/api/metrics?kind=jobs").AssertForbidden()
	client.GetJSON(seriesPath("jobs", "app/jobs.A")).AssertForbidden()
}

func TestAnUnrecordedSlotIsAGapEvenWithARow(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 4 }))
	client.TravelTo(slot1015.Add(6 * time.Minute))
	insertSnapshot(t, client, slot1000, "bucket", "", 0, nil)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.A", 3, 200)
	insertSnapshot(t, client, slot1010, "job", "app/jobs.A", 9, 900)

	client.GetJSON(seriesPath("jobs", "app/jobs.A")).AssertOK().
		AssertJSONPath("points.2.bucket", "2026-12-19T10:10:00Z").
		AssertJSONPath("points.2.recorded", false).
		AssertJSONPath("points.2.throughput", 0).
		AssertJSONPath("points.2.runtime_ms", nil)
}

func TestTheSeriesWindowHasExactEdges(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 4 }))
	client.TravelTo(slot1015.Add(6 * time.Minute))
	before, after := slot1000.Add(-bucketGap), slot1015.Add(bucketGap)
	for _, b := range []time.Time{before, slot1000, slot1015, after} {
		insertSnapshot(t, client, b, "bucket", "", 0, nil)
	}
	insertSnapshot(t, client, before, "job", "app/jobs.Before", 1, 1)
	insertSnapshot(t, client, after, "job", "app/jobs.After", 1, 1)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.Oldest", 4, 40)
	insertSnapshot(t, client, slot1015, "job", "app/jobs.Newest", 5, 50)

	client.GetJSON(seriesPath("jobs", "app/jobs.Before")).AssertNotFound()
	client.GetJSON(seriesPath("jobs", "app/jobs.After")).AssertNotFound()

	oldest := client.GetJSON(seriesPath("jobs", "app/jobs.Oldest")).AssertOK()
	oldest.AssertJSONPath("points.0.bucket", "2026-12-19T10:00:00Z").
		AssertJSONPath("points.0.throughput", 4).
		AssertJSONPath("points.3.bucket", "2026-12-19T10:15:00Z").
		AssertJSONPath("points.3.throughput", 0)
	if n := len(oldest.JSON[map[string]any]()["points"].([]any)); n != 4 {
		t.Errorf("the series has %d points, want 4", n)
	}
	client.GetJSON(seriesPath("jobs", "app/jobs.Newest")).AssertOK().
		AssertJSONPath("points.0.throughput", 0).
		AssertJSONPath("points.3.throughput", 5)
}

const bucketGap = 5 * time.Minute

func TestTheListIsOrderedByByteOrder(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.TravelTo(statsNow)
	insertSnapshot(t, client, slot1000, "bucket", "", 0, nil)
	for _, name := range []string{"a", "C", "B"} {
		insertSnapshot(t, client, slot1000, "job", name, 1, 1)
	}

	var names []string
	for _, e := range metricsBody(client, "jobs")["entries"].([]any) {
		names = append(names, e.(map[string]any)["name"].(string))
	}
	if !slices.Equal(names, []string{"B", "C", "a"}) {
		t.Errorf("the entries are %v, want [B C a]", names)
	}
}

func TestTheListOnlyHoldsTheKeptSlots(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.KeepSnapshots = 4 }))
	client.TravelTo(slot1015.Add(6 * time.Minute))
	before, after := slot1000.Add(-bucketGap), slot1015.Add(bucketGap)
	for _, b := range []time.Time{before, slot1000, after} {
		insertSnapshot(t, client, b, "bucket", "", 0, nil)
	}
	insertSnapshot(t, client, before, "job", "app/jobs.Before", 1, 1)
	insertSnapshot(t, client, after, "job", "app/jobs.After", 1, 1)
	insertSnapshot(t, client, slot1000, "job", "app/jobs.Kept", 2, 2)

	client.GetJSON("/queue-go/api/metrics?kind=jobs").AssertOK().AssertExactJSON(map[string]any{
		"kind": "jobs", "snapshot_at": "2026-12-19T10:05:00Z", "graphs_available": true,
		"entries": []any{map[string]any{"name": "app/jobs.Kept", "throughput": 2, "runtime_ms": 2}},
	})
}
