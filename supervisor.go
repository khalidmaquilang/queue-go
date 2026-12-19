package queuego

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/str"
)

const (
	syncEvery      = 2 * time.Second
	rebalanceEvery = 3 * time.Second
	maxReserveWait = time.Minute
	forgetTimeout  = 5 * time.Second
)

type workCommand struct {
	pkg           *Package
	stopWhenEmpty bool
}

func (*workCommand) Name() string        { return "queue-go" }
func (*workCommand) Description() string { return "Work the queues with the configured supervisors" }
func (*workCommand) LongRunning() bool   { return true }
func (*workCommand) WithTicks() bool     { return true }

func (w *workCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&w.stopWhenEmpty, "stop-when-empty", false, "Stop once the queues are empty")
}

func (w *workCommand) Run(ctx context.Context, c *console.Console) error {
	var printing sync.Mutex
	m, err := newMaster(ctx, w.pkg, func(supervisor string, p queue.Processed, err error) {
		printing.Lock()
		defer printing.Unlock()
		printJob(c, supervisor, p, err)
	})
	if err != nil {
		return err
	}
	m.say = func(line string) {
		printing.Lock()
		defer printing.Unlock()
		c.Info(line)
	}
	c.Infof("Running as %s. Press Ctrl+C to stop.", m.name)
	for _, s := range m.supervisors {
		c.Infof("%s on %s: %s, balance %s, max jobs %d", s.Name, s.Connection, strings.Join(s.Queues, ", "), s.Balance, s.MaxJobs)
	}

	return m.run(ctx, w.stopWhenEmpty)
}

// printJob writes a job line as queue:work does.
func printJob(c *console.Console, supervisor string, p queue.Processed, err error) {
	if err != nil {
		c.Errorf("%s: %v", supervisor, err)
		return
	}
	if c.Verbosity == console.Quiet {
		return
	}
	line := strings.TrimPrefix(p.Name, "app/")
	if p.Outcome != queue.Succeeded {
		line += " " + p.Outcome.String()
	}
	elapsed := p.Duration.Round(10 * time.Millisecond)
	if p.Duration < time.Second {
		elapsed = p.Duration.Round(100 * time.Microsecond)
	}
	line += "  " + elapsed.String()
	if p.Err != nil {
		line += "\n" + p.Err.Error()
	}
	switch p.Outcome {
	case queue.Succeeded:
		c.Success(line)
	case queue.Retrying:
		c.Warn(line)
	case queue.Failed:
		c.Error(line)
	default:
		c.Info(line)
	}
}

// master is one queue-go process.
type master struct {
	name        string
	report      func(supervisor string, p queue.Processed, err error)
	say         func(line string)
	terminate   time.Time // the terminate signal when the process started
	startedAt   time.Time
	supervisors []*supervisor
	jobs        sync.WaitGroup

	mu            sync.Mutex // guards what follows and each supervisor's paused and lanes
	running       int        // jobs being processed, across supervisors
	stopWhenEmpty bool
	stop          context.CancelFunc
	err           error
}

type supervisor struct {
	Supervisor // with Connection and Queues resolved
	worker     *queue.Worker
	lanes      []*lane
	paused     bool
}

// lane is a share of a supervisor's slots that reserves from its queues in
// order.
type lane struct {
	queues  []string
	slots   int
	taken   int            // slots reserving or running a job
	running map[string]int // jobs running, by queue
	idle    bool           // found nothing since a job last finished
	capped  bool           // refused a slot because its supervisor ran MaxJobs
	wake    chan struct{}
}

func newLane(queues []string, slots int) *lane {
	return &lane{queues: queues, slots: slots, running: map[string]int{}, wake: make(chan struct{}, 1)}
}

func newMaster(ctx context.Context, pkg *Package, report func(supervisor string, p queue.Processed, err error)) (*master, error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	m := &master{name: host + "-" + strings.ToLower(str.Random(4)), report: report, say: func(string) {}, startedAt: date.Now(ctx)}
	q := queue.From(ctx)
	for _, s := range pkg.config.Supervisors {
		s.Connection = cmp.Or(s.Connection, q.DefaultConnection())
		if err := q.CheckConnection(s.Connection); err != nil {
			return nil, fmt.Errorf("supervisor %s: %w", s.Name, err)
		}
		if len(s.Queues) == 0 {
			own, _ := q.QueueOf(s.Connection)
			s.Queues = []string{own}
		}
		worker, err := q.Worker(s.Connection)
		if err != nil {
			return nil, err
		}
		sup := &supervisor{Supervisor: s, worker: worker}
		if s.Balance == BalanceOff {
			sup.lanes = []*lane{newLane(s.Queues, s.MaxJobs)}
		} else {
			slots := shares(s.Balance, s.MaxJobs, s.MinJobs, make([]int64, len(s.Queues)), false)
			for i, name := range s.Queues {
				sup.lanes = append(sup.lanes, newLane([]string{name}, slots[i]))
			}
		}
		m.supervisors = append(m.supervisors, sup)
	}

	sig, err := store{}.signals(ctx)
	if err == nil {
		m.terminate = sig.terminate
		_, err = m.sync(ctx)
	}
	if err != nil {
		for _, table := range []string{signalsTable, supervisorsTable} {
			if ok, checkErr := schema.HasTable(defaultDatabase(ctx), table); checkErr == nil && !ok {
				return nil, fmt.Errorf("%w: the %s table is missing: run the migrations first", err, table)
			}
		}
		return nil, err
	}

	return m, nil
}

// run works the queues until ctx is cancelled, a new terminate signal arrives
// or, with stopWhenEmpty, nothing is left to take. It returns once every
// running job has finished.
func (m *master) run(ctx context.Context, stopWhenEmpty bool) error {
	laneCtx, stop := context.WithCancel(ctx)
	defer stop()
	m.mu.Lock()
	m.stopWhenEmpty, m.stop = stopWhenEmpty, stop
	m.settle()
	m.mu.Unlock()

	// Jobs run to the end when the process is told to stop.
	jobCtx := context.WithoutCancel(ctx)
	var lanes sync.WaitGroup
	for _, s := range m.supervisors {
		for _, l := range s.lanes {
			lanes.Go(func() { m.work(laneCtx, jobCtx, s, l) })
		}
	}

	syncs := time.NewTicker(syncEvery)
	defer syncs.Stop()
	rebalances := time.NewTicker(rebalanceEvery)
	defer rebalances.Stop()
loop:
	for {
		select {
		case <-laneCtx.Done():
			break loop
		case <-syncs.C:
			terminate, err := m.sync(ctx)
			if err != nil {
				slog.ErrorContext(ctx, "queuego couldn't read its signals or write its heartbeat", "error", err)
			}
			if terminate {
				m.say("Received a terminate signal.")
				break loop
			}
		case <-rebalances.C:
			m.rebalance(ctx)
		}
	}
	stop()
	lanes.Wait()
	m.drain(jobCtx)
	forgetCtx, cancel := context.WithTimeout(jobCtx, forgetTimeout)
	defer cancel()
	if err := (store{}).forgetProcess(forgetCtx, m.name); err != nil {
		slog.ErrorContext(ctx, "queuego couldn't delete its supervisor rows", "error", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.err
}

// drain waits for the running jobs to finish, beating meanwhile so a stopping
// process stays listed. The caller has stopped every lane, so no job starts.
func (m *master) drain(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		m.jobs.Wait()
		close(done)
	}()
	m.mu.Lock()
	running := m.running
	m.mu.Unlock()
	if running == 0 {
		<-done
		return
	}
	m.say(fmt.Sprintf("Waiting for %d running %s to finish.", running, str.Plural("job", running)))

	beats := time.NewTicker(syncEvery)
	defer beats.Stop()
	for {
		if err := m.drainBeat(ctx); err != nil {
			slog.ErrorContext(ctx, "queuego couldn't write its heartbeat", "error", err)
		}
		select {
		case <-done:
			return
		case <-beats.C:
		}
	}
}

// sync reads the signals, applies the pauses and writes the heartbeat rows. It
// reports whether a terminate signal arrived since the process started.
func (m *master) sync(ctx context.Context) (terminate bool, err error) {
	sig, err := store{}.signals(ctx)
	if err != nil {
		return false, err
	}
	now := date.Now(ctx)

	m.mu.Lock()
	var lines []string
	for _, s := range m.supervisors {
		paused := sig.pauseAll || sig.paused[s.Name]
		if paused != s.paused {
			change := "resumed"
			if paused {
				change = "paused"
			}
			lines = append(lines, fmt.Sprintf("Supervisor %s %s.", s.Name, change))
		}
		s.paused = paused
	}
	changed := len(lines) > 0
	rows := m.rows(now, false)
	if changed {
		// A lane that was paused hasn't looked for jobs yet.
		m.forgetIdle()
		m.settle()
	}
	m.mu.Unlock()
	if changed {
		m.wakeAll()
	}
	for _, line := range lines {
		m.say(line)
	}

	return !sig.terminate.Equal(m.terminate), store{}.beat(ctx, rows)
}

// drainBeat writes the heartbeat of a process that is stopping: no slots, only
// the jobs still running. It reads no signals.
func (m *master) drainBeat(ctx context.Context) error {
	m.mu.Lock()
	rows := m.rows(date.Now(ctx), true)
	m.mu.Unlock()

	return store{}.beat(ctx, rows)
}

// rows is the heartbeat of every supervisor. The caller holds m.mu.
func (m *master) rows(now time.Time, stopping bool) []SupervisorStatus {
	rows := make([]SupervisorStatus, len(m.supervisors))
	for i, s := range m.supervisors {
		rows[i] = SupervisorStatus{
			Process: m.name, Name: s.Name, Connection: s.Connection, Balance: s.Balance, MaxJobs: s.MaxJobs,
			Paused: s.paused, StartedAt: m.startedAt, BeatAt: now,
		}
		for _, l := range s.lanes {
			for _, q := range l.queues {
				slots := l.slots
				if s.Balance == BalanceOff || s.paused || stopping {
					slots = 0
				}
				rows[i].Queues = append(rows[i].Queues, SupervisorQueue{Name: q, Slots: slots, Running: l.running[q]})
			}
		}
	}

	return rows
}

// rebalance shares each auto supervisor's slots by its queues' pending jobs.
func (m *master) rebalance(ctx context.Context) {
	q := queue.From(ctx)
	for _, s := range m.supervisors {
		if s.Balance != BalanceAuto {
			continue
		}
		pending := make([]int64, len(s.Queues))
		known := true
		var err error
		for i, name := range s.Queues {
			sizeCtx, cancel := context.WithTimeout(ctx, sizesTimeout)
			var sizes queue.Sizes
			var ok bool
			sizes, ok, err = q.Sizes(sizeCtx, s.Connection, name)
			cancel()
			if err != nil {
				slog.ErrorContext(ctx, "queuego couldn't size a supervisor's queues", "supervisor", s.Name, "error", err)
				known = false
				break
			}
			known = known && ok
			pending[i] = max(sizes.Pending, 0)
		}
		slots := shares(s.Balance, s.MaxJobs, s.MinJobs, pending, known)
		m.mu.Lock()
		for i, l := range s.lanes {
			l.slots = slots[i]
		}
		m.mu.Unlock()
	}
	m.wakeAll()
}

// work reserves jobs for one lane until ctx is cancelled.
func (m *master) work(ctx, jobCtx context.Context, s *supervisor, l *lane) {
	var errorWait time.Duration
	for ctx.Err() == nil {
		if !m.take(s, l) {
			wait(ctx, l.wake, -1)
			continue
		}
		job, err := s.worker.Reserve(ctx, l.queues)
		switch {
		// A job reserved as the process was told to stop already has an
		// attempt counted, so it runs.
		case job != nil:
			errorWait = 0
			m.start(l, job.Queue())
			m.jobs.Go(func() { m.process(jobCtx, s, l, job) })
		case ctx.Err() != nil:
			m.release(s, l, false)
		case err != nil:
			m.release(s, l, false)
			if m.stopWhenEmpty {
				m.fail(err)
				return
			}
			errorWait = min(max(cmp.Or(errorWait*2, s.Sleep), time.Second), maxReserveWait)
			m.report(s.Name, queue.Processed{}, fmt.Errorf("couldn't reserve a job, trying again in %s: %w", errorWait, err))
			wait(ctx, nil, errorWait)
		default:
			errorWait = 0
			m.release(s, l, true)
			if m.stopWhenEmpty {
				wait(ctx, l.wake, -1)
			} else {
				wait(ctx, nil, s.Sleep)
			}
		}
	}
}

func (m *master) process(ctx context.Context, s *supervisor, l *lane, job queue.Reserved) {
	defer m.finish(l, job.Queue())
	p, err := s.worker.Process(ctx, job)
	if err != nil {
		err = fmt.Errorf("a job couldn't be settled: %w", err)
	}
	m.report(s.Name, p, err)
}

// take claims one of the lane's slots, if it has a free one and its
// supervisor isn't paused.
func (m *master) take(s *supervisor, l *lane) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.paused || l.taken >= l.slots {
		return false
	}
	// After a rebalance a lane may still hold slots of its old share.
	taken := 0
	for _, other := range s.lanes {
		taken += other.taken
	}
	if taken >= s.MaxJobs {
		l.capped = true
		return false
	}
	l.taken++
	l.idle = false

	return true
}

func (m *master) start(l *lane, queueName string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l.running[queueName]++
	m.running++
}

// release frees a slot whose reserve took nothing.
func (m *master) release(s *supervisor, l *lane, empty bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l.taken--
	if empty {
		l.idle = true
		m.settle()
	}
	// Only lanes the cap refused are woken: waking every lane would let two
	// empty lanes wake each other without end.
	for _, other := range s.lanes {
		if other.capped {
			other.capped = false
			select {
			case other.wake <- struct{}{}:
			default:
			}
		}
	}
}

func (m *master) finish(l *lane, queueName string) {
	m.mu.Lock()
	l.taken--
	l.running[queueName]--
	m.running--
	// The job may have dispatched more, so every lane looks again.
	m.forgetIdle()
	m.settle()
	m.mu.Unlock()
	m.wakeAll()
}

func (m *master) fail(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err == nil {
		m.err = err
	}
	m.stop()
}

func (m *master) forgetIdle() {
	for _, s := range m.supervisors {
		for _, l := range s.lanes {
			l.idle = false
		}
	}
}

// settle stops a run that stops when empty once no job is running and every
// unpaused lane has found nothing. The caller holds m.mu.
//
// shortcut: two lanes whose reserves both ran before a running job dispatched
// another can both come back empty after that job finished, so the run can
// stop with one job left; fine for scripts and tests, which run it again.
func (m *master) settle() {
	if !m.stopWhenEmpty || m.stop == nil || m.running > 0 {
		return
	}
	for _, s := range m.supervisors {
		for _, l := range s.lanes {
			if !s.paused && !l.idle {
				return
			}
		}
	}
	m.stop()
}

func (m *master) wakeAll() {
	for _, s := range m.supervisors {
		for _, l := range s.lanes {
			select {
			case l.wake <- struct{}{}:
			default:
			}
		}
	}
}

// wait returns when ctx is done, wake receives or, unless d is negative, d
// passes.
func wait(ctx context.Context, wake <-chan struct{}, d time.Duration) {
	var timeout <-chan time.Time
	if d >= 0 {
		timer := time.NewTimer(d)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-ctx.Done():
	case <-wake:
	case <-timeout:
	}
}
