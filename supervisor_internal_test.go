package queuego

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/web"
)

func newMasterClient(t *testing.T, supervisors ...Supervisor) *laraveltest.Client {
	t.Helper()
	options := AppOptions(New(func(cfg *Config) { cfg.Supervisors = supervisors }))
	options.Logger = slog.New(web.LogHandler(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError})))

	return laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	)
}

func startMaster(t *testing.T, ctx context.Context) *master {
	t.Helper()
	m, err := newMaster(ctx, From(ctx), func(string, queue.Processed, error) {})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

func liveRowsOf(t *testing.T, ctx context.Context) []SupervisorStatus {
	t.Helper()
	rows, err := store{}.liveRows(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func pushOn(t *testing.T, ctx context.Context, queueName string, job any, n int) {
	t.Helper()
	for range n {
		if _, err := queue.OnQueue(queueName).Dispatch(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
}

// resetGate closes the gate for Gated jobs and returns the function that
// opens it.
func resetGate(t *testing.T) func() {
	t.Helper()
	gate := make(chan struct{})
	gated.Lock()
	gated.gate, gated.running, gated.peak = gate, 0, 0
	gated.Unlock()
	opened := false
	open := func() {
		if !opened {
			opened = true
			close(gate)
		}
	}
	t.Cleanup(open)

	return open
}

func waitForRunning(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		gated.Lock()
		running := gated.running
		gated.Unlock()
		if running == n {
			return
		}
	}
	t.Fatalf("%d Gated jobs never ran at once", n)
}

func TestSyncWritesTheHeartbeat(t *testing.T) {
	client := newMasterClient(t,
		Supervisor{Name: "default", Queues: []string{"high", "default"}, Balance: BalanceAuto, MaxJobs: 4},
		Supervisor{Name: "mail"},
	)
	ctx := client.Context()

	m := startMaster(t, ctx)

	rows := liveRowsOf(t, ctx)
	if len(rows) != 2 {
		t.Fatalf("there are %d live rows, want 2", len(rows))
	}
	want := []struct {
		name    string
		balance Balance
		queues  []SupervisorQueue
	}{
		{"default", BalanceAuto, []SupervisorQueue{{Name: "high", Slots: 2}, {Name: "default", Slots: 2}}},
		{"mail", BalanceOff, []SupervisorQueue{{Name: "default"}}},
	}
	for i, r := range rows {
		w := want[i]
		if r.Process != m.name || r.Name != w.name || r.Connection != "database" || r.Balance != w.balance || r.Paused {
			t.Errorf("row %d is %+v, want %s on database with %s for process %s", i, r, w.name, w.balance, m.name)
		}
		if len(r.Queues) != len(w.queues) {
			t.Fatalf("row %d has queues %+v, want %+v", i, r.Queues, w.queues)
		}
		for j := range r.Queues {
			if r.Queues[j] != w.queues[j] {
				t.Errorf("row %d has queues %+v, want %+v", i, r.Queues, w.queues)
			}
		}
	}
}

func TestSyncReportsTerminateOnlyForANewSignal(t *testing.T) {
	client := newMasterClient(t)
	client.FreezeSecond()
	ctx := client.Context()
	if err := From(ctx).Terminate(ctx); err != nil {
		t.Fatal(err)
	}
	m := startMaster(t, ctx)

	if terminate, err := m.sync(ctx); err != nil || terminate {
		t.Fatalf("sync returned %t, %v for the signal before the start, want false", terminate, err)
	}

	client.Travel(time.Second)
	if err := From(ctx).Terminate(ctx); err != nil {
		t.Fatal(err)
	}
	if terminate, err := m.sync(ctx); err != nil || !terminate {
		t.Fatalf("sync returned %t, %v for a new signal, want true", terminate, err)
	}
}

func TestAFailedSyncKeepsTheLastState(t *testing.T) {
	client := newMasterClient(t)
	ctx := client.Context()
	m := startMaster(t, ctx)
	if err := From(ctx).Pause(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.sync(ctx); err != nil {
		t.Fatal(err)
	}
	if err := schema.DropIfExists(ctx, signalsTable); err != nil {
		t.Fatal(err)
	}

	if _, err := m.sync(ctx); err == nil {
		t.Fatal("sync succeeded without the signals table")
	}
	if !m.supervisors[0].paused {
		t.Fatal("the supervisor isn't paused after a failed sync")
	}
}

func TestAutoMovesSlotsToTheBusierQueue(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", Queues: []string{"high", "default"}, Balance: BalanceAuto, MaxJobs: 10})
	ctx := client.Context()
	pushOn(t, ctx, "high", Succeeds{}, 9)
	pushOn(t, ctx, "default", Succeeds{}, 1)
	m := startMaster(t, ctx)

	m.rebalance(ctx)
	if _, err := m.sync(ctx); err != nil {
		t.Fatal(err)
	}

	queues := liveRowsOf(t, ctx)[0].Queues
	if len(queues) != 2 || queues[0] != (SupervisorQueue{Name: "high", Slots: 9}) || queues[1] != (SupervisorQueue{Name: "default", Slots: 1}) {
		t.Fatalf("the queues are %+v, want high 9 and default 1", queues)
	}
}

func TestASupervisorNeverExceedsMaxJobs(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", MaxJobs: 2, Sleep: 10 * time.Millisecond})
	ctx := client.Context()
	open := resetGate(t)
	ids := make([]queue.JobID, 5)
	for i := range ids {
		id, err := queue.Dispatch(ctx, Gated{})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	m := startMaster(t, ctx)

	done := make(chan error, 1)
	go func() { done <- m.run(ctx, true) }()
	waitForRunning(t, 2)
	open()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run didn't return")
	}

	gated.Lock()
	peak := gated.peak
	gated.Unlock()
	if peak != 2 {
		t.Errorf("%d jobs ran at once, want 2", peak)
	}
	for _, id := range ids {
		job, _, _, err := store{}.findJob(ctx, string(id))
		if err != nil || job.Status != StatusCompleted {
			t.Errorf("job %s is %s (%v), want completed", id, job.Status, err)
		}
	}
}

func TestStoppingWaitsForARunningJob(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", Sleep: 10 * time.Millisecond})
	open := resetGate(t)
	id, err := queue.Dispatch(client.Context(), Gated{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(client.Context())
	defer cancel()
	m := startMaster(t, ctx)

	done := make(chan error, 1)
	go func() { done <- m.run(ctx, false) }()
	waitForRunning(t, 1)
	cancel()
	select {
	case err := <-done:
		t.Fatalf("run returned %v while its job was running", err)
	case <-time.After(100 * time.Millisecond):
	}
	open()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run didn't return")
	}

	job, _, _, err := store{}.findJob(client.Context(), string(id))
	if err != nil || job.Status != StatusCompleted {
		t.Fatalf("the job is %s (%v), want completed", job.Status, err)
	}
}

func TestAReserveErrorIsReturnedWhenStoppingOnEmpty(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", Sleep: 10 * time.Millisecond})
	ctx := client.Context()
	if err := schema.DropIfExists(ctx, "jobs"); err != nil {
		t.Fatal(err)
	}
	m := startMaster(t, ctx)

	if err := m.run(ctx, true); err == nil {
		t.Fatal("run returned nil without the jobs table")
	}
}

func TestAutoNeverExceedsMaxJobsAcrossARebalance(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", Queues: []string{"high", "default"}, Balance: BalanceAuto, MaxJobs: 2})
	m := startMaster(t, client.Context())
	s := m.supervisors[0]
	high, low := s.lanes[0], s.lanes[1]
	// high still runs the two jobs of its old share as default gains a new one.
	high.slots, high.taken = 2, 2
	low.slots = 2

	if m.take(s, low) {
		t.Fatal("the default lane took a slot while high runs MaxJobs")
	}
}

func TestAFailedSizeSplitsEvenly(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	client := newMasterClient(t, Supervisor{Name: "default", Queues: []string{"high", "default"}, Balance: BalanceAuto, MaxJobs: 10})
	ctx := client.Context()
	pushOn(t, ctx, "high", Succeeds{}, 9)
	pushOn(t, ctx, "default", Succeeds{}, 1)
	m := startMaster(t, ctx)
	m.rebalance(ctx)
	if err := schema.DropIfExists(ctx, "jobs"); err != nil {
		t.Fatal(err)
	}

	m.rebalance(ctx)

	if high, low := m.supervisors[0].lanes[0].slots, m.supervisors[0].lanes[1].slots; high != 5 || low != 5 {
		t.Fatalf("the slots are high %d and default %d after a failed size, want 5 and 5", high, low)
	}
	if !strings.Contains(logs.String(), `level=ERROR msg="queuego couldn't size a supervisor's queues"`) {
		t.Fatalf("the failed size wasn't logged:\n%s", &logs)
	}
}

func TestALaneHeldBackByMaxJobsWakesWhenASlotIsFreed(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", Queues: []string{"high", "default"}, Balance: BalanceAuto, MaxJobs: 2, Sleep: 10 * time.Millisecond})
	m := startMaster(t, client.Context())
	s := m.supervisors[0]
	high, low := s.lanes[0], s.lanes[1]
	ctx, stop := context.WithCancel(client.Context())
	defer stop()
	m.mu.Lock()
	m.stopWhenEmpty, m.stop = true, stop
	// high has two reserves in flight from its share before a rebalance.
	high.slots, high.taken = 2, 2
	m.mu.Unlock()

	worked := make(chan struct{})
	go func() {
		defer close(worked)
		m.work(ctx, context.WithoutCancel(ctx), s, low)
	}()
	// Let the default lane be refused by the cap and park.
	time.Sleep(50 * time.Millisecond)
	m.release(s, high, true)
	m.release(s, high, true)

	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the run never stopped: the default lane wasn't woken when high freed its slots")
	}
	<-worked
}

func TestADrainingProcessStaysListed(t *testing.T) {
	client := newMasterClient(t, Supervisor{Name: "default", Balance: BalanceSimple, Sleep: 10 * time.Millisecond})
	client.FreezeSecond()
	open := resetGate(t)
	if _, err := queue.Dispatch(client.Context(), Gated{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(client.Context())
	defer cancel()
	m := startMaster(t, ctx)

	done := make(chan error, 1)
	go func() { done <- m.run(ctx, false) }()
	waitForRunning(t, 1)
	cancel()
	drained := SupervisorQueue{Name: "default", Running: 1}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if rows := liveRowsOf(t, client.Context()); len(rows) == 1 && rows[0].Queues[0] == drained {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stopping process never reported %+v: %+v", drained, liveRowsOf(t, client.Context()))
		}
	}

	client.Travel(liveFor + time.Second)
	if err := m.drainBeat(context.WithoutCancel(ctx)); err != nil {
		t.Fatal(err)
	}
	if rows := liveRowsOf(t, client.Context()); len(rows) != 1 || rows[0].Queues[0] != drained {
		t.Fatalf("the live rows are %+v while the job runs, want default with %+v", rows, drained)
	}

	open()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run didn't return")
	}
	if rows := liveRowsOf(t, client.Context()); len(rows) != 0 {
		t.Fatalf("the rows %+v are left after run returned", rows)
	}
}
