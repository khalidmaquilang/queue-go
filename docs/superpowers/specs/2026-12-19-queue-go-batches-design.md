# queue-go: batches (project 3 of 4, slice 1 of 3)

Date: 2026-12-19
Status: awaiting approval

Project 3 ships as three slices, each designed on its own: batches (this
document), alerts, then tags and silencing.

## Intent

Show the application's job batches on the dashboard, as Horizon does: how
far each one is, what failed, and buttons to retry the failures or cancel
the batch.

## What the owner decided

- Finish the whole roadmap before any release.
- The batch list comes from `queue_go_jobs` (approach A below).

Everything else here is a call made on the owner's behalf.

## Goals

- A Batches screen listing batches, newest first, 50 a page: name (or ID
  when unnamed), progress bar and percentage, failed count, created time
  and status (Running, Finished or Cancelled).
- A batch screen: the same figures, total / pending / processed / failed
  counts, the batch's tracked jobs, and Retry failed and Cancel buttons.
- A job's batch ID on the job screen links to its batch.
- No new table and no extra write per job.

## Non-goals

- Listing batches that have no tracked job (dispatched before queue-go
  was installed, or whose jobs were all pruned).
- Pruning the framework's batch tables. The application does that with
  `queue.PruneBatches`.
- Creating batches, or adding jobs to one, from the dashboard.

## Anti-goals

- Reading or writing the framework's `job_batches` and `job_batch_jobs`
  tables directly.
- A retry or cancel that behaves differently from `queue.RetryBatch` and
  `queue.CancelBatch` called from code.

## Approaches

- **A. List from `queue_go_jobs` (picked).** The distinct non-empty
  `batch_id` values, ordered by each batch's earliest `dispatched_at`,
  newest first; `queue.FindBatch` supplies each row's figures. Public
  framework calls only. A batch leaves the list when its last tracked job
  is pruned, like every other screen.
- **B. Read `job_batches` directly.** One query, and batches outlive
  their jobs, but it depends on the framework's private table layout.
  Rejected for that reason; the roadmap already lists one such
  dependency as a gap.

## Design

### Storage

One new migration, `2026_12_21_000000_index_queue_go_jobs_batch`, adds an
index on `(batch_id, dispatched_at)` to `queue_go_jobs`. It serves both
the list (group by `batch_id`) and a batch's jobs (`batch_id = ?`). The
first migration stays untouched.

### API

All under the existing prefix and access check.

| Route | Returns |
| --- | --- |
| `GET /api/batches?page=` | a page of batches, and `reason` when batches are not stored |
| `GET /api/batches/{id}?page=` | the batch and a page of its jobs (the existing listed-job shape) |
| `POST /api/batches/{id}/retry` | `{retried: n}` |
| `POST /api/batches/{id}/cancel` | no content |

- A batch is the framework's `queue.Batch` JSON (it already carries
  `processed_jobs` and `progress`) plus `status`.
- `status` is `cancelled` when `cancelled_at` is set, else `finished`
  when `finished_at` is set, else `running`.
- A listed batch that `FindBatch` no longer finds (the application pruned
  it) is returned with its ID and `status: "gone"`; the screen shows
  "No longer stored" in place of its figures. Its batch screen still
  lists the tracked jobs, with both buttons disabled.
- `GET /api/batches/{id}` is 404 only when the framework has no such
  batch and no tracked job carries the ID.
- With no batch store configured, the list is empty with the reason
  "This application does not store batches.", and retry and cancel
  answer 409 with it, as the Failed screen does for failed jobs.
- A framework refusal (retrying a cancelled batch, failed jobs not kept)
  is a 409 carrying the framework's message.

### Screens

- "Batches" joins the navigation after "Failed". Routes `#/batches` and
  `#/batches/{id}`.
- Both screens poll like the others.
- Retry failed is enabled when the batch has failed jobs, is not
  cancelled, and exists. Cancel is enabled while it is running. Cancel
  asks for confirmation the way the Failed screen's delete does.
- After either action the screen refetches at once.

### Cost

- Per job: the extra index entry on insert, nothing else.
- Per poll of the Batches screen, only while it is open: one grouped
  query and up to 50 primary-key lookups through `FindBatch`.

## Left to the builder

- Names and layout of handlers, store functions and components, matching
  the files beside them.
- The progress bar's markup, with an accessible name and value.
- Whether the batch's job list reuses the `Jobs` table component or
  shares its row.

## Verification

- HTTP tests in the style of `http_test.go`: list order and paging, a
  gone batch, no batch store, retry, retry refused, cancel, 404.
- The suite passes on SQLite and PostgreSQL; frontend types and the built
  dashboard check pass.
- Click through both screens in the development application with a real
  batch: one running, one with failures retried, one cancelled.

## Documents

- README: the Batches screen.
- CHANGELOG.
- ROADMAP: project 2 is merged; project 3 is split into its three
  slices, with batches marked built.
