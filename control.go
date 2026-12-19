package queuego

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

const (
	signalsTable     = "queue_go_signals"
	supervisorsTable = "queue_go_supervisors"
	// liveFor is how long a supervisor's row counts after its last beat.
	liveFor = 15 * time.Second
)

// ErrUnknownSupervisor is returned for a supervisor that is neither configured
// here nor beating.
var ErrUnknownSupervisor = errors.New("unknown supervisor")

// State is whether the workers are running.
type State string

const (
	StateRunning  State = "running"
	StatePaused   State = "paused"
	StateInactive State = "inactive"
)

// SupervisorQueue is one queue a supervisor works.
type SupervisorQueue struct {
	Name    string `json:"name"`
	Slots   int    `json:"slots"`
	Running int    `json:"running"`
}

// SupervisorStatus is what one process last reported about one supervisor.
type SupervisorStatus struct {
	Process, Name, Connection string
	Balance                   Balance
	MaxJobs                   int
	Queues                    []SupervisorQueue
	Paused                    bool
	PauseRequested            bool // set only by Package.Supervisors: a heartbeat doesn't store it
	StartedAt, BeatAt         time.Time
}

// Overview is what the live worker processes report.
type Overview struct {
	State       State
	Paused      bool               // the pause of everything is set
	Supervisors []SupervisorStatus // live rows, ordered by process then name
}

// Pause stops supervisor taking jobs. An empty name pauses everything.
func (p *Package) Pause(ctx context.Context, supervisor string) error {
	name := "pause"
	if supervisor != "" {
		if err := p.checkSupervisor(ctx, supervisor); err != nil {
			return err
		}
		name += ":" + supervisor
	}
	_, err := db.Table(signalsTable).InsertOrIgnore(defaultDatabase(ctx), db.Values{"name": name, "at": date.Now(ctx)})

	return err
}

// Continue lifts the pause of supervisor. An empty name lifts only the pause of
// everything: supervisors paused one by one stay paused. The name isn't
// checked, so the pause of a supervisor since removed can still be lifted.
func (p *Package) Continue(ctx context.Context, supervisor string) error {
	name := "pause"
	if supervisor != "" {
		name += ":" + supervisor
	}
	_, err := db.Table(signalsTable).WhereEq("name", name).Delete(defaultDatabase(ctx))

	return err
}

// Terminate asks every worker process to finish its jobs and exit.
func (p *Package) Terminate(ctx context.Context) error {
	_, err := db.Table(signalsTable).Upsert(defaultDatabase(ctx), []db.Values{{"name": "terminate", "at": date.Now(ctx)}}, []string{"name"}, []string{"at"})

	return err
}

// Supervisors reports the supervisors that are beating now.
func (p *Package) Supervisors(ctx context.Context) (Overview, error) {
	sig, err := (store{}).signals(ctx)
	if err != nil {
		return Overview{}, err
	}
	rows, err := store{}.liveRows(ctx)
	if err != nil {
		return Overview{}, err
	}

	for i := range rows {
		rows[i].PauseRequested = sig.pauseAll || sig.paused[rows[i].Name]
	}

	o := Overview{State: StateInactive, Paused: sig.pauseAll, Supervisors: rows}
	if len(rows) > 0 {
		o.State = StatePaused
		for _, r := range rows {
			if !r.Paused {
				o.State = StateRunning
			}
		}
	}

	return o, nil
}

func (p *Package) checkSupervisor(ctx context.Context, name string) error {
	known := make([]string, 0, len(p.config.Supervisors))
	for _, s := range p.config.Supervisors {
		known = append(known, s.Name)
	}
	if slices.Contains(known, name) {
		return nil
	}
	live, err := db.Table(supervisorsTable).
		WhereEq("name", name).Where("beat_at", ">=", date.Now(ctx).Add(-liveFor)).
		Exists(defaultDatabase(ctx))
	if err != nil {
		return err
	}
	if !live {
		return fmt.Errorf("%w %q: known supervisors are %s", ErrUnknownSupervisor, name, strings.Join(known, ", "))
	}

	return nil
}

type signals struct {
	pauseAll  bool
	paused    map[string]bool
	terminate time.Time // zero when never signalled
}

func (store) signals(ctx context.Context) (signals, error) {
	rows, err := db.Table(signalsTable).Get[struct {
		Name string
		At   time.Time
	}](defaultDatabase(ctx))
	s := signals{paused: map[string]bool{}}
	for _, r := range rows {
		switch {
		case r.Name == "pause":
			s.pauseAll = true
		case r.Name == "terminate":
			s.terminate = r.At
		case strings.HasPrefix(r.Name, "pause:"):
			s.paused[strings.TrimPrefix(r.Name, "pause:")] = true
		}
	}

	return s, err
}

// beat stores each row as given, so beat_at is the caller's clock.
func (store) beat(ctx context.Context, rows []SupervisorStatus) error {
	values := make([]db.Values, 0, len(rows))
	for _, r := range rows {
		queues, err := json.Marshal(append([]SupervisorQueue{}, r.Queues...))
		if err != nil {
			return err
		}
		values = append(values, db.Values{
			"process": r.Process, "name": r.Name, "connection": r.Connection, "balance": string(r.Balance),
			"max_jobs": r.MaxJobs, "queues": string(queues), "paused": r.Paused,
			"started_at": r.StartedAt, "beat_at": r.BeatAt,
		})
	}
	if len(values) == 0 {
		return nil
	}
	_, err := db.Table(supervisorsTable).Upsert(defaultDatabase(ctx), values, []string{"process", "name"},
		[]string{"connection", "balance", "max_jobs", "queues", "paused", "started_at", "beat_at"})

	return err
}

func (store) forgetProcess(ctx context.Context, process string) error {
	_, err := db.Table(supervisorsTable).WhereEq("process", process).Delete(defaultDatabase(ctx))

	return err
}

func (store) liveRows(ctx context.Context) ([]SupervisorStatus, error) {
	rows, err := db.Table(supervisorsTable).
		Where("beat_at", ">=", date.Now(ctx).Add(-liveFor)).
		OrderBy("process").OrderBy("name").
		Get[struct {
		Process, Name, Connection, Balance, Queues string
		MaxJobs                                    int `db:"max_jobs"`
		Paused                                     bool
		StartedAt                                  time.Time `db:"started_at"`
		BeatAt                                     time.Time `db:"beat_at"`
	}](defaultDatabase(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]SupervisorStatus, 0, len(rows))
	for _, r := range rows {
		s := SupervisorStatus{
			Process: r.Process, Name: r.Name, Connection: r.Connection, Balance: Balance(r.Balance),
			MaxJobs: r.MaxJobs, Paused: r.Paused, StartedAt: r.StartedAt, BeatAt: r.BeatAt,
		}
		if err := json.Unmarshal([]byte(r.Queues), &s.Queues); err != nil {
			return nil, fmt.Errorf("supervisor %s/%s has unreadable queues: %w", r.Process, r.Name, err)
		}
		out = append(out, s)
	}

	return out, nil
}
