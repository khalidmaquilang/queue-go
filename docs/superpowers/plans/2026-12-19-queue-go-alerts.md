# Alerts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each minute, alert once per `AlertEvery` for every queue whose longest wait is over its threshold: dispatch a `LongWait` event, and send it as a notification when routes are configured.

**Architecture:** One new file, `alerts.go`, holds the `LongWait` type (both the event and the notification), `(*Package).Alert`, the `queue-go:alert` command and its schedule. It reads the existing `store.queueWaits` and holds repeats back with `cache.Add`. No migration, no frontend change.

**Tech Stack:** Go, `go.laravel.com` v0.4.0 (`cache`, `event`, `notification`, `mail`, `slack`, `sms`, `schedule`, `console`, `date`); tests with `laraveltest`, `eventtest`, `notificationtest`.

**Spec:** `docs/superpowers/specs/2026-12-19-queue-go-alerts-design.md`

## Global Constraints

- Work in `D:\Project Go\queue-go\queuego` on branch `feature/alerts`. Run tests with `go test ./...` from there; also `go vet ./...` and `gofmt -l .` (must print nothing).
- Framework APIs come from the installed docs at `C:\Users\User\go\pkg\mod\go.laravel.com@v0.4.0\docs\` (`notifications.md`, `events.md`, `cache.md`, `scheduling.md`). Do not guess them from Laravel PHP.
- Defaults: `AlertWait` 60 seconds, `AlertEvery` 5 minutes. `AlertWaits` is keyed `"connection:queue"`; zero turns that queue off.
- A queue alerts only when its wait is strictly more than its threshold.
- The notification is sent with `notification.Send`, never `notification.Queue`.
- An error on one queue never stops the other queues' alerts.
- No migration, no new table, no dashboard change.
- Match the sibling files: comments only for a non-obvious why; times from `date.Now(ctx)`.

## Review Focus

- A send or dispatch that fails for a queue: the next run must alert again, not stay silent for `AlertEvery`. (Task 2, `TestAFailedAlertIsTriedAgainOnTheNextRun`.)
- One queue's alert failing while another is also slow: the other still alerts and the error is returned. (Task 2, same test.)
- A wait exactly equal to the threshold: no alert. (Task 2, `TestAQueueAtItsThresholdDoesNotAlert`.)
- `AlertWaits` naming a queue with no waiting job, or a queue whose name contains `:`: no alert for the first, the override applies to the second. (Task 2, `TestAnOverrideAppliesToItsQueueOnly`.)
- Several servers running the scheduler with a cache store they do not share: each alerts. Not preventable here; say so in the README. (Task 3.)

---

### Task 1: Alert settings

**Files:**
- Modify: `config.go`
- Test: `config_test.go`

**Interfaces:**
- Produces: four `Config` fields.
  - `AlertWait time.Duration`, from `QUEUE_GO_ALERT_WAIT` in seconds, default 60.
  - `AlertWaits map[string]time.Duration`, no environment variable.
  - `AlertEvery time.Duration`, from `QUEUE_GO_ALERT_EVERY` in minutes, default 5.
  - `AlertRoutes notification.Routes`, no environment variable.

- [ ] **Step 1: Write the failing tests** in `config_test.go`, following the tests already there:
  - defaults: `AlertWait == time.Minute`, `AlertEvery == 5*time.Minute`, `AlertWaits == nil`, `AlertRoutes == nil`;
  - `QUEUE_GO_ALERT_WAIT=90` gives 90 seconds; `QUEUE_GO_ALERT_EVERY=10` gives 10 minutes;
  - `QUEUE_GO_ALERT_WAIT=0` and `QUEUE_GO_ALERT_EVERY=0` each fail with an error naming the variable;
  - `AlertWaits{"database:default": -time.Second}` fails with an error containing `database:default`; a zero value is accepted.

- [ ] **Step 2: Run them.** `go test . -run Config` — expect compile failures on the new fields.

- [ ] **Step 3: Implement.** Add the fields with doc comments in the file's style. Read `AlertWait` in seconds (`env.Int` times `time.Second`) and `AlertEvery` with the existing `minutes` helper. Add both to the more-than-zero loop in `validate`, reusing its message for `AlertEvery` and "must be more than zero seconds" for `AlertWait`. Reject a negative `AlertWaits` value with `AlertWaits[%q] must not be negative`.

- [ ] **Step 4: Run them.** `go test . -run Config` — expect PASS.

- [ ] **Step 5: Commit.** `git commit -am "feat: add the alert settings"`

---

### Task 2: The alert check

**Files:**
- Create: `alerts.go`
- Create: `alerts_test.go` (package `queuego_test`)
- Modify: `queuego.go` (register the command and the schedule)

**Interfaces:**
- Consumes: Task 1's fields; `store{}.queueWaits(ctx, now) ([]queueWait, error)` in `stats.go` (`queueWait{Connection, Queue string; Since time.Time}`); test helpers `insertTracked` and `statsNow` in `http_stats_test.go`, and `AppOptions` in `export_test.go`.
- Produces:

```go
// LongWait is dispatched, and sent to Config.AlertRoutes, when a queue's
// longest-waiting job has waited past its threshold.
type LongWait struct {
	Connection, Queue string
	Wait              time.Duration
}

func (w LongWait) Messages(notification.Routes) (notification.Messages, error)

// Alert raises a LongWait for each queue over its threshold that has not
// alerted within AlertEvery, and returns how many it raised.
func (p *Package) Alert(ctx context.Context) (int, error)
```

  Command `queue-go:alert`; schedule entry named `queue-go-alert`, every minute.

- [ ] **Step 1: Write the failing tests** in `alerts_test.go`. Add a helper beside them:

```go
func newAlertApp(t *testing.T, configure func(cfg *queuego.Config)) *laraveltest.Client
```

  built like `newApp` in `helpers_test.go` but with `queuego.New(configure)`. Each test inserts jobs with `insertTracked`, calls `client.TravelTo(statsNow)`, installs `eventtest.New(client, eventtest.Only(queuego.LongWait{}))` and `notificationtest.New(client)` after the inserts, and calls `queuego.From(client.Context()).Alert(client.Context())`. Use `ops := notification.Routes{"mail": mail.Addr("ops@example.com", "Ops")}` where routes are needed. A "pending job that has waited D" is `insertTracked(t, client, id, queue, queuego.StatusPending, statsNow.Add(-D), statsNow.Add(-D))`.

  - `TestASlowQueueAlerts`: routes `ops`; one job on `default` waiting 2 minutes. `Alert` returns `1, nil`. The event is dispatched once with `Connection == "database"`, `Queue == "default"`, `Wait == 2*time.Minute`. `AssertSentTo(ops, …)` matches a `notificationtest.Sent[queuego.LongWait]` with `Queued == false`, `Mail.Subject == "Long wait on queue database:default"`, and both an `sms.Text` and a `slack.Message` whose text contains `database:default` and `2m0s`.
  - `TestAQueueAtItsThresholdDoesNotAlert`: one job waiting exactly 60 seconds. Returns `0, nil`; `AssertNotDispatched[queuego.LongWait]()`; `AssertNothingSent()`.
  - `TestASlowQueueAlertsOncePerAlertEvery`: one job waiting 2 minutes. First `Alert` returns 1. `client.Travel(4 * time.Minute)`, `Alert` returns 0. `client.Travel(time.Minute + time.Second)`, `Alert` returns 1. `AssertDispatchedTimes[queuego.LongWait](2)`.
  - `TestAnOverrideAppliesToItsQueueOnly`: `AlertWaits{"database:default": 10 * time.Minute, "database:a:b": 30 * time.Second, "database:off": 0, "database:empty": time.Second}`; jobs waiting 2 minutes on `default` and on `off`, 45 seconds on `a:b`, 45 seconds on `other`. Returns `1, nil`, and the only event is for queue `a:b`.
  - `TestWithoutRoutesOnlyTheEventFires`: no routes, one job waiting 2 minutes. Event dispatched once; `AssertNothingSent()`.
  - `TestAFailedAlertIsTriedAgainOnTheNextRun`: no fakes for events. Configure with `ops`, and register a listener that returns an error for queue `bad` only, through a second `laraveltest`/`AppOptions` option or by adding `Listeners` to the options in `newAlertApp` (extend the helper with a variadic `laravel.Listen(...)` parameter if needed). Jobs waiting 2 minutes on `bad` and on `good`. First `Alert` returns `1` and a non-nil error naming `database:bad`, and the notification reached `ops` exactly once (for `good`). A second `Alert` straight away returns `0` and the same error: `bad` was tried again, `good` was not.
  - `TestTheAlertCommandReportsItsCount`: `client.Command("queue-go:alert").AssertSuccessful().AssertOutputContains("Raised 1 alert.")` with one slow queue; and `"Raised 0 alerts."` with none.
  - `TestTheAlertScheduleIsRegistered`: as `TestTheSnapshotScheduleIsRegistered` in `snapshots_test.go`, for `queue-go-alert`.

- [ ] **Step 2: Run them.** `go test . -run "Alert|SlowQueue|Threshold|Override|WithoutRoutes"` — expect compile failures on `queuego.LongWait` and `Alert`.

- [ ] **Step 3: Implement `alerts.go`.**
  - `Alert`: `now := date.Now(ctx)`; read the waits; for each, the threshold is `AlertWaits[connection+":"+queue]` when present, else `AlertWait`; skip when the threshold is zero or `now.Sub(Since) <= threshold`. Then `cache.Add(ctx, "queue-go:alert:"+connection+":"+queue, true, AlertEvery)`; skip when it reports false. Then `event.Dispatch`, and `notification.Send(ctx, alert, AlertRoutes)` when `AlertRoutes` has an entry. If either fails, `cache.Forget` the key so the next run tries again, wrap the error with `connection:queue`, collect it with `errors.Join` and go on. Count the queues that got through without an error.
  - `Messages`: the sentence is `fmt.Sprintf("Queue %s:%s has waited %s.", Connection, Queue, Wait.Round(time.Second))`. Return it as `mail.Message{Subject: "Long wait on queue <connection>:<queue>", Text: sentence}`, `slack.Message{Text: slack.Markdownf("%s", sentence)}` and `sms.Text{Body: sentence}`.
  - `alertCommand{pkg *Package}`: name `queue-go:alert`, description `Alert for each queue that has waited past its threshold`. Print `Raised 1 alert.` or `Raised %d alerts.`, then return the error, mirroring `snapshotCommand` in `snapshots.go`.
  - `(p *Package) scheduleAlert`: mirror `scheduleSnapshot`, entry name `queue-go-alert`.
  - In `queuego.go`: add `alertCommand{pkg: p}` to `app.Commands` and `app.Schedule(p.scheduleAlert)`.

- [ ] **Step 4: Run everything.** `go test ./... && go vet ./... && gofmt -l .` — expect PASS and no gofmt output.

- [ ] **Step 5: Commit.** `git add alerts.go alerts_test.go queuego.go && git commit -m "feat: alert when a queue waits too long"`

---

### Task 3: Documentation

**Files:**
- Modify: `README.md`, `CHANGELOG.md`, `ROADMAP.md`

- [ ] **Step 1: README.** Add an **Alerts** section after the statistics section, in the README's voice, covering:
  - what raises an alert, and that it is checked every minute by the scheduler or by `laravel queue-go:alert`;
  - a `queuego.New(func(cfg *queuego.Config) { … })` example setting `AlertRoutes` (mail and Slack) and one `AlertWaits` override;
  - a listener example for `queuego.LongWait`;
  - that the notification is sent at once, not queued, so the mail, Slack or SMS setup it uses must be configured;
  - that repeats are held back through the application's cache, so servers that each run the scheduler need a shared cache store (database or Redis) or each will alert;
  - that the figure is the tracked wait, so a job its backend lost can alert until it is pruned.

  Add the four settings to the settings table and the validation sentence (line ~129), mention `queue-go:alert` in the scheduler step (line ~52), and take "alerts" out of the "no tags, alerts or worker supervision yet" line (line ~201).

- [ ] **Step 2: CHANGELOG.** Add an `### Alerts` section under `## Unreleased`, above `### Batches`: the event and notification, the command and its schedule, the four settings.

- [ ] **Step 3: ROADMAP.** In the table and in section 3: batches is merged ([#3](https://github.com/khalidmaquilang/queue-go/pull/3)), not yet released; alerts is built on `feature/alerts`, with a link to the design; drop the alerts open question; change the line under the table to say only the tags slice and project 4 are outlines.

- [ ] **Step 4: Commit.** `git commit -am "docs: document alerts"`
