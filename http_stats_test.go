package queuego_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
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

	body := stats(client)
	if body["jobs_per_minute"] != float64(3) || body["recent_jobs"] != float64(14) || body["failed_jobs"] != float64(2) {
		t.Errorf("the live figures are %v, want 3 per minute, 14 recent and 2 failed", body)
	}
	assertNoSnapshotValues(t, body)
	if n := strings.Count(logs.String(), `level=ERROR msg="queuego couldn't read the snapshots"`); n != 1 {
		t.Errorf("the logs report %d failed snapshot reads, want 1:\n%s", n, &logs)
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
