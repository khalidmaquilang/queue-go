# queue-go: alerts (project 3 of 4, slice 2 of 3)

Date: 2026-12-19
Status: approved

## Intent

Tell someone when a queue's wait passes a threshold, as Horizon does, so
a stuck or starved queue is noticed without watching the dashboard.

## What the owner decided

- The application receives an alert two ways: a `LongWait` event always
  fires, and a notification is also sent when routes are configured.
- Repeats are held back with a cache key (approach 1 below).

Everything else here is a call made on the owner's behalf.

## Goals

- Each minute, every queue whose longest wait is over its threshold
  raises one alert.
- A queue that stays slow alerts at most once per `AlertEvery`.
- Mail, Slack and SMS all work, through the framework's
  `notification.Routes`.
- No migration, no new table, nothing new on the dashboard.

## Non-goals

- A notice when the queue recovers.
- Showing alerting queues on the dashboard. The Wait column already
  shows the figure.
- Alerts on anything but wait: failures, throughput, batch state.
- Per-queue routes. An application that wants them listens for the
  event.

## Anti-goals

- An alert check that can break the scheduler or the queue: a failed
  send is logged, not returned as a panic or left to stop other queues'
  alerts.
- Queueing the notification. A slow queue must not delay the news that
  it is slow.

## Approaches

- **1. Cache key (picked).** `cache.Add` a key per connection and queue
  with a TTL of `AlertEvery`; alert only when it was stored. No state of
  our own. Uses the application's configured cache store.
- **2. A `queue_go_alerts` table.** Would allow a recovered notice and a
  dashboard marker, at the cost of a migration and more queries. Nobody
  has asked for either; it can be added later without changing the event
  or the config.
- **3. Check on the dashboard's poll.** Rejected: alerts only while
  someone is already looking.

## Design

Config, all optional:

| Field | Environment | Default | Meaning |
| --- | --- | --- | --- |
| `AlertWait` | `QUEUE_GO_ALERT_WAIT` (seconds) | 60s | Threshold for every queue. |
| `AlertWaits` | none | nil | Overrides, keyed `"connection:queue"`. Zero turns that queue's alerts off. |
| `AlertEvery` | `QUEUE_GO_ALERT_EVERY` (minutes) | 5m | Shortest gap between alerts for one queue. |
| `AlertRoutes` | none | nil | `notification.Routes` to notify. Nil sends no notification. |

`AlertWait` and `AlertEvery` must be more than zero; an `AlertWaits`
value must not be negative.

The check, `(*Package).Alert(ctx)`, run by a `queue-go:alert` command
and scheduled every minute like the snapshot:

1. Read `store.queueWaits(ctx, now)`.
2. For each queue whose wait is over its threshold, `cache.Add` the key
   `queue-go:alert:<connection>:<queue>` for `AlertEvery`. Skip the
   queue if the key was already there.
3. Dispatch `queuego.LongWait{Connection, Queue string; Wait
   time.Duration}`.
4. If `AlertRoutes` is set, `notification.Send` a notification with a
   mail message, a Slack message and an SMS text, each saying which
   queue has waited how long. The framework skips channels the routes
   don't name.

An error on one queue is joined into the returned error and the loop
goes on to the next queue.

Added after the branch review:

- The cache store must outlive the process. With the framework's default
  `memory` store and `schedule:run` each minute, every run starts empty
  and a slow queue alerts every minute. The README says to use
  `database` or `redis`.
- The dispatch and each channel's send are attempted independently. The
  key is forgotten, so the next run tries again, only when the alert
  reached no one: no channel accepted it, or with no routes the dispatch
  failed.
- A cache error does not skip the alert.
- `AlertRoutes` is validated at startup: only `mail`, `slack` and `sms`,
  each with the framework's route type.

The wait figure is the tracked one. Unlike the dashboard's Wait column
it is not cross-checked against the driver's own count, so a tracked job
whose backend lost it can raise an alert until it is pruned as stale.
That is accepted: it is rare, and a false alert is better than a check
that calls every driver each minute.

## Tests

- A queue over its threshold dispatches `LongWait` and sends the
  notification to the routes; one under it does neither.
- A second run inside `AlertEvery` does not alert again; a run after it
  does.
- A per-queue override applies, and zero silences that queue.
- With no routes, the event fires and nothing is sent.
- Config validation rejects the bad values above.

## Left to the builder

- The wording of the three messages.
- Whether the notification type is exported.
- README and CHANGELOG entries, and the ROADMAP update (batches is
  merged as #3; alerts built).
