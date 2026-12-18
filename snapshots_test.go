package queuego_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func newSnapshotApp(t *testing.T) *laraveltest.Client {
	return newApp(t, laraveltest.Env(map[string]string{"QUEUE_GO_KEEP_COMPLETED": "60"}))
}

func TestTheSnapshotCommandReportsItsCount(t *testing.T) {
	client := newSnapshotApp(t)
	client.TravelTo(time.Date(2026, 12, 19, 12, 2, 0, 0, time.UTC))

	client.Command("queue-go:snapshot").AssertSuccessful().AssertOutputContains("Recorded 11 snapshots.")
	client.Command("queue-go:snapshot").AssertSuccessful().AssertOutputContains("Recorded 0 snapshots.")
	client.Travel(4 * time.Minute)
	client.Command("queue-go:snapshot").AssertSuccessful().AssertOutputContains("Recorded 1 snapshot.")
}

func TestClearingTheMetricsDeletesEverySnapshot(t *testing.T) {
	client := newSnapshotApp(t)
	ctx := client.Context()

	client.Command("queue-go:snapshot").AssertSuccessful()
	before, err := db.Table("queue_go_snapshots").Pluck[string](ctx, "kind")
	if err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 {
		t.Fatal("the snapshot recorded nothing to clear")
	}

	client.Command("queue-go:clear-metrics").AssertSuccessful().AssertOutputContains("Cleared the metrics.")

	after, err := db.Table("queue_go_snapshots").Pluck[string](ctx, "kind")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 0 {
		t.Fatalf("%d snapshots are left", len(after))
	}
}

func TestTheSnapshotScheduleIsRegistered(t *testing.T) {
	client := newSnapshotApp(t)

	client.Command("schedule:list").AssertSuccessful().
		AssertOutputContains("queue-go-snapshot").
		AssertOutputContains("* * * * *")
}
