# Tags and Silencing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Label jobs at dispatch through `Config.Tags`, filter the Pending, Completed and Failed screens by one tag, and keep `Config.Silenced` job names out of the Completed list.

**Architecture:** Tags are stored newline-wrapped in a new `tags` text column on `queue_go_jobs`, written by the push that already inserts the row. The list endpoints take `?tag=` and match it with a literal, case-sensitive substring search in raw SQL per database. The dashboard's hash router learns to split a path from a query so the tag lives in the URL.

**Tech Stack:** Go, `go.laravel.com` v0.4.0 (`db`, `schema`, `web`); React 19 + TypeScript + Tailwind built with Vite into `dist/`, which is committed and embedded.

**Spec:** `docs/superpowers/specs/2026-12-19-queue-go-tags-design.md`

## Global Constraints

- Work in `D:\Project Go\queue-go\queuego` on branch `feature/tags`. Go checks: `go test ./... && go vet ./... && gofmt -l .` (gofmt prints nothing). Frontend checks, from `frontend/`: `npm run types:check && npm run build`; commit the rebuilt `dist/`.
- Framework APIs come from the installed docs at `C:\Users\User\go\pkg\mod\go.laravel.com@v0.4.0\docs\`. Do not guess them from Laravel PHP.
- Stored form: each tag wrapped in `\n`, e.g. `"\nuser:5\ninvoice:812\n"`; the empty string for none.
- Cleaning: trim each tag; drop empty tags, duplicates and tags containing `\n`; keep order and case.
- The filter is exact and case-sensitive, with `%` and `_` literal. Do not use `WhereLike` or `WhereContains`.
- `Tags` is called on push and bulk push only, never on reserve; a reserve never changes stored tags.
- A panic in `Tags` is recovered around that one call, logged with the job's name, and the job is written with no tags.
- `Silenced` holds full stored job names and hides them from the Completed list only.
- No index on `tags`, no new table, no extra write per job.
- Match the sibling files: comments only for a non-obvious why.

## Review Focus

- An application that upgrades and has not run the migration yet: jobs must still be tracked. The push row carries `tags` only when `Config.Tags` is set. (Task 1, `TestWithoutATagsFunctionThePushDoesNotNeedTheColumn`.)
- A tag in the URL with characters that need encoding (`#`, `&`, `%`, a space, non-ASCII): it round-trips through the hash and the API unchanged. (Task 2 test for the API; Task 3 uses `encodeURIComponent`/`URLSearchParams` and is checked by hand.)
- A `tag` parameter that is empty or only whitespace: no filter. (Task 2, `TestABlankTagDoesNotFilter`.)
- A filtered Failed list longer than one page mixing stored and tracked-only failures: totals and pages are those of the filtered list. (Task 2, `TestFailedJobsFilterByTag`.)
- Changing the tag while on page 3: the list returns to page 1 instead of showing an empty page. (Task 3, by hand.)

---

### Task 1: Record tags

**Files:**
- Modify: `migrations/migrations.go`, `config.go`, `store.go`, `queuego.go`
- Test: `tracking_test.go` or a new `tags_test.go` (package `queuego_test`), following `tracking_test.go`'s helpers (`dispatch`, `newApp`)

**Interfaces:**
- Produces:
  - Migration `2026_12_22_000000_add_tags_to_queue_go_jobs`: `tags` text column on `queue_go_jobs`, not null, default `''`.
  - `Config.Tags func(job Job) []string` and `Config.Silenced []string` (Silenced is only declared here; Task 2 uses it).
  - `Job.Tags []string`, filled wherever a `Job` is read (`findJob`, `listJobs`, `jobsByID`, `batchJobs`).
  - `func wrapTags(tags []string) string` (cleans, then wraps) and its inverse used when reading, both in `store.go`.

- [ ] **Step 1: Write the failing tests.** Each builds an app with `queuego.New(func(cfg *queuego.Config) { cfg.Tags = … })` and reads the job back with `queuego.From(ctx).Job(ctx, id)`.
  - `TestAPushedJobStoresItsTags`: `Tags` returns `[]string{" user:5 ", "", "user:5", "a\nb", "Invoice"}`; the job's `Tags` equal `[]string{"user:5", "Invoice"}`. Assert the function received a `Job` with `Name`, `Connection`, `Queue` and non-empty `Data` set.
  - `TestEachJobOfABulkPushStoresItsTags`: `queue.Bulk` (see `docs/queues.md`, "Dispatching jobs in bulk") of two jobs; `Tags` returns `[]string{job.ID}`; each job has its own ID as its only tag.
  - `TestReservingAJobKeepsItsTags`: dispatch a tagged job, run the worker once the way `tracking_test.go` does; the completed job still has its tags, and the function was called once.
  - `TestARetriedJobIsTaggedAgain`: dispatch `queuego.AlwaysFails{}` with a `Tags` that returns a counter value, work it until it fails, retry it as `http_test.go` does; the job's tag is the second value.
  - `TestAPanicInTagsLeavesTheJobTracked`: `Tags` panics for one job of a bulk push of two; both are tracked, the other keeps its tags, the panicking one has none.
  - `TestWithoutATagsFunctionThePushDoesNotNeedTheColumn`: default config; drop the column in the test (`schema.Alter(ctx, "queue_go_jobs", func(t *schema.Blueprint) { t.DropColumn("tags") })`), dispatch a job; it is tracked.
  - `TestAJobWithoutTagsHasNone`: default config; `Job.Tags` is empty (nil or zero length).

- [ ] **Step 2: Run them.** `go test . -run "Tags|Tagged|TheColumn"` — expect compile failures on `cfg.Tags` and `Job.Tags`.

- [ ] **Step 3: Implement.**
  - Migration: `schema.Alter` adding the column, appended to `migrations.All`.
  - `Config`: the two fields with doc comments; no validation.
  - `store` gains a `tags func(Job) []string` field; `Register` sets `p.rec = store{tags: cfg.Tags}`. Every other `store{}` use stays as it is.
  - `recordPush` and `recordPushBulk` set `row["tags"]` only when `s.tags != nil`, from a helper that calls the function under `defer recover()`, logs with `slog.ErrorContext(ctx, "queuego couldn't tag a job", "job", name, "error", …)`, and returns `wrapTags` of the result. `recordReserve` is not changed: its upsert names its own columns, so stored tags survive.
  - Reading: scan the column into `Job.Tags`. Check how `Get[Job]` maps a text column to a field (`docs/queries.md`, `docs/models.md`); if a `[]string` field cannot be scanned directly, give `Job` a named field type with `Scan`, or select into a row struct and convert. Record which in the ledger.

- [ ] **Step 4: Run everything.** `go test ./... && go vet ./... && gofmt -l .` — expect PASS, no gofmt output.

- [ ] **Step 5: Commit.** `git commit -am "feat: tag jobs when they are dispatched"` (add the new test file).

---

### Task 2: Filter by tag and silence jobs in the API

**Files:**
- Modify: `store.go`, `http.go`
- Test: a new `http_tags_test.go` (package `queuego_test`), using `insertTracked` from `http_stats_test.go` plus a direct `db.Table("queue_go_jobs").WhereEq("id", id).Update(ctx, db.Values{"tags": "\nuser:5\n"})` to tag rows.

**Interfaces:**
- Consumes: Task 1's column, `Job.Tags`, `Config.Silenced`.
- Produces:
  - `GET /api/jobs?status=&page=&tag=` and `GET /api/failed?page=&tag=`.
  - `"tags": []` on `jobJSON` and `failedJSON` (always an array, never null).
  - `func (store) listJobs(ctx context.Context, statuses []Status, page int, tag string, silenced []string) ([]Job, int64, error)`.
  - `func (store) taggedIDs(ctx context.Context, tag string) (map[string]bool, error)` — the IDs of the failed tracked jobs with the tag.
  - `func hasTag(q *db.Query, tag string) *db.Query` — the per-database substring condition.

- [ ] **Step 1: Write the failing tests.**
  - `TestJobsFilterByTag`: pending jobs tagged `user:5`, `user:50`, `user_5`, `USER:5` and one untagged. `?tag=user:5` returns only the first with `total == 1`; `?tag=user_5` only the third; `?tag=user%` returns none.
  - `TestATagThatNeedsEncodingFilters`: a job tagged `a b&c#d%é`; `?tag=` + `url.QueryEscape` of it returns that job.
  - `TestABlankTagDoesNotFilter`: `?tag=` and `?tag=%20` return every pending job.
  - `TestJobsCarryTheirTags`: `/api/jobs`, `/api/jobs/{id}` and a batch's jobs (`/api/batches/{id}`, as `http_batches_test.go` sets one up) have `tags` as an array: the stored tags, or `[]`.
  - `TestFailedJobsFilterByTag`: one stored failure that is tracked and tagged, one stored failure that is tracked and untagged, one stored failure with no tracked row, and one tracked-only tagged failure (see `http_test.go` for how each kind is made). `?tag=` returns the two tagged ones with `total == 2`, each with `tags`, and `retryable_total` is still 3.
  - `TestSilencedJobsStayOutOfCompleted`: `cfg.Silenced = []string{"app.Noisy"}`; completed, pending and failed rows named `app.Noisy` and a completed `app.Job`. Completed lists only `app.Job` with `total == 1`, with and without a matching tag; Pending and Failed still list `app.Noisy`; `/api/jobs/{id}` still serves it.

- [ ] **Step 2: Run them.** `go test . -run "Tag|Silenced"` — expect failures (unfiltered lists, missing `tags` key).

- [ ] **Step 3: Implement.**
  - `hasTag`: trim the tag; search for `"\n"+tag+"\n"` with raw SQL chosen by the connection's driver name: `instr(tags, ?) > 0` on SQLite, `strpos(tags, ?) > 0` on PostgreSQL, `instr(tags, binary ?) > 0` on MySQL and MariaDB. Find how to read the driver name and add a raw condition in `docs/queries.md`.
  - `listJobs`: apply `hasTag` when the tag is not blank, and `WhereNotIn("name", silenced)` when the statuses are exactly `[StatusCompleted]` and `silenced` is not empty.
  - `jobs` handler: pass `r.URL.Query().Get("tag")` and `p.config.Silenced`.
  - `failed` handler: when the tag is not blank, drop from `stored` every job not in `taggedIDs`, and build `failedIDs` from tagged jobs only; leave `RetryableTotal` as the count before filtering. Fill `tags` on both kinds of row from the tracked job.
  - `newJobJSON`: `Tags` as a non-nil slice.

- [ ] **Step 4: Run everything.** `go test ./... && go vet ./... && gofmt -l .` — expect PASS.

- [ ] **Step 5: Commit.** `git add -A && git commit -m "feat: filter jobs by tag and silence job names in the API"`

---

### Task 3: Dashboard

**Files:**
- Modify: `frontend/src/App.tsx`, `frontend/src/api.ts`, `frontend/src/components.tsx`, `frontend/src/pages/Jobs.tsx`, `frontend/src/pages/Failed.tsx`, `frontend/src/pages/JobDetail.tsx`
- Rebuild: `dist/`

**Interfaces:**
- Consumes: Task 2's `?tag=` and `tags` arrays.
- Produces:
  - `api.ts`: `tags: string[]` on `Job` and `FailedJob`; `getJobs(status, page, tag)` and `getFailed(page, tag)`, adding `&tag=${encodeURIComponent(tag)}` when the tag is not empty.
  - `components.tsx`: `tagHref(path: '/pending' | '/completed' | '/failed', tag: string): string`, returning `#${path}` or `#${path}?tag=<encoded>`; and `TagFilter({ path, tag })`, a small form with a text input labelled "Tag", a Filter button, and a Clear link when a tag is set, which navigates by setting `window.location.hash = tagHref(path, value.trim())`.
  - `Jobs({ status, tag })` and `Failed({ tag })`.

- [ ] **Step 1: Routing in `App.tsx`.** Split the hash at the first `?` into `path` and a `URLSearchParams`. Route and compute `active` by `path`. Read `tag` from the query (empty when absent). Render `<Jobs key={`pending?${tag}`} status="pending" tag={tag} />`, the same for completed, and `<Failed key={tag} tag={tag} />`: the key resets the page to 1 when the tag changes. The Pending, Completed and Failed nav links use `tagHref` with the current tag while the current path is one of those three; every other link is unchanged.

- [ ] **Step 2: `Jobs.tsx` and `Failed.tsx`.** Render `TagFilter` above the table in both. Pass the tag to `getJobs`/`getFailed` and include it in the `useCallback` dependencies. With a tag and no rows on page 1, show "No jobs with this tag." in place of the usual empty text. In `Failed.tsx`, do not render the Retry all action while a tag is set.

- [ ] **Step 3: `JobDetail.tsx`.** After the Batch field, a `Tags` field shown only when `job.tags.length > 0`, each tag a link to `tagHref('/pending', tag)`, styled like the existing links.

- [ ] **Step 4: Verify.** From `frontend/`: `npm run types:check && npm run build` — both succeed. Then `go test ./...` from the package root (the dashboard test serves `dist/`).

- [ ] **Step 5: Check it in a browser.** In the development application (`D:\Project Go\queue-go`): set a `Tags` function in `bootstrap/app.go`, run `laravel migrate`, start the server and worker, dispatch tagged jobs, and confirm: the job page lists tags; a tag link opens a filtered Pending list; the box filters all three screens and the nav keeps the tag between them; a tag containing `#`, `&` and a space works; changing the tag on a later page returns to page 1; Retry all is hidden on a filtered Failed screen. If the application cannot be run, say so in the ledger and the final message.

- [ ] **Step 6: Commit.** `git add -A && git commit -m "feat: filter by tag on the dashboard"`

---

### Task 4: Documentation

**Files:**
- Modify: `README.md`, `CHANGELOG.md`, `ROADMAP.md`

- [ ] **Step 1: README.** A **Tags and silencing** section after Alerts:
  - a `cfg.Tags` example that unmarshals `job.Data` to read an ID and returns `[]string{"user:" + id}`, noting that `Data` holds the job's exported fields as JSON and a model field is stored as its ID;
  - that `Tags` runs once when a job is pushed, in the process that dispatches it, so it should be quick and have no side effects; a job retried from Failed is tagged again; a job pushed before the function was set has no tags;
  - the filter: one tag, exact, case-sensitive, kept in the URL; where tags are shown;
  - that a filtered Failed list leaves out failures queue-go no longer tracks, and hides Retry all;
  - that the filter scans the tracked jobs without an index;
  - `cfg.Silenced`: full job names (the tooltip on a job's name, or its job page), hidden from Completed only.

  Add both settings to the table, the new migration to the install step's migration note, and take "tags" out of the "no tags or worker supervision yet" line.

- [ ] **Step 2: CHANGELOG.** A `### Tags and silencing` section under `## Unreleased`, above `### Alerts`, including the migration name and "run `migrate` after upgrading".

- [ ] **Step 3: ROADMAP.** Alerts merged ([#4](https://github.com/khalidmaquilang/queue-go/pull/4)); tags and silencing built on `feature/tags` with a link to the design; the tags open question removed; the line under the table says only project 4 is an outline.

- [ ] **Step 4: Commit.** `git commit -am "docs: document tags and silencing"`
