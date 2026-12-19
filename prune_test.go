package queuego

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"
)

func TestPruneRemovesOldRowsAndKeepsRecentOnes(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	now := client.Now()

	seed := func(id string, status Status, age time.Duration) {
		t.Helper()
		row := newRow(jobPayload{ID: id, Name: "app/jobs.Send"}, "database", "default", now.Add(-age))
		row["status"] = string(status)
		if status == StatusCompleted || status == StatusFailed {
			row["finished_at"] = now.Add(-age)
		}
		if _, err := db.Table(jobsTable).Upsert(ctx, []db.Values{row}, []string{"id"}, nil); err != nil {
			t.Fatal(err)
		}
		if err := db.Table(attemptsTable).Insert(ctx, db.Values{
			"job_id": id, "number": 1, "started_at": now, "duration_ms": 1, "outcome": "succeeded", "error": "",
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed("completed-old", StatusCompleted, 61*time.Minute)
	seed("completed-new", StatusCompleted, 59*time.Minute)
	seed("failed-old", StatusFailed, 8*24*time.Hour)
	seed("failed-new", StatusFailed, 6*24*time.Hour)
	seed("pending-old", StatusPending, 8*24*time.Hour)
	seed("delayed-old", StatusDelayed, 8*24*time.Hour)
	seed("running-old", StatusRunning, 8*24*time.Hour)
	seed("running-new", StatusRunning, 6*24*time.Hour)
	seed("unfinished-completed-old", StatusCompleted, 61*time.Minute)
	seed("delayed-waiting", StatusDelayed, 8*24*time.Hour)
	if _, err := db.Table(jobsTable).WhereEq("id", "delayed-waiting").Update(ctx, db.Values{"available_at": now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table(jobsTable).WhereEq("id", "unfinished-completed-old").Update(ctx, db.Values{"finished_at": nil}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table(attemptsTable).Insert(ctx, db.Values{
		"job_id": "orphan", "number": 1, "started_at": now, "duration_ms": 1, "outcome": "succeeded", "error": "",
	}); err != nil {
		t.Fatal(err)
	}

	deleted, err := From(ctx).Prune(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 6 {
		t.Fatalf("deleted %d jobs, want 6", deleted)
	}

	wantKept := []string{"completed-new", "delayed-waiting", "failed-new", "running-new"}
	for _, table := range []struct{ name, column string }{{jobsTable, "id"}, {attemptsTable, "job_id"}} {
		ids, err := db.Table(table.name).OrderBy(table.column).Pluck[string](ctx, table.column)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids, wantKept) {
			t.Fatalf("%s keeps %v, want %v", table.name, ids, wantKept)
		}
	}
}

func TestThePruneCommandReportsItsCount(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	push(t, ctx, "old", 0)
	client.Travel(8 * 24 * time.Hour)

	client.Command("queue-go:prune").AssertSuccessful().AssertOutputContains("Deleted 1 jobs.")
}

func TestPruneRemovesDeadSupervisorRows(t *testing.T) {
	client := newStoreClient(t)
	ctx := client.Context()
	now := client.Now()
	for process, age := range map[string]time.Duration{"dead": 61 * time.Second, "slow": 30 * time.Second} {
		if err := (store{}).beat(ctx, []SupervisorStatus{status(process, "default", now.Add(-age), false)}); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := From(ctx).Prune(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 0 {
		t.Fatalf("deleted %d jobs, want 0", deleted)
	}
	processes, err := db.Table(supervisorsTable).Pluck[string](ctx, "process")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(processes, []string{"slow"}) {
		t.Fatalf("rows left for %v, want only slow", processes)
	}
}
