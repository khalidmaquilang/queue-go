package queuego

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
)

func newControlClient(t *testing.T, supervisors ...Supervisor) *laraveltest.Client {
	t.Helper()

	return controlClientIn(t, "local", supervisors...)
}

func controlClientIn(t *testing.T, env string, supervisors ...Supervisor) *laraveltest.Client {
	t.Helper()
	pkg := New(func(cfg *Config) { cfg.Supervisors = supervisors })
	client := laraveltest.New(t, AppOptions(pkg),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_ENV": env, "APP_URL": "http://example.com"}),
		laraveltest.RefreshDatabase,
	)
	client.FreezeSecond()

	return client
}

func TestPauseAndContinueEverything(t *testing.T) {
	client := newControlClient(t)
	ctx := client.Context()
	pkg := From(ctx)
	pauseAll := func() bool {
		t.Helper()
		s, err := store{}.signals(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return s.pauseAll
	}

	for range 2 {
		if err := pkg.Pause(ctx, ""); err != nil {
			t.Fatal(err)
		}
	}
	if !pauseAll() {
		t.Fatal("everything isn't paused")
	}
	for range 2 {
		if err := pkg.Continue(ctx, ""); err != nil {
			t.Fatal(err)
		}
	}
	if pauseAll() {
		t.Fatal("everything is still paused")
	}
}

func TestPauseOneSupervisor(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"}, Supervisor{Name: "mail"})
	ctx := client.Context()
	pkg := From(ctx)
	if err := pkg.Pause(ctx, "mail"); err != nil {
		t.Fatal(err)
	}
	s, _ := store{}.signals(ctx)
	if !s.paused["mail"] || s.paused["default"] {
		t.Fatalf("paused is %v, want only mail", s.paused)
	}

	if err := pkg.Continue(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if s, _ = (store{}).signals(ctx); !s.paused["mail"] {
		t.Fatal("continuing everything lifted the pause of mail")
	}
	if err := pkg.Continue(ctx, "mail"); err != nil {
		t.Fatal(err)
	}
	if s, _ = (store{}).signals(ctx); s.paused["mail"] {
		t.Fatal("mail is still paused")
	}
}

func TestPausingAnUnknownSupervisorFails(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"})
	ctx := client.Context()
	pkg := From(ctx)

	err := pkg.Pause(ctx, "defualt")
	if !errors.Is(err, ErrUnknownSupervisor) || !strings.Contains(err.Error(), "default") {
		t.Fatalf("error is %v, want an unknown supervisor error naming default", err)
	}
	beat(t, ctx, status("old", "gone", client.Now().Add(-16*time.Second), false))
	if err := pkg.Pause(ctx, "gone"); !errors.Is(err, ErrUnknownSupervisor) {
		t.Fatalf("error is %v, want a supervisor beaten 16 seconds ago to be unknown", err)
	}
	if s, _ := (store{}).signals(ctx); len(s.paused) != 0 {
		t.Fatalf("stored %v", s.paused)
	}

	beat(t, ctx, status("web-1", "elsewhere", client.Now(), false))
	if err := pkg.Pause(ctx, "elsewhere"); err != nil {
		t.Fatalf("a supervisor that is beating was refused: %v", err)
	}
}

func TestContinueLiftsThePauseOfASupervisorThatIsGone(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"})
	ctx := client.Context()
	pkg := From(ctx)
	beat(t, ctx, status("web-1", "removed", client.Now(), false))
	if err := pkg.Pause(ctx, "removed"); err != nil {
		t.Fatal(err)
	}
	client.Travel(liveFor + time.Second)

	if err := pkg.Continue(ctx, "removed"); err != nil {
		t.Fatalf("continuing a supervisor that is no longer running failed: %v", err)
	}
	if s := signalsOf(t, client); len(s.paused) != 0 {
		t.Fatalf("paused is still %v", s.paused)
	}
}

func TestTerminateChangesTheSignal(t *testing.T) {
	client := newControlClient(t)
	ctx := client.Context()
	pkg := From(ctx)
	if s, _ := (store{}).signals(ctx); !s.terminate.IsZero() {
		t.Fatalf("terminate is %v before any signal", s.terminate)
	}

	at := client.Now()
	for i := range 2 {
		client.TravelTo(at.Add(time.Duration(i) * time.Second))
		if err := pkg.Terminate(ctx); err != nil {
			t.Fatal(err)
		}
		if s, _ := (store{}).signals(ctx); !s.terminate.Equal(at.Add(time.Duration(i) * time.Second)) {
			t.Fatalf("terminate is %v, want %v", s.terminate, at.Add(time.Duration(i)*time.Second))
		}
	}
}

func status(process, name string, at time.Time, paused bool) SupervisorStatus {
	return SupervisorStatus{
		Process: process, Name: name, Connection: "database", Balance: BalanceOff, MaxJobs: 2,
		Queues: []SupervisorQueue{{Name: "default", Slots: 2, Running: 1}}, Paused: paused, StartedAt: at, BeatAt: at,
	}
}

func beat(t *testing.T, ctx context.Context, rows ...SupervisorStatus) {
	t.Helper()
	if err := (store{}).beat(ctx, rows); err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorsOverview(t *testing.T) {
	client := newControlClient(t)
	ctx := client.Context()
	pkg := From(ctx)
	now := client.Now()
	overview := func() Overview {
		t.Helper()
		o, err := pkg.Supervisors(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return o
	}

	if o := overview(); o.State != StateInactive || len(o.Supervisors) != 0 {
		t.Fatalf("overview is %+v, want inactive", o)
	}

	beat(t, ctx, status("web-2", "default", now, false), status("web-1", "default", now, false))
	o := overview()
	if o.State != StateRunning || len(o.Supervisors) != 2 || o.Supervisors[0].Process != "web-1" || o.Supervisors[1].Process != "web-2" {
		t.Fatalf("overview is %+v, want running with web-1 then web-2", o)
	}
	if q := o.Supervisors[0].Queues; len(q) != 1 || q[0] != (SupervisorQueue{Name: "default", Slots: 2, Running: 1}) {
		t.Fatalf("queues are %+v", q)
	}

	beat(t, ctx, status("web-2", "default", now, true))
	if o := overview(); o.State != StateRunning {
		t.Fatalf("state is %q, want running while one row isn't paused", o.State)
	}
	beat(t, ctx, status("web-2", "default", now, true), status("web-1", "default", now, true))
	if o := overview(); o.State != StatePaused {
		t.Fatalf("state is %q, want paused", o.State)
	}

	if o := overview(); o.Paused {
		t.Fatal("pause of everything reported before it is set")
	}
	if err := pkg.Pause(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if o := overview(); !o.Paused {
		t.Fatal("pause of everything isn't reported")
	}

	beat(t, ctx, status("old", "default", now.Add(-16*time.Second), false))
	if o := overview(); len(o.Supervisors) != 2 {
		t.Fatalf("lists %d rows, want the 2 live ones", len(o.Supervisors))
	}

	if err := (store{}).forgetProcess(ctx, "web-1"); err != nil {
		t.Fatal(err)
	}
	if o := overview(); len(o.Supervisors) != 1 || o.Supervisors[0].Process != "web-2" {
		t.Fatalf("overview is %+v, want only web-2", o)
	}
}

func signalsOf(t *testing.T, client *laraveltest.Client) signals {
	t.Helper()
	s, err := store{}.signals(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestTheStatusCommand(t *testing.T) {
	client := newControlClient(t)
	client.Command("queue-go:status").AssertFailed().AssertOutputContains("inactive")

	simple := status("web-2", "mail", client.Now(), false)
	simple.Balance, simple.Queues = BalanceSimple, []SupervisorQueue{{Name: "mail", Slots: 2, Running: 1}}
	beat(t, client.Context(), status("web-1", "default", client.Now(), false), simple)
	client.Command("queue-go:status").AssertSuccessful().
		AssertOutputContains("Status").AssertOutputContains("web-1").
		AssertOutputContains("default 1").AssertOutputMissing("default 1/").AssertOutputContains("mail 1/2").
		AssertOutputMissing("paused")

	beat(t, client.Context(), status("web-1", "default", client.Now(), true))
	client.Command("queue-go:status").AssertSuccessful().
		AssertOutputContains("paused").AssertOutputMissing("default 1").AssertOutputContains("mail 1/2")
}

func TestThePauseContinueAndTerminateCommands(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"})

	client.Command("queue-go:pause").AssertSuccessful()
	if !signalsOf(t, client).pauseAll {
		t.Fatal("everything isn't paused")
	}
	client.Command("queue-go:continue").AssertSuccessful()
	if signalsOf(t, client).pauseAll {
		t.Fatal("everything is still paused")
	}

	client.Command("queue-go:pause default").AssertSuccessful()
	if !signalsOf(t, client).paused["default"] {
		t.Fatal("default isn't paused")
	}
	client.Command("queue-go:continue default").AssertSuccessful()
	if signalsOf(t, client).paused["default"] {
		t.Fatal("default is still paused")
	}
	client.Command("queue-go:pause defualt").AssertFailed().AssertErrorOutputContains("unknown supervisor")
	client.Command("queue-go:continue defualt").AssertSuccessful()
	if s := signalsOf(t, client); s.pauseAll || len(s.paused) != 0 {
		t.Fatalf("continuing an unknown supervisor changed the signals: %+v", s)
	}

	client.Command("queue-go:terminate").AssertSuccessful()
	if signalsOf(t, client).terminate.IsZero() {
		t.Fatal("terminate wasn't signalled")
	}
}
