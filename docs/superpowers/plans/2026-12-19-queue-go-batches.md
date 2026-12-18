# Batches Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show job batches on the queue-go dashboard with progress, failures, and Retry failed and Cancel buttons.

**Architecture:** The batch list is the distinct `batch_id` values in `queue_go_jobs`; each row's figures come from the framework's `queue.FindBatch`. Retry and cancel call `queue.RetryBatch` and `queue.CancelBatch`. Two new React screens poll two new JSON routes.

**Tech Stack:** Go 1.27, `go.laravel.com` v0.4.0, React 19, TypeScript, Tailwind 4, Vite.

**Spec:** `docs/superpowers/specs/2026-12-19-queue-go-batches-design.md`

## Global Constraints

- Work only inside `D:\Project Go\queue-go\queuego`, on branch `feature/batches`. Do not push.
- Read `AGENTS.md` first. Never guess a framework API: read the source and `docs/` under `go list -m -f '{{.Dir}}' go.laravel.com`.
- Never read or write the framework's `job_batches` or `job_batch_jobs` tables directly.
- No change to `driver.go`, `listeners.go`, or any `record*` method: no new write per job.
- Existing migrations are not edited.
- Every database read goes through `defaultDatabase(ctx)`.
- SQL must be valid on SQLite and PostgreSQL. Only SQLite can be run here: report which new queries were not run on PostgreSQL.
- The JSON API is snake_case, RFC 3339 times or `null`; sloppy input never produces a 500.
- 50 rows a page (`perPage`).
- Comments only for a non-obvious why.
- Before each commit: `gofmt -l .` prints nothing, `go vet ./...` is clean, `go test -count=1 ./...` passes with pristine output.
- Commit messages end with `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`.

## Review Focus

Each is pinned by a test in the task named.

1. A batch ID nobody has (`/api/batches/nope`, and retry and cancel on it) answers 404, never 500. (Task 2)
2. A page past the end returns empty `data` and the true `total`. (Task 1, Task 2)
3. Batches dispatched in the same second keep one stable order across pages. (Task 1)
4. A batch the application pruned still lists and opens, as `gone`. (Task 2)
5. Cancelling a batch that already finished or was already cancelled answers 409, and changes nothing. (Task 2)

---

### Task 1: Index and store queries

**Files:**
- Modify: `migrations/migrations.go`
- Modify: `store.go`
- Test: `store_internal_test.go`

**Interfaces:**
- Produces:
  - `func (store) batchIDs(ctx context.Context, page int) (ids []string, total int64, err error)`
  - `func (store) batchJobs(ctx context.Context, batchID string, page int) ([]Job, int64, error)`

- [ ] **Step 1: Write the failing tests** in `store_internal_test.go`, inserting rows the way the file's existing tests do.

  - `TestBatchIDsNewestFirst`: jobs of batch `a` dispatched at 10:00 and 10:05, batch `b` at 10:02, one job with `batch_id` `""`. `batchIDs(ctx, 1)` returns `["b", "a"]`, total 2 (a batch is dated by its earliest job; unbatched jobs are left out).
  - `TestBatchIDsTieBreak`: batches `a`, `b`, `c` all dispatched at the same instant return `["c", "b", "a"]`.
  - `TestBatchIDsPaging`: 51 batches; page 1 has 50, page 2 has 1, page 3 is empty, total is 51 each time.
  - `TestBatchJobs`: two jobs in batch `a`, one in `b`; `batchJobs(ctx, "a", 1)` returns the two, newest dispatch first, total 2; `batchJobs(ctx, "zzz", 1)` returns none, total 0.

- [ ] **Step 2: Run them and see them fail**

  Run: `go test -count=1 -run 'TestBatch' .`
  Expected: build failure, `batchIDs` and `batchJobs` undefined.

- [ ] **Step 3: Add the migration.** Append `{Name: "2026_12_21_000000_index_queue_go_jobs_batch", Run: indexBatch}` to `migrations.All`; `indexBatch` alters `queue_go_jobs` with `table.Index("batch_id", "dispatched_at")`.

- [ ] **Step 4: Implement `batchIDs` and `batchJobs` in `store.go`.**

  `batchIDs` must produce this SQL (check what the query builder generates):

  ```sql
  SELECT batch_id FROM queue_go_jobs WHERE batch_id <> ''
  GROUP BY batch_id ORDER BY MIN(dispatched_at) DESC, batch_id DESC
  LIMIT 50 OFFSET ?
  ```

  Its total is the count of distinct non-empty `batch_id`. `batchJobs` filters `batch_id = ?`, orders `dispatched_at DESC, id DESC`, and pages with `ForPage(page, perPage)` like `listJobs`.

- [ ] **Step 5: Run the tests and the suite**

  Run: `go test -count=1 ./...`
  Expected: PASS.

- [ ] **Step 6: Commit** — `feat: list batch ids and a batch's jobs`

---

### Task 2: Batches API

**Files:**
- Create: `http_batches.go`
- Create: `http_batches_test.go`
- Modify: `http.go` (routes; extract the listed-job helper)

**Interfaces:**
- Consumes: `store.batchIDs`, `store.batchJobs` (Task 1); `queue.FindBatch`, `queue.RetryBatch`, `queue.CancelBatch`; `pageJSON`, `listedJobJSON`, `pageOf`, `conflict`.
- Produces (JSON, used by Task 3):

  ```
  batch: { id, name, status: "running"|"finished"|"cancelled"|"gone",
           total_jobs, pending_jobs, processed_jobs, failed_jobs, progress,
           created_at|null, cancelled_at|null, finished_at|null }
  GET  /api/batches?page=        -> { data: batch[], page, per_page, total }
  GET  /api/batches/{id}?page=   -> { batch, jobs: { data: listed job[], page, per_page, total } }
  POST /api/batches/{id}/retry   -> { retried: n }
  POST /api/batches/{id}/cancel  -> 204
  ```

  Route names: `queue-go.batches`, `queue-go.batches.show`, `queue-go.batches.retry`, `queue-go.batches.cancel`.

**Decisions:**
- Declare a `batchJSON` struct with its own fields. Do not embed `queue.Batch`: its `MarshalJSON` would be promoted and drop `status`.
- `status`: `cancelled` when `CancelledAt` is set, else `finished` when `FinishedAt` is set, else `running`. A batch `FindBatch` does not find is `{id, status: "gone"}` with zero counts and `null` times.
- `GET /api/batches/{id}`: 404 only when `FindBatch` finds nothing and `batchJobs` total is 0.
- Retry: 404 when `FindBatch` finds nothing; a `RetryBatch` error is `conflict(err.Error())`.
- Cancel: 404 when not found; `conflict("The batch is no longer running.")` when it is finished or cancelled; otherwise `CancelBatch` and 204.
- The spec's "no batch store" case is dropped: the framework always configures a batch store when the application has a database, and queue-go needs one. An error from `FindBatch` is `web.Fail(err)`.
- Move the loop in `p.jobs` that turns `[]Job` into `[]listedJobJSON` (with `lastAttempts`) into `func listed(ctx context.Context, jobs []Job) ([]listedJobJSON, error)` and use it in both handlers.

- [ ] **Step 1: Write the failing tests** in `http_batches_test.go`, using `newAPIApp`, `work` and `queue.NewBatch(...).Dispatch(client.Context())`.

  - `TestBatchesList`: dispatch `queue.NewBatch(Succeeds{}, Succeeds{}).Name("import")`, then an unnamed batch of one `Succeeds{}`; `work`. `GET /api/batches`: total 2; the unnamed batch is first with `name` `""`; the `import` row has `status` `finished`, `total_jobs` 2, `pending_jobs` 0, `processed_jobs` 2, `failed_jobs` 0, `progress` 100, a non-null `finished_at`.
  - `TestBatchesListRunning`: a dispatched batch that has not been worked has `status` `running`, `progress` 0, `finished_at` null.
  - `TestBatchesListPastTheEnd`: `?page=9` returns `data` `[]` and the true total.
  - `TestBatchShow`: a batch of `Succeeds{}` and `AlwaysFails{}` with `.AllowFailures()`, worked. `GET /api/batches/{id}`: `batch.failed_jobs` 1, `jobs.total` 2, each job's `batch_id` is the ID, and the failed one has `status` `failed`.
  - `TestBatchShowUnknown`: `GET /api/batches/nope` is 404.
  - `TestBatchGone`: dispatch and work a batch, then `queue.PruneBatches(ctx, time.Now().Add(time.Hour), queue.PruneFinished)`. The list still has it with `status` `gone`; `GET /api/batches/{id}` is 200 with `batch.status` `gone` and `jobs.total` 1; retry and cancel on it are 404.
  - `TestBatchRetry`: the `AllowFailures` batch from `TestBatchShow`; `POST .../retry` returns `{"retried": 1}` and the failed job is `pending` again in `/api/jobs?status=pending`.
  - `TestBatchRetryNothingFailed`: a finished batch with no failures returns `{"retried": 0}`.
  - `TestBatchRetryRefused`: a batch of `AlwaysFails{}` without `AllowFailures`, worked (the framework cancels it); retry is 409 with a non-empty `message`.
  - `TestBatchCancel`: an unworked batch; cancel is 204; the batch is then `cancelled`; a second cancel is 409 with `message` `The batch is no longer running.`
  - `TestBatchCancelFinished`: cancel on a finished batch is 409 and its `status` stays `finished`.
  - `TestBatchActionsUnknown`: retry and cancel on `nope` are 404.
  - `TestBatchesNeedAccess`: with `APP_ENV=production` and no `Authorize`, `GET /api/batches` is 403 (copy how `http_test.go` does this for another route).

- [ ] **Step 2: Run them and see them fail**

  Run: `go test -count=1 -run 'TestBatch' .`
  Expected: FAIL, the routes answer 404.

- [ ] **Step 3: Implement the four handlers in `http_batches.go`, register the routes in `p.routes`, and extract `listed`.**

- [ ] **Step 4: Run the suite**

  Run: `go test -count=1 ./...`
  Expected: PASS, pristine output.

- [ ] **Step 5: Commit** — `feat: add the batches API`

---

### Task 3: Batches screens and documents

**Files:**
- Modify: `frontend/src/api.ts`
- Create: `frontend/src/pages/Batches.tsx`
- Create: `frontend/src/pages/BatchDetail.tsx`
- Modify: `frontend/src/App.tsx`
- Modify: `frontend/src/pages/JobDetail.tsx`
- Modify: `frontend/src/pages/Jobs.tsx` or `frontend/src/components.tsx` (only to share the job table)
- Modify: `dist/` (rebuilt), `README.md`, `CHANGELOG.md`, `ROADMAP.md`

**Interfaces:**
- Consumes: the JSON of Task 2.

**Decisions:**
- Read `Failed.tsx`, `Jobs.tsx` and `components.tsx` first and reuse their table, paging, polling (`usePolling`), error and confirmation patterns.
- Routes `#/batches` and `#/batches/{id}`; "Batches" is the last navigation link and stays highlighted on a batch's screen.
- List columns: Name (the ID when `name` is empty, linking to the batch), Progress (bar and `82%`), Failed, Created, Status. A `gone` row shows "No longer stored" across Progress and Failed.
- Batch screen: name and ID, status, the four counts, the progress bar, the buttons, then the batch's jobs with paging, using the same job table as the Pending screen.
- Retry failed is enabled when `failed_jobs > 0` and status is `running` or `finished`. Cancel is enabled when status is `running`, and confirms inline the way the Failed screen's delete does. A 409's `message` is shown the way the Failed screen shows one. After either action, refresh at once.
- The progress bar is a `role="progressbar"` element with `aria-valuenow`, `aria-valuemin="0"`, `aria-valuemax="100"` and an accessible name.
- `JobDetail`: a non-empty `batch_id` links to `#/batches/{id}`.

- [ ] **Step 1: Add the `Batch` type and fetch and action functions to `api.ts`**, beside the failed-job ones.

- [ ] **Step 2: Build `Batches.tsx`, `BatchDetail.tsx`, the routes and navigation in `App.tsx`, and the link in `JobDetail.tsx`.**

- [ ] **Step 3: Check and build** (in `frontend/`)

  Run: `npm run types:check && npm run build`
  Expected: no type errors; `dist/` changes.

- [ ] **Step 4: Run the Go suite** (the built dashboard is embedded and tested)

  Run: `go test -count=1 ./...`
  Expected: PASS.

- [ ] **Step 5: Update the documents.**
  - `README.md`: a Batches section: what the two screens show, that retry and cancel are the framework's `RetryBatch` and `CancelBatch`, and that a batch is listed while queue-go still tracks one of its jobs.
  - `CHANGELOG.md`: the Batches screens and the new migration.
  - `ROADMAP.md`: project 2 is merged (table and section); project 3 is three slices (batches, alerts, tags and silencing) with batches "built on `feature/batches`"; link this design.

- [ ] **Step 6: Commit** — `feat: show batches on the dashboard`
