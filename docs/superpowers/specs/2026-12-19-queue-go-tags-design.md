# queue-go: tags and silencing (project 3 of 4, slice 3 of 3)

Date: 2026-12-19
Status: approved

## Intent

Let an application label its jobs (`user:5`, `invoice:812`) and find them
on the dashboard by label, and keep noisy job types out of the completed
list, as Horizon does.

## What the owner decided

- A job's tags come from a function in `Config`, called at dispatch with
  the job's name and JSON data (approach 1 of the declaration choice).
- Tags are stored in a `tags` column on `queue_go_jobs` and filtered by
  scanning it (approach 1 of the storage choice). The scan is a literal
  substring match, not `LIKE`; see Reading.
- The proposed scope was shown and not changed: a tag filter on the
  Pending, Completed and Failed lists; no "monitored tags" list;
  silencing by job name.

Everything else here is a call made on the owner's behalf.

## Goals

- `Config.Tags` labels each job once, when it is dispatched.
- A job's tags show on its detail page, and each one is a link.
- The Pending, Completed and Failed screens can be narrowed to one tag,
  and the filter is part of the URL so it can be bookmarked and shared.
- `Config.Silenced` keeps the named jobs out of the Completed list.
- Tagging adds no write to dispatching a job: the tags go in the insert
  that already happens.

## Non-goals

- A stored list of monitored tags, or a Monitoring screen. Horizon needs
  one because Redis cannot be searched by tag afterwards; here any tag
  can be searched at any time.
- A list of every tag in use, or autocomplete in the filter.
- Filtering by more than one tag, or by part of a tag.
- A `Tags()` method on the job type. queue-go only sees the stored
  payload, not the Go value.
- A Silenced screen or a "show silenced" switch.
- Tag filters on the Batches screens and the Metrics screens.
- Changing the tags of a job after it was dispatched.

## Anti-goals

- A `Tags` function that can break dispatching or the worker. Its panic
  is caught and logged, and the job is still tracked, with no tags.
- A filter where `%` or `_` in the tag acts as a wildcard, or that
  matches `user:5` against `user:50`.
- Silencing that hides a failure. A silenced job that fails is on the
  Failed screen like any other.

## Approaches

Declaring tags:

- **1. A function in `Config` (picked).** Works on every driver with
  what queue-go is already given, and allows per-record tags by reading
  IDs out of the JSON. Tagging lives in one function in the application's
  bootstrap code.
- **2. A `Tags()` method on the job.** Reads best, but queue-go would
  have to rebuild the job from its name and JSON: the application lists
  its job types twice, queue-go copies the framework's private naming
  rule, and model fields come back empty.
- **3. Static tags per job name.** Cannot produce `user:5`.

Storing tags:

- **1. A `tags` column (picked).** Written in the existing insert, one
  small migration, pruning unchanged. A filter scans the tracked jobs
  without an index; the table is bounded by retention and the scan runs
  only while a filter is open.
- **2. A `queue_go_job_tags` table indexed by tag.** Fast on a very
  large table, but one more insert per tag at dispatch and two tables to
  prune. It can replace the column later without changing `Config.Tags`
  or the dashboard.

## Design

### Settings

| Field | Environment | Default | Meaning |
| --- | --- | --- | --- |
| `Tags` | none | nil | `func(job Job) []string`. Nil tags nothing. |
| `Silenced` | none | nil | Job names left out of the Completed list. |

`Tags` receives a `Job` with `ID`, `Name`, `Connection`, `Queue`, `Data`
(the job's fields as JSON), `BatchID` and `DispatchedAt` set, and the
rest zero. `Silenced` holds full job names as stored
(`app/jobs.SendEmail`, or the job's `JobName`), which is what the
dashboard shows in a job name's tooltip and on the job page; the tables
show only the part after the last `/`. Neither is validated at startup.

### Recording

- `Job` gains `Tags []string`.
- A new migration, `2026_12_22_000000_add_tags_to_queue_go_jobs`, adds a
  `tags` text column to `queue_go_jobs`, not null, default empty. No
  index. Rows from before the migration have no tags.
- The column holds the tags each wrapped in newlines: `"\nuser:5\ninvoice:812\n"`,
  and the empty string for none. This lets a search for the substring
  `"\nuser:5\n"` match a whole tag.
- Before storing, each tag is trimmed; empty tags, duplicates and tags
  containing a newline are dropped. Order is kept. Case is kept.
- `Tags` is called when a job is pushed: a push and each job of a bulk
  push. A failed job that is retried is pushed again with the same ID,
  so its tags are computed again.
- `Tags` is not called when a worker reserves a job. `recordReserve`
  builds a row on every reservation and cannot tell whether a push came
  first, so calling it there would run it on every attempt. A job first
  seen at reserve (pushed before queue-go was installed, or whose push
  record was lost) has no tags, and a reserve never changes the tags a
  push stored.
- A panic in `Tags` is recovered around that one call and logged with
  the job's name; the row is written with no tags. In a bulk push the
  other jobs keep their tags.

Added after the branch review:

- A push always writes the tags, whatever the row's status. A worker can
  reserve, or even finish, a job before its push is recorded; the push
  must not lose the tags then.
- A tag containing a NUL byte or invalid UTF-8 is dropped too, since
  PostgreSQL would reject the whole insert.
- The `tags` column is written only when `Config.Tags` is set, so an
  application that has not run the migration yet still tracks its jobs.
  Its dashboard lists and job pages fail until it migrates.
- The Dashboard screen's failed-jobs panel also shows the Tag box;
  submitting it opens the filtered Failed screen.
- The Tag box keeps keyboard focus after it is submitted.

### Reading

- `GET /api/jobs` and `GET /api/failed` take an optional `tag` query
  parameter. Empty or missing means no filter. `total` and the pages are
  those of the filtered list.
- The match is a literal, case-sensitive substring search for the
  newline-wrapped tag, written as raw SQL per database: `instr(tags, ?)
  > 0` on SQLite, `strpos(tags, ?) > 0` on PostgreSQL, and a binary
  `instr` on MySQL and MariaDB. The framework's `WhereLike` cannot be
  used: it has no `ESCAPE` clause, and its case-sensitive form on SQLite
  becomes `GLOB`, where `%` and `_` stay wildcards. `WhereContains`
  ignores case.
- Every job in the API's JSON (lists, job detail, a batch's jobs, and
  the Failed list's rows, which have their own JSON type) gains `tags`,
  an array, empty when there are none.
- **Failed with a tag:** the framework's failed jobs are listed only
  when queue-go tracks them with that tag, so a failed job that was
  never tracked, or whose tracked row was pruned, is not in a filtered
  list. The tagged tracked IDs are read once and matched in Go against
  the framework's list, not passed back as a `WHERE IN`. `retryable_total` stays the count of every stored failed job.
- **Completed:** jobs whose name is in `Silenced` are left out, with or
  without a tag filter, and `total` does not count them. They are still
  recorded, still in Pending while they wait or run, still on the Failed
  screen if they fail, still in the statistics and in a batch's job
  list, and still reachable at `#/jobs/<id>`.

### Dashboard

- **Routing:** the hash is matched as a whole string today, so
  `#/pending?tag=x` shows "There is no such page." `App.tsx` splits the
  hash into a path and a query, routes and highlights the nav by the
  path, and passes the tag to the three list screens.
- **Job page:** a Tags row listing each tag as a link to
  `#/pending?tag=<tag>`; the row is absent when the job has none.
- **Pending, Completed, Failed:** a text box labelled "Tag" above the
  table. Submitting it sets `?tag=` in the hash; clearing it removes it.
  The three nav links keep the current tag when moving between these
  three screens, and drop it elsewhere. Changing the tag returns to
  page 1.
- **Failed with a tag:** the Retry all button is hidden, because it
  retries every failed job, not the filtered ones. Per-row Retry and
  Delete are unchanged.
- A filtered list with no rows says "No jobs with this tag."
- The job tables do not get a tags column; tags are seen on the job
  page.

### Documentation

- README: a Tags and silencing section with a `Config.Tags` example
  that reads an ID from the JSON, the filter, what silencing does and
  does not hide, and the two settings in the table. Note that the tag
  filter scans the tracked jobs, and that the migration must be run.
- CHANGELOG and ROADMAP: this slice built; project 3 complete once
  merged; the tags open question removed.

## Tests

- A pushed job and each job of a bulk push store the tags `Tags`
  returns, cleaned as above. A job first seen at reserve has none, and
  reserving a tagged job keeps its tags.
- A retried failed job gets its tags again.
- A panic in `Tags` leaves the job tracked without tags, and the other
  jobs of a bulk push tagged.
- `/api/jobs?tag=` returns only that tag's jobs with the right total;
  `user:5` does not match `user:50`; `%` and `_` are literal; case
  matters.
- `/api/failed?tag=` returns the stored and tracked-only failures with
  the tag and leaves out an untracked stored failure.
- Job JSON carries `tags`.
- A silenced job is absent from Completed and its total, present in
  Pending, Failed and by ID.
- The migration applies on SQLite; the frontend builds and its type
  check and lint pass.

## Left to the builder

- How `store` reaches `Config.Tags` (it is a stateless struct today).
- How the `tags` column is scanned into `Job.Tags`.
- The look of the tag box and the tag links, following the existing
  components.
- Wording in the README.
