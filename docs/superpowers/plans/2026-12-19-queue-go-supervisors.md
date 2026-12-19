# Supervisors Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give queue-go its own long-running `queue-go` worker command with supervisors declared in config, balancing, pause/continue/terminate and status on the command line and the dashboard.

**Architecture:** One process runs every configured supervisor as a pool of goroutines over the framework's public `queue.Worker.Reserve` and `Worker.Process`. Two new tables in the application's default database carry signals (pause, terminate) and heartbeat rows; every process reads and writes them every two seconds. Commands, HTTP handlers and the dashboard are thin layers over four new `*Package` methods.

**Tech Stack:** Go, `go.laravel.com` v0.4.0 (`queue`, `db`, `schema`, `console`, `web`, `laraveltest`), React + TypeScript + Tailwind in `frontend/`, built into `dist/` with `npm run build`.

**Spec:** `docs/superpowers/specs/2026-12-19-queue-go-supervisors-design.md`. Read it first; this plan argues from it.

## Global Constraints

- All paths are relative to the `queuego/` module root. Branch: `feature/supervisors`.
- Never guess framework APIs: read the sources and docs under `go list -m -f '{{.Dir}}' go.laravel.com`.
- `Register` may run more than once on one value, so assign, never append.
- Every query on the new tables runs through `defaultDatabase(ctx)` (`connections.go`), as the other stores do.
- Tests build applications through `newApp` / `AppOptions`; follow `alerts_test.go` and `tracking_test.go`.
- Comments only for a non-obvious why. `gofmt -w .` and `go vet ./...` clean before each commit.
- `queue:work` is never invoked by product code.
- Intervals from the spec: signals and heartbeat every 2s; rebalance every 3s; a row is live for 15s; prune deletes rows older than 1 minute; default `Sleep` 3s.
- One addition to the spec: `queue-go` takes `--stop-when-empty`, as `queue:work` does. Tests need it and draining from cron is a real use.

## Review Focus

1. **Pausing twice.** `Pause` when the row already exists must succeed, not hit the primary key. Test in Task 2.
2. **A mistyped supervisor name.** `Pause(ctx, "defualt")` must fail naming the known supervisors, not silently store a pause nobody obeys. Test in Task 2.
3. **Starting before `migrate`.** `queue-go` with the new tables missing must stop at once with an error that names the migration, not work jobs while unable to see a pause. Test in Task 5.
4. **The database going away mid-run.** A failed two-second sync is logged, the workers keep their last paused state and slots, and the next sync recovers. Test in Task 5.
5. **The queue backend failing.** A reserve error backs off and retries without exiting; with `--stop-when-empty` it is returned. Test in Task 5.

---

### Task 1: Supervisor config

**Files:**
- Modify: `config.go`, `config_test.go`

**Interfaces:**
- Produces:

```go
type Balance string

const (
	BalanceOff    Balance = "off"
	BalanceSimple Balance = "simple"
	BalanceAuto   Balance = "auto"
)

type Supervisor struct {
	Name       string
	Connection string        // "" means the default queue connection
	Queues     []string      // nil means the connection's default queue
	Balance    Balance
	MaxJobs    int
	MinJobs    int
	Sleep      time.Duration
}

// on Config:
Supervisors []Supervisor
```

- After `readConfig`, `cfg.Supervisors` is never empty and every entry has `Balance`, `MaxJobs`, `MinJobs` and `Sleep` filled in. `Connection` and `Queues` may still be empty; Task 5 resolves them.

- [ ] **Step 1: Write the failing tests** in `config_test.go`:
  - `TestSupervisorDefaults`: no configure function gives exactly `[]Supervisor{{Name: "default", Balance: BalanceOff, MaxJobs: 1, MinJobs: 1, Sleep: 3 * time.Second}}`.
  - `TestTheDefaultSupervisorReadsMaxJobs`: `QUEUE_GO_MAX_JOBS=8` gives `MaxJobs` 8. The variable is ignored when `Supervisors` is set in code.
  - `TestSupervisorZeroValuesAreFilledIn`: `{Name: "mail"}` becomes off / 1 / 1 / 3s.
  - `TestABadSupervisorStopsTheApplication`, table-driven, each case failing startup with an error naming the supervisor: empty name; name `"a b"` (only letters, digits, `-`, `_`); two with the same name; a queue `""`; a repeated queue; `Balance: "fast"`; `MaxJobs: -1`; `MinJobs: -1`; `Sleep: -1`; simple with 3 queues and `MaxJobs: 2`; auto with 2 queues, `MinJobs: 3`, `MaxJobs: 5`.
  - `TestTwoSupervisorsMayShareAQueue`: starts.
- [ ] **Step 2: Run** `go test . -run 'Supervisor'` — expect compile failure.
- [ ] **Step 3: Implement** the types above in `config.go`; in `readConfig`, after the configure functions, default and fill in `Supervisors` (copy the slice, do not mutate the caller's); extend `validate`. With `simple` or `auto` and nil `Queues` the queue count is 1.
- [ ] **Step 4: Run** `go test . -run 'Supervisor|Config|Setting'` — PASS.
- [ ] **Step 5: Commit** `feat: add the supervisor settings`.

### Task 2: Signals, status rows and the control API

**Files:**
- Create: `control.go`, `control_test.go`
- Modify: `migrations/migrations.go`, `prune.go`, `prune_test.go`

**Interfaces:**
- Consumes: `Config.Supervisors`, `Balance` (Task 1).
- Produces:

```go
const (
	signalsTable     = "queue_go_signals"
	supervisorsTable = "queue_go_supervisors"
	liveFor          = 15 * time.Second
)

type State string

const (
	StateRunning  State = "running"
	StatePaused   State = "paused"
	StateInactive State = "inactive"
)

type SupervisorQueue struct {
	Name    string `json:"name"`
	Slots   int    `json:"slots"`
	Running int    `json:"running"`
}

type SupervisorStatus struct {
	Process, Name, Connection string
	Balance                   Balance
	MaxJobs                   int
	Queues                    []SupervisorQueue
	Paused                    bool
	StartedAt, BeatAt         time.Time
}

type Overview struct {
	State       State
	Paused      bool // the pause of everything is set
	Supervisors []SupervisorStatus // live rows, ordered by process then name
}

func (p *Package) Pause(ctx context.Context, supervisor string) error    // "" pauses everything
func (p *Package) Continue(ctx context.Context, supervisor string) error // "" lifts the pause of everything only
func (p *Package) Terminate(ctx context.Context) error
func (p *Package) Supervisors(ctx context.Context) (Overview, error)

type signals struct {
	pauseAll  bool
	paused    map[string]bool
	terminate time.Time // zero when never signalled
}

func (store) signals(ctx context.Context) (signals, error)
func (store) beat(ctx context.Context, rows []SupervisorStatus) error // upsert on (process, name); sets beat_at from each row
func (store) forgetProcess(ctx context.Context, process string) error
```

- Migration `2026_12_23_000000_create_queue_go_supervisor_tables`, appended to `migrations.All`:
  - `queue_go_signals`: `name` string primary key, `at` timestamp.
  - `queue_go_supervisors`: `process` string, `name` string, `connection` string, `balance` string, `max_jobs` integer, `queues` text (the JSON of `[]SupervisorQueue`), `paused` boolean, `started_at` timestamp, `beat_at` timestamp; primary/unique on (`process`, `name`); index on `beat_at`.
- Signal row names: `pause`, `pause:<supervisor>`, `terminate`.

- [ ] **Step 1: Write the failing tests** in `control_test.go` (travel the clock with `client.TravelTo`, write rows with `store{}.beat` through an `export_test.go` hook if the test file is external):
  - `TestPauseAndContinueEverything`: `Pause(ctx, "")` → `signals().pauseAll`; again → no error; `Continue(ctx, "")` → false; `Continue` again → no error.
  - `TestPauseOneSupervisor`: with supervisors `default` and `mail` configured, `Pause(ctx, "mail")` → `paused["mail"]`, not `default`; `Continue(ctx, "")` leaves `mail` paused; `Continue(ctx, "mail")` lifts it.
  - `TestPausingAnUnknownSupervisorFails`: `Pause(ctx, "defualt")` errors and the message contains `default`; nothing is stored. A name that is not configured here but has a live row is accepted.
  - `TestTerminateChangesTheSignal`: zero before; after `Terminate` equal to the travelled time; after travelling one second and terminating again, later.
  - `TestSupervisorsOverview`: no rows → `StateInactive`; two processes each beating `default` → `StateRunning`, rows ordered `web-1…`, `web-2…`, `Queues` round-trips; all rows `Paused` → `StatePaused`; `Overview.Paused` mirrors the `pause` row; a row beaten 16 seconds ago is not listed; `forgetProcess` removes only that process.
  - In `prune_test.go`, `TestPruneRemovesDeadSupervisorRows`: a row beaten 61 seconds ago is deleted, one beaten 30 seconds ago stays, and the returned job count is unchanged.
- [ ] **Step 2: Run** `go test . -run 'Pause|Terminate|Overview|Prune'` — FAIL.
- [ ] **Step 3: Implement.** `Pause` inserts ignoring a conflict (see `upsertPushed` in `store.go` for the house upsert); `Terminate` upserts `at = date.Now(ctx)`; a named `Pause`/`Continue` first checks the name is in `p.config.Supervisors` or among the live rows. `State` follows the spec: inactive with no live row, paused when every live row is paused, otherwise running. Extend `store.prune` to delete `beat_at < now - time.Minute`.
- [ ] **Step 4: Run** `go test .` — PASS.
- [ ] **Step 5: Commit** `feat: store supervisor signals and status`.

### Task 3: Control commands and API

**Files:**
- Create: `control_commands.go`, `http_supervisors.go`, `http_supervisors_test.go`
- Modify: `queuego.go` (register the commands), `http.go` (`routes`), `control_test.go`

**Interfaces:**
- Consumes: `Pause`, `Continue`, `Terminate`, `Supervisors`, `Overview` (Task 2).
- Produces:
  - Commands `queue-go:pause [SUPERVISOR]`, `queue-go:continue [SUPERVISOR]`, `queue-go:terminate`, `queue-go:status`.
  - `GET /api/supervisors` (route name `queue-go.supervisors`):

```json
{"state": "running", "paused": false, "processes": [
  {"name": "web-1-k3f9", "supervisors": [
    {"name": "default", "connection": "database", "balance": "auto", "max_jobs": 10, "paused": false,
     "queues": [{"name": "high", "slots": 7, "running": 7}]}]}]}
```

  - `POST /api/supervisors/pause`, `/continue` with optional JSON field `supervisor`; `POST /api/supervisors/terminate`. Success is the same empty response `cancelBatch` gives; an unknown supervisor is 404 with the error's message.

- [ ] **Step 1: Write the failing tests.**
  - `control_test.go`: `TestTheStatusCommand` — inactive: `client.Command("queue-go:status")` fails (exit 1) and prints `inactive`; with a live row it succeeds and prints `running`, the process and the supervisor name; with all rows paused it succeeds and prints `paused`. `TestThePauseContinueAndTerminateCommands` — each succeeds and changes `signals()` as the API tests in Task 2 assert; `queue-go:pause defualt` fails.
  - `http_supervisors_test.go`: `TestSupervisorsAPI` — the JSON above for two processes, and `"processes": []` with `"state": "inactive"` for none; `TestSupervisorsPauseAndContinue` — with and without `supervisor`, and 404 for an unknown one; `TestSupervisorsTerminate`; `TestSupervisorsNeedAccess` — every route is refused outside local, modelled on `TestBatchesNeedAccess`.
- [ ] **Step 2: Run** `go test . -run 'Supervisors|Command'` — FAIL.
- [ ] **Step 3: Implement.** `queue-go:status` prints the state and `out.Table` of process, supervisor, connection, balance, and queues as `high 7/7`; it returns an error (exit 1) only when inactive. Handlers follow `http_batches.go`.
- [ ] **Step 4: Run** `go test .` — PASS.
- [ ] **Step 5: Commit** `feat: add the supervisor commands and API`.

### Task 4: Slot shares

**Files:**
- Create: `balance.go`, `balance_internal_test.go`

**Interfaces:**
- Produces: `func shares(balance Balance, maxJobs, minJobs int, pending []int64, known bool) []int` — for `BalanceSimple` and `BalanceAuto` only. `pending` has one entry per queue; `known` false means the sizes could not be read and the entries are ignored. The result has one entry per queue and always sums to `maxJobs`.

- [ ] **Step 1: Write the failing test** `TestShares`, table-driven (`known` is true unless the row says unknown):

| balance | max | min | pending | want |
| --- | --- | --- | --- | --- |
| simple | 10 | 1 | 3 queues, any | `[4 3 3]` |
| simple | 2 | 1 | 2 queues | `[1 1]` |
| auto | 10 | 1 | `[90 10]` | `[9 1]` |
| auto | 10 | 1 | `[0 5]` | `[1 9]` |
| auto | 10 | 2 | `[1 1 1]` | `[4 3 3]` |
| auto | 10 | 1 | `[0 0]` | `[5 5]` |
| auto | 10 | 1 | `[90 10]`, unknown | `[5 5]` |
| auto | 3 | 1 | `[1000 1 1]` | `[1 1 1]` |
- [ ] **Step 2: Run** `go test . -run Shares` — FAIL.
- [ ] **Step 3: Implement.** Auto: every queue gets `minJobs`; the rest is shared as `floor(rest * pending[i] / total)`, and what is left over goes one each to the earlier queues. Total zero or unknown falls back to simple.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat: share a supervisor's slots between its queues`.

### Task 5: The `queue-go` command

**Files:**
- Create: `supervisor.go`, `supervisor_test.go`, `supervisor_internal_test.go`
- Modify: `queuego.go` (register the command), `testjobs_test.go` (jobs the tests need)

**Interfaces:**
- Consumes: `Config.Supervisors` (Task 1); `store.signals`, `store.beat`, `store.forgetProcess`, `SupervisorStatus` (Task 2); `shares(balance, maxJobs, minJobs, pending, known)` (Task 4).
- Produces:

```go
// master is one queue-go process.
type master struct{ /* pkg, name, pools, the terminate value read at start */ }

func newMaster(ctx context.Context, pkg *Package, report func(supervisor string, p queue.Processed, err error)) (*master, error)
func (m *master) run(ctx context.Context, stopWhenEmpty bool) error
func (m *master) sync(ctx context.Context) (terminate bool, err error) // read signals, apply pauses, write heartbeat rows
func (m *master) rebalance(ctx context.Context)                        // auto supervisors only
```

- Command `queue-go`, flag `--stop-when-empty`, with `LongRunning() bool` and `WithTicks() bool` both returning true.

Behaviour the signatures do not determine:

- `newMaster` names the process `<hostname>-<4 random lowercase letters or digits>`, resolves each supervisor's empty `Connection` to `queue.From(ctx).DefaultConnection()` and nil `Queues` to `QueueOf(connection)`, calls `CheckConnection` for each, builds a `queue.Worker` per supervisor, and runs one `sync`. Any error here is returned; a missing table's error is wrapped to say `run the migrations first`.
- A supervisor with `BalanceOff` is one lane: `MaxJobs` slots reserving from all its queues in order. With simple or auto it is one lane per queue, each reserving only its own queue, with slots from `shares`. Simple is set once; auto is recomputed by `rebalance` from `queue.From(ctx).Sizes(...).Pending`, each call under a short timeout as `http.go`'s `sizesTimeout` does.
- A lane reserves only while its running count is under its slots and its supervisor is not paused. Lowering slots never interrupts a job.
- Jobs run with `context.WithoutCancel(ctx)`, as `queue:work` does, so stopping lets them finish.
- `run` calls `sync` every 2s and `rebalance` every 3s. A `sync` or `rebalance` error is logged and changes nothing. It returns nil when ctx is cancelled or `sync` reports terminate, after every running job has finished and `forgetProcess` has run. `terminate` is true when the signal's value differs from the one read by `newMaster`.
- An empty lane waits its supervisor's `Sleep`; a reserve error backs off as `queue:work` does (doubling from `Sleep`, at least 1s, at most 1 minute) and is reported, not returned — except with `stopWhenEmpty`, where it is returned after running jobs finish.
- With `stopWhenEmpty`, `run` returns once every unpaused lane has found nothing to reserve while no job is running anywhere (a running job may dispatch more).
- Heartbeat rows: for `BalanceOff` every queue reports `Slots: 0` and its own running count; otherwise the lane's slots and running count. A paused supervisor reports `Paused: true` and zero slots.
- The command prints `Running <n> supervisors as <process>. Press Ctrl+C to stop.`, then one line per job in `queue:work`'s style (see `queueWorkCommand.process` in the framework's `queue_commands.go`), serialised by a mutex.

- [ ] **Step 1: Add test jobs** to `testjobs_test.go` and `AppOptions`: `Gated{}` (blocks on a package-level channel the test closes, and records the peak number running at once) — keep `Succeeds`, `FailsOnce`, `AlwaysFails`.
- [ ] **Step 2: Write the failing tests.** In `supervisor_test.go`, through `client.Command("queue-go --stop-when-empty")` on an app like `newWorkerApp`:
  - `TestQueueGoRunsAJobToCompletion`: `Succeeds` ends tracked as completed after 1 attempt.
  - `TestQueueGoRetriesAndFails`: `FailsOnce` completes after 2 attempts; `AlwaysFails` ends failed.
  - `TestOffModeTakesTheEarlierQueueFirst`: supervisor `{Queues: {"high", "default"}}`, one job on each, dispatched `default` first; the `high` job's started time is not after the `default` job's.
  - `TestAPausedSupervisorTakesNothing`: `Pause(ctx, "")`, run → the job is still pending; `Continue`, run → completed.
  - `TestANamedPauseLeavesTheOthersWorking`: two supervisors on different queues, pause one → only the other's job completes.
  - `TestQueueGoNeedsItsTables`: drop `queue_go_signals`, run → the command fails and the output contains `migrations`; the pushed job is still pending.
  - `TestQueueGoRejectsAnUnknownConnection`: a supervisor with `Connection: "nope"` fails naming `nope`.
  - `TestQueueGoLeavesNoRowsBehind`: after a run, `Supervisors(ctx)` is inactive.

  In `supervisor_internal_test.go`, driving `newMaster`, `sync`, `rebalance` and `run` directly:
  - `TestSyncWritesTheHeartbeat`: after `newMaster`, one live row per supervisor with the process name, connection, balance and queues.
  - `TestSyncReportsTerminateOnlyForANewSignal`: `Terminate` before `newMaster` → `sync` false; travel one second, `Terminate` → `sync` true.
  - `TestAFailedSyncKeepsTheLastState`: pause, `sync`, then drop `queue_go_signals`; `sync` returns an error and the supervisor is still paused.
  - `TestAutoMovesSlotsToTheBusierQueue`: auto, `MaxJobs: 10`, 9 jobs pushed on `high`, 1 on `default`; after `rebalance` the next `sync` writes slots `high 9`, `default 1`.
  - `TestASupervisorNeverExceedsMaxJobs`: `MaxJobs: 2`, five `Gated` jobs, `run` in a goroutine; once two are running, open the gate; the recorded peak is 2 and all five complete.
  - `TestStoppingWaitsForARunningJob`: one `Gated` job, `run` in a goroutine with a cancellable ctx; cancel while it runs — `run` has not returned; open the gate — `run` returns nil and the job is completed.
  - `TestAReserveErrorIsReturnedWhenStoppingOnEmpty`: drop the `jobs` table; `run(ctx, true)` returns the error.
- [ ] **Step 3: Run** `go test . -run 'QueueGo|Sync|Auto|Supervisor|Stopping|Reserve|Paused|Named|OffMode'` — FAIL.
- [ ] **Step 4: Implement** `supervisor.go` and register the command. How slots are counted is yours to choose; keep the file readable in one sitting.
- [ ] **Step 5: Run** `go test . -race` — PASS, no races.
- [ ] **Step 6: Commit** `feat: add the queue-go worker command`.

### Task 6: Dashboard

**Files:**
- Create: `frontend/src/pages/Supervisors.tsx`
- Modify: `frontend/src/api.ts`, `frontend/src/pages/Dashboard.tsx`, `dist/app.js`, `dist/style.css` (built)

**Interfaces:**
- Consumes: the four endpoints of Task 3, exactly as their JSON is given there.
- Produces: in `api.ts`, `SupervisorsOverview` matching that JSON, `getSupervisors()`, `pauseSupervisors(supervisor?: string)`, `continueSupervisors(supervisor?: string)`, `terminateSupervisors()`.

- [ ] **Step 1: Add the types and calls** to `api.ts`, following `getBatches` / `cancelBatch`.
- [ ] **Step 2: Build `Supervisors.tsx`**: a `Section` titled Supervisors, polled every 3000ms with `usePolling`, laid out as the spec's sketch:
  - one group per process, its name in mono; a row per supervisor: name, connection, balance, queues, max jobs, action;
  - queues read `high 7/7 · default 2/3`; for balance `off` only the running count (`high 7 · default 3`); a paused supervisor shows a "Paused" badge in place of the queues;
  - the row's action is Pause, or Continue when paused; both are disabled while `paused` (everything) is true;
  - the section's actions are "Pause all" or, when `paused` is true, "Continue all", and "Terminate", which asks `window.confirm("Stop every queue-go process? They only come back if a process manager restarts them.")` first;
  - with no processes: `Empty` reading "queue-go is not running. Start it with the `queue-go` command.";
  - action errors show in an `ErrorNotice`, and a successful action refreshes at once.
- [ ] **Step 3: Add a Status tile** as the first tile in `Dashboard.tsx` (Running / Paused / Inactive, a dash until loaded) and render `<Supervisors />` between the Queues section and `<Failed />`. Poll supervisors once in `Dashboard` and pass the data down so the tile and the section share one request.
- [ ] **Step 4: Verify** in `frontend/`: `npm run types:check` clean, then `npm run build`; `go test .` still passes (the embedded `dist` changed).
- [ ] **Step 5: Commit** `feat: show supervisors on the dashboard`.

### Task 7: Documentation and a real run

**Files:**
- Modify: `README.md`, `CHANGELOG.md`, `ROADMAP.md`

- [ ] **Step 1: README.** A "Running the workers" section: the `queue-go` command and `--stop-when-empty`; the `Supervisors` config with the table of fields and the three balance modes; the four control commands; the systemd unit (copy the framework's from `docs/queues.md` with `ExecStart=/srv/app/app queue-go`) and the stop-timeout advice; `queue-go:terminate` in deploy scripts; and these limits, each in a sentence: the framework's `queue:pause`, `queue:continue` and `queue:restart` do not affect `queue-go`; ticks run with the command host kind, so one filtered with `host.IsWorker()` does not run; machines need roughly synchronised clocks for the status rows; a second Ctrl+C or SIGTERM stops at once; on Laravel Cloud keep the managed workers.
- [ ] **Step 2: CHANGELOG** entry, in the file's existing form.
- [ ] **Step 3: ROADMAP.** Row 3 and slice 3: tags and silencing merged (#5). Row 4 and section 4: built on `feature/supervisors`, with the design link, what shipped, and that the two open questions were answered (machines balance themselves; Cloud keeps its own workers). Add the new migration to the MySQL/MariaDB follow-up.
- [ ] **Step 4: Try it** in the development application one directory up (`go run . migrate`, then `go run . queue-go` beside `go run . serve`): dispatch the demo job, watch it complete, pause and continue from the dashboard and from the command line, terminate from each, check `queue-go:status` in all three states. Do it on SQLite and on PostgreSQL if the development `.env` has one. Record what was tried in the ROADMAP section, as project 2's does.
- [ ] **Step 5: Run** `gofmt -l .`, `go vet ./...`, `go test ./... -race` — clean.
- [ ] **Step 6: Commit** `docs: document supervisors`.
