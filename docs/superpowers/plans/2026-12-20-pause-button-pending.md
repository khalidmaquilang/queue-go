# Pause Button Pending State Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A supervisor's Pause/Continue button stays blocked until its worker reports the requested state.

**Architecture:** `Package.Supervisors` already loads the signals, so it marks each live row with the requested state and the API returns it. The dashboard shows a row as busy while requested and reported differ, and holds its buttons until the refresh after an action ends.

**Tech Stack:** Go, `go.laravel.com`, React 19, TypeScript, Vite.

**Spec:** `docs/superpowers/specs/2026-12-20-pause-button-pending-design.md`

## Global Constraints

- Labels are exactly `Pausing…` and `Continuing…` (one ellipsis character).
- `paused` keeps meaning what the worker last reported.
- No change to signal storage, worker timing, Terminate, or the database.
- No new dependency. The frontend has no test runner; don't add one.
- `dist/` is committed and CI fails if it doesn't match the source.

## Review Focus

- Pause all: every row is requested, not only one with its own pause (Task 1 test).
- Continue all with one supervisor paused by name: that one stays requested (Task 1 test).
- The same supervisor in two processes: each row compares its own reported state (Task 1 test).
- A poll already running when the button is clicked: its old data must not unlock the button (Task 2, Step 2 and the browser check).
- The refresh after a click fails: the buttons must still unlock (Task 2 browser check).

---

### Task 1: Report the requested state

**Files:**
- Modify: `control.go` (`SupervisorStatus`, `Package.Supervisors`)
- Modify: `http_supervisors.go` (`supervisorJSON`, `supervisors`)
- Test: `http_supervisors_test.go`

**Interfaces:**
- Produces: `SupervisorStatus.PauseRequested bool`; JSON `pause_requested` (boolean) on each supervisor of `GET /api/supervisors`.

- [ ] **Step 1: Create the branch and commit the docs**

```bash
git switch -c fix/pause-button-pending
git add docs/superpowers
git commit -m "docs: design and plan the pause button's pending state"
```

- [ ] **Step 2: Write the failing tests**

In `TestSupervisorsAPI`, add `"pause_requested": false` to both expected supervisors. Add:

```go
func TestSupervisorsAPIReportsTheRequestedPause(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"}, Supervisor{Name: "mail"})
	now := client.Now()
	beat(t, client.Context(),
		status("web-1", "default", now, false), status("web-1", "mail", now, false),
		status("web-2", "default", now, true))

	check := func(defaults, mail bool) {
		t.Helper()
		client.GetJSON("/queue-go/api/supervisors").AssertOK().
			AssertJSONPath("processes.0.supervisors.0.pause_requested", defaults).
			AssertJSONPath("processes.0.supervisors.0.paused", false).
			AssertJSONPath("processes.0.supervisors.1.pause_requested", mail).
			AssertJSONPath("processes.1.supervisors.0.pause_requested", defaults).
			AssertJSONPath("processes.1.supervisors.0.paused", true)
	}
	check(false, false)
	client.PostJSON("/queue-go/api/supervisors/pause", map[string]string{"supervisor": "default"}).AssertNoContent()
	check(true, false)
	client.PostJSON("/queue-go/api/supervisors/pause", nil).AssertNoContent()
	check(true, true)
	client.PostJSON("/queue-go/api/supervisors/continue", nil).AssertNoContent()
	check(true, false)
}
```

- [ ] **Step 3: Run them to make sure they fail**

Run: `go test . -run TestSupervisorsAPI`
Expected: FAIL, `pause_requested` is missing.

- [ ] **Step 4: Implement**

Add `PauseRequested bool` to `SupervisorStatus`, commented as set only by `Package.Supervisors`, since heartbeat rows don't store it. There, set it on each row to `sig.pauseAll || sig.paused[row.Name]`. Return it from `supervisorJSON` as `pause_requested`.

- [ ] **Step 5: Run the checks**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no files listed, no vet output, every test passes.

- [ ] **Step 6: Commit**

```bash
git add control.go http_supervisors.go http_supervisors_test.go
git commit -m "feat: report the requested pause of each supervisor"
```

### Task 2: Block the button until the worker confirms

**Files:**
- Modify: `frontend/src/api.ts` (`Supervisor`)
- Modify: `frontend/src/usePolling.ts`
- Modify: `frontend/src/pages/Supervisors.tsx` (`act`, the row's `Button`)
- Modify: `CHANGELOG.md` (the Supervisors dashboard bullet)
- Rebuild: `dist/`

**Interfaces:**
- Consumes: JSON `pause_requested` from Task 1.
- Produces: `Polled<T>.refresh: () => Promise<void>`. `BatchDetail.tsx` and `Failed.tsx` ignore the promise and need no change.

- [ ] **Step 1: Add `pause_requested: boolean` to `Supervisor` in `api.ts`**

- [ ] **Step 2: Make `refresh` return a promise**

`run` returns `Promise<void>`, resolved when the call it started has settled, whether it succeeded or failed. If a call is already in flight, it resolves after the *follow-up* call, not the one in flight; later callers share that queued promise, which replaces the `queued` boolean. If stopped, it resolves at once. Polling times don't change.

- [ ] **Step 3: Hold and label the button in `Supervisors.tsx`**

In `act`'s `finally`, `await refresh()` before `setPending(false)`. For each row, `waiting` is `s.pause_requested !== s.paused`; pass `busy={waiting}` and keep the existing `disabled` condition. Labels:

| waiting | state | label |
|---|---|---|
| yes | `pause_requested` true | `Pausing…` |
| yes | `pause_requested` false | `Continuing…` |
| no | `paused` true | `Continue` |
| no | `paused` false | `Pause` |

Keep the `sr-only` name. Leave Pause all, Continue all and Terminate as they are.

- [ ] **Step 4: Update the changelog**

Append to the dashboard bullet under Supervisors: `A supervisor's button stays blocked, reading "Pausing…" or "Continuing…", until its worker confirms.`

- [ ] **Step 5: Type check and build**

Run in `frontend/`: `npm run types:check && npm run build`
Expected: both exit 0 and `dist/app.js` changes.

- [ ] **Step 6: Check in a browser**

Run the parent application (`D:\Project Go\queue-go`) with its `queue-go` command, first confirming it uses this checkout of the package. On the Dashboard screen:

- Pause: blocked at once, then `Pausing…`, then `Continue` within about 5s, never an enabled `Pause` in between. Continue mirrors it.
- Reload during `Pausing…`: still blocked.
- `queue-go:pause default` in a terminal: the row passes through `Pausing…` or goes straight to `Continue`.
- Pause all: rows blocked, main button reads `Continue all` and works.
- Block `GET api/supervisors` in the browser's network tools, then click Pause: an error shows and the button unlocks.

Finish with nothing paused.

- [ ] **Step 7: Commit**

```bash
git add frontend/src CHANGELOG.md dist
git commit -m "fix: block the pause button until the worker confirms"
```
