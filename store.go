package queuego

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusDelayed   Status = "delayed"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

// Job is a tracked job as the dashboard shows it.
type Job struct {
	ID, Name, Connection, Queue string
	Status                      Status
	Data                        []byte
	BatchID                     string
	DispatchedAt                time.Time
	AvailableAt                 *time.Time
	ReservedAt                  *time.Time
	FinishedAt                  *time.Time
	Attempts                    int
	Error                       string
	// BackendFailed is set when the job's backend, such as Laravel Cloud,
	// kept its permanent failure instead of the application.
	BackendFailed bool
	UpdatedAt     time.Time
	// Tags are the tags the job was dispatched with.
	Tags []string `db:"-"`
}

// jobRow is a Job as the table stores it.
type jobRow struct {
	Job
	RawTags string `db:"tags"`
}

func (r jobRow) job() Job {
	r.Tags = unwrapTags(r.RawTags)

	return r.Job
}

func jobsOf(rows []jobRow) []Job {
	jobs := make([]Job, len(rows))
	for i, r := range rows {
		jobs[i] = r.job()
	}

	return jobs
}

// Attempt is one run of a job.
type Attempt struct {
	JobID     string
	Number    int
	StartedAt time.Time
	Duration  time.Duration
	Outcome   string
	Error     string
}

// store records jobs in the package's tables, on the default database and
// outside the caller's transaction, so a rolled-back request doesn't erase
// what the queue did.
type store struct {
	tags func(Job) []string
}

var _ recorder = store{}

const (
	jobsTable     = "queue_go_jobs"
	attemptsTable = "queue_go_attempts"
)

func (s store) recordPush(ctx context.Context, connection, queue string, payload []byte, delay time.Duration) error {
	p, ok := parsePayload(payload)
	if !ok {
		return nil
	}
	ctx = defaultDatabase(ctx)
	now := date.Now(ctx)
	row := newRow(p, connection, queue, now)
	row["status"], row["available_at"] = waiting(now, delay)
	s.tag(ctx, row, connection, queue, p)

	return upsertPushed(ctx, []db.Values{row})
}

// bulkRows is how many jobs one statement of a bulk push writes.
const bulkRows = 500

func (s store) recordPushBulk(ctx context.Context, connection, queue string, payloads [][]byte) error {
	ctx = defaultDatabase(ctx)
	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(payloads))
	for _, payload := range payloads {
		if p, ok := parsePayload(payload); ok {
			row := newRow(p, connection, queue, now)
			s.tag(ctx, row, connection, queue, p)
			rows = append(rows, row)
		}
	}
	for chunk := range slices.Chunk(rows, bulkRows) {
		if err := upsertPushed(ctx, chunk); err != nil {
			return err
		}
	}

	return nil
}

// tag sets the row's tags when the application names any. A panic in the
// application's function leaves the job untagged instead of untracked.
func (s store) tag(ctx context.Context, row db.Values, connection, queue string, p jobPayload) {
	if s.tags == nil {
		return
	}
	row["tags"] = ""
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "queuego couldn't tag a job", "job", p.Name, "error", fmt.Errorf("panic: %v", r))
		}
	}()
	row["tags"] = wrapTags(s.tags(Job{ID: p.ID, Name: p.Name, Connection: connection, Queue: queue, Data: p.Data, BatchID: p.BatchID, DispatchedAt: row["dispatched_at"].(time.Time)}))
}

// wrapTags is the stored form of tags: each one between newlines.
func wrapTags(tags []string) string {
	var kept []string
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" && !strings.ContainsAny(tag, "\n\x00") && utf8.ValidString(tag) && !slices.Contains(kept, tag) {
			kept = append(kept, tag)
		}
	}
	if kept == nil {
		return ""
	}

	return "\n" + strings.Join(kept, "\n") + "\n"
}

func unwrapTags(stored string) []string {
	if stored == "" {
		return nil
	}

	return strings.Split(strings.Trim(stored, "\n"), "\n")
}

// upsertPushed writes pushed jobs. A push can be recorded after the worker
// took the job, or after it finished, so an existing row is overwritten only
// while it waits, or once it failed: a retried job reuses its ID.
func upsertPushed(ctx context.Context, rows []db.Values) error {
	set := db.Values{}
	for column := range rows[0] {
		if column == "tags" {
			// Only a push carries tags, so a push that arrives late still stores them.
			set[column] = db.Excluded(column)
		} else if column != "id" {
			set[column] = ifStatus(column, db.Excluded(column), StatusPending, StatusDelayed, StatusFailed)
		}
	}
	_, err := db.Table(jobsTable).UpsertSet(ctx, rows, []string{"id"}, set)

	return err
}

// ifStatus is the SQL that an upsert sets column to: value when the existing
// row has one of the statuses, and the column's own value otherwise.
func ifStatus(column string, value any, statuses ...Status) db.Expr {
	args := make([]any, 0, len(statuses)+1)
	for _, s := range statuses {
		args = append(args, string(s))
	}
	args = append(args, value)
	in := strings.TrimSuffix(strings.Repeat("?, ", len(statuses)), ", ")

	return db.Raw("case when "+jobsTable+".status in ("+in+") then ? else "+jobsTable+"."+column+" end", args...)
}

func (store) recordReserve(ctx context.Context, connection, queue string, payload []byte, attempts int) error {
	p, ok := parsePayload(payload)
	if !ok {
		return nil
	}
	ctx = defaultDatabase(ctx)
	now := date.Now(ctx)
	row := newRow(p, connection, queue, now)
	row["status"] = string(StatusRunning)
	row["attempts"] = attempts
	row["reserved_at"] = now

	// A reservation recorded after the job finished leaves it finished.
	unfinished := []Status{StatusPending, StatusDelayed, StatusRunning}
	_, err := db.Table(jobsTable).UpsertSet(ctx, []db.Values{row}, []string{"id"}, db.Values{
		"status":      ifStatus("status", db.Excluded("status"), unfinished...),
		"attempts":    ifStatus("attempts", db.Excluded("attempts"), unfinished...),
		"reserved_at": ifStatus("reserved_at", db.Raw("coalesce("+jobsTable+".reserved_at, ?)", db.Excluded("reserved_at")), unfinished...),
		"updated_at":  ifStatus("updated_at", db.Excluded("updated_at"), unfinished...),
	})

	return err
}

func (store) recordRelease(ctx context.Context, payload []byte, delay time.Duration) error {
	p, ok := parsePayload(payload)
	if !ok {
		return nil
	}
	ctx = defaultDatabase(ctx)
	now := date.Now(ctx)
	status, availableAt := waiting(now, delay)

	// Another worker may have finished the job since this one released it.
	_, err := db.Table(jobsTable).
		WhereEq("id", p.ID).
		WhereNotIn("status", []string{string(StatusCompleted), string(StatusFailed)}).
		Update(ctx, db.Values{
			"status":       status,
			"available_at": availableAt,
			"updated_at":   now,
		})

	return err
}

func (store) recordSettled(ctx context.Context, payload []byte) error {
	p, ok := parsePayload(payload)
	if !ok {
		return nil
	}

	return complete(defaultDatabase(ctx), p.ID)
}

func (store) recordBackendFailure(ctx context.Context, payload []byte) error {
	p, ok := parsePayload(payload)
	if !ok {
		return nil
	}
	ctx = defaultDatabase(ctx)
	if _, err := db.Table(jobsTable).WhereEq("id", p.ID).Update(ctx, db.Values{"backend_failed": true}); err != nil {
		return err
	}

	return complete(ctx, p.ID)
}

func (store) recordClear(ctx context.Context, connection, queue string) error {
	ctx = defaultDatabase(ctx)
	cleared := func(q *db.Query) *db.Query {
		return q.
			WhereEq("connection", connection).
			WhereEq("queue", queue).
			WhereIn("status", []string{string(StatusPending), string(StatusDelayed)})
	}
	if _, err := db.Table(attemptsTable).WhereIn("job_id", cleared(db.Table(jobsTable).Select("id"))).Delete(ctx); err != nil {
		return err
	}
	_, err := cleared(db.Table(jobsTable)).Delete(ctx)

	return err
}

func (store) recordProcessed(ctx context.Context, e queue.JobProcessed) error {
	ctx = defaultDatabase(ctx)
	now := date.Now(ctx)
	id := string(e.Job.ID)
	if id == "" {
		return nil
	}
	// The listeners hear every job on every connection, tracked or not.
	tracked, err := db.Table(jobsTable).WhereEq("id", id).Exists(ctx)
	if err != nil || !tracked {
		return err
	}
	var message string
	if e.Err != nil {
		message = e.Err.Error()
	}

	err = db.Table(attemptsTable).Insert(ctx, db.Values{
		"job_id":      id,
		"number":      e.Job.Attempt,
		"started_at":  now.Add(-e.Duration),
		"duration_ms": e.Duration.Milliseconds(),
		"outcome":     e.Outcome.String(),
		"error":       message,
	})
	if err != nil {
		return err
	}

	switch e.Outcome {
	case queue.Succeeded, queue.Deleted, queue.Debounced, queue.MissingModels:
		return complete(ctx, id)
	case queue.Failed:
		return fail(ctx, id, message)
	}

	return nil
}

func (store) recordFailed(ctx context.Context, e queue.JobFailed) error {
	id := string(e.Job.ID)
	if id == "" {
		return nil
	}
	var message string
	if e.Err != nil {
		message = e.Err.Error()
	}

	return fail(defaultDatabase(ctx), id, message)
}

func (store) findJob(ctx context.Context, id string) (Job, []Attempt, bool, error) {
	ctx = defaultDatabase(ctx)
	job, err := db.Table(jobsTable).WhereEq("id", id).First[jobRow](ctx)
	if db.IsNotFound(err) {
		return Job{}, nil, false, nil
	}
	if err != nil {
		return Job{}, nil, false, err
	}

	list, err := attemptsOf(ctx, []string{id})
	if err != nil {
		return Job{}, nil, false, err
	}

	return job.job(), list, true, nil
}

// attemptsOf returns the attempts of the jobs, in the order they ran. A
// retried failed job numbers its attempts from 1 again.
func attemptsOf(ctx context.Context, ids []string) ([]Attempt, error) {
	rows, err := db.Table(attemptsTable).WhereIn("job_id", ids).OrderBy("started_at").OrderBy("number").Get[attemptRow](ctx)
	if err != nil {
		return nil, err
	}
	list := make([]Attempt, len(rows))
	for i, r := range rows {
		list[i] = Attempt{
			JobID:     r.JobID,
			Number:    r.Number,
			StartedAt: r.StartedAt,
			Duration:  time.Duration(r.DurationMS) * time.Millisecond,
			Outcome:   r.Outcome,
			Error:     r.Error,
		}
	}

	return list, nil
}

// lastAttempts returns the last attempt of each of the jobs that has one,
// keyed by job id.
func (store) lastAttempts(ctx context.Context, ids []string) (map[string]Attempt, error) {
	attempts, err := attemptsOf(defaultDatabase(ctx), ids)
	if err != nil {
		return nil, err
	}
	last := make(map[string]Attempt, len(ids))
	for _, a := range attempts {
		last[a.JobID] = a
	}

	return last, nil
}

type attemptRow struct {
	JobID      string
	Number     int
	StartedAt  time.Time
	DurationMS int64 `db:"duration_ms"`
	Outcome    string
	Error      string
}

// newRow is the job's row as a push or a reserve with no earlier push would
// write it; callers adjust it to the event.
func newRow(p jobPayload, connection, queue string, now time.Time) db.Values {
	dispatched := p.DispatchedAt
	if dispatched.IsZero() {
		dispatched = now
	}
	data := string(p.Data)
	if data == "" {
		data = "null"
	}

	return db.Values{
		"id":             p.ID,
		"name":           p.Name,
		"connection":     connection,
		"queue":          queue,
		"status":         string(StatusPending),
		"data":           data,
		"batch_id":       p.BatchID,
		"dispatched_at":  dispatched,
		"available_at":   nil,
		"reserved_at":    nil,
		"finished_at":    nil,
		"attempts":       0,
		"error":          "",
		"backend_failed": false,
		"updated_at":     now,
	}
}

// waiting is the status and available time of a job that waits for a worker.
func waiting(now time.Time, delay time.Duration) (string, any) {
	if delay > 0 {
		return string(StatusDelayed), now.Add(delay)
	}

	return string(StatusPending), nil
}

// complete marks the job completed, unless it already failed.
func complete(ctx context.Context, id string) error {
	now := date.Now(ctx)
	_, err := db.Table(jobsTable).WhereEq("id", id).Where("status", "<>", string(StatusFailed)).Update(ctx, db.Values{
		"status":      string(StatusCompleted),
		"finished_at": now,
		"updated_at":  now,
	})

	return err
}

func fail(ctx context.Context, id, message string) error {
	now := date.Now(ctx)
	_, err := db.Table(jobsTable).WhereEq("id", id).Update(ctx, db.Values{
		"status":      string(StatusFailed),
		"finished_at": now,
		"error":       message,
		"updated_at":  now,
	})

	return err
}

const perPage = 50

// listJobs returns one page of the jobs with any of the statuses and how many
// such jobs there are. Completed jobs come newest change first, the others
// newest dispatch first.
func (store) listJobs(ctx context.Context, statuses []Status, page int, tag string, silenced []string) ([]Job, int64, error) {
	ctx = defaultDatabase(ctx)
	names := make([]string, len(statuses))
	for i, s := range statuses {
		names[i] = string(s)
	}
	q := db.Table(jobsTable).WhereIn("status", names)
	if strings.TrimSpace(tag) != "" {
		q = hasTag(ctx, q, tag)
	}
	order := "dispatched_at"
	if slices.Equal(statuses, []Status{StatusCompleted}) {
		order = "updated_at"
		if len(silenced) > 0 {
			q = q.WhereNotIn("name", silenced)
		}
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	jobs, err := q.OrderByDesc(order).OrderByDesc("id").ForPage(page, perPage).Get[jobRow](ctx)

	return jobsOf(jobs), int64(total), err
}

// hasTag keeps the jobs with the tag. A substring search, not LIKE, so the
// tag's % and _ stay literal and the case matters on every database.
func hasTag(ctx context.Context, q *db.Query, tag string) *db.Query {
	needle := "\n" + strings.TrimSpace(tag) + "\n"
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		return q.WhereRaw("strpos(tags, ?) > 0", needle)
	case db.MySQL, db.MariaDB:
		return q.WhereRaw("instr(tags, binary ?) > 0", needle)
	}

	return q.WhereRaw("instr(tags, ?) > 0", needle)
}

// taggedIDs returns the ids of the tracked failed jobs with the tag.
func (store) taggedIDs(ctx context.Context, tag string) (map[string]bool, error) {
	ctx = defaultDatabase(ctx)
	found, err := hasTag(ctx, db.Table(jobsTable).WhereEq("status", string(StatusFailed)), tag).Pluck[string](ctx, "id")
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(found))
	for _, id := range found {
		ids[id] = true
	}

	return ids, nil
}

// failedIDs returns the ids of the tracked jobs that failed, or with
// backendOnly of those whose backend kept the failure, newest change first.
func (store) failedIDs(ctx context.Context, backendOnly bool) ([]string, error) {
	q := db.Table(jobsTable).WhereEq("status", string(StatusFailed))
	if backendOnly {
		q = q.WhereEq("backend_failed", true)
	}

	return q.OrderByDesc("updated_at").OrderByDesc("id").Pluck[string](defaultDatabase(ctx), "id")
}

// jobsByID returns the tracked jobs with the ids, keyed by id.
func (store) jobsByID(ctx context.Context, ids []string) (map[string]Job, error) {
	jobs, err := db.Table(jobsTable).WhereIn("id", ids).Get[jobRow](defaultDatabase(ctx))
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Job, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j.job()
	}

	return byID, nil
}

// queueCount is how many unfinished jobs a queue holds.
type queueCount struct {
	Connection, Queue string
	Pending, Delayed  int64
	Running           int64
}

// queueCounts counts the tracked jobs that haven't finished, per connection
// and queue.
func (store) queueCounts(ctx context.Context) ([]queueCount, error) {
	rows, err := db.Table(jobsTable).
		Select("connection", "queue", "status").
		SelectRaw("count(*) as total").
		WhereIn("status", []string{string(StatusPending), string(StatusDelayed), string(StatusRunning)}).
		GroupBy("connection", "queue", "status").
		OrderBy("connection").OrderBy("queue").
		Get[struct {
		Connection, Queue, Status string
		Total                     int64
	}](defaultDatabase(ctx))
	if err != nil {
		return nil, err
	}

	var counts []queueCount
	for _, r := range rows {
		if n := len(counts); n == 0 || counts[n-1].Connection != r.Connection || counts[n-1].Queue != r.Queue {
			counts = append(counts, queueCount{Connection: r.Connection, Queue: r.Queue})
		}
		c := &counts[len(counts)-1]
		switch Status(r.Status) {
		case StatusPending:
			c.Pending = r.Total
		case StatusDelayed:
			c.Delayed = r.Total
		case StatusRunning:
			c.Running = r.Total
		}
	}

	return counts, nil
}

// batchIDs returns one page of the ids of the batches that have tracked jobs
// and how many such batches there are, newest first. A batch is dated by its
// earliest job.
func (store) batchIDs(ctx context.Context, page int) ([]string, int64, error) {
	ctx = defaultDatabase(ctx)
	batched := func() *db.Query { return db.Table(jobsTable).Where("batch_id", ">", "") }

	total, err := batched().CountDistinct(ctx, "batch_id")
	if err != nil {
		return nil, 0, err
	}
	ids, err := batched().
		GroupBy("batch_id").
		OrderByRaw("min(dispatched_at) desc").OrderByDesc("batch_id").
		ForPage(page, perPage).
		Pluck[string](ctx, "batch_id")

	return ids, int64(total), err
}

// batchJobs returns one page of a batch's tracked jobs, newest dispatch first,
// and how many it has.
func (store) batchJobs(ctx context.Context, batchID string, page int) ([]Job, int64, error) {
	ctx = defaultDatabase(ctx)
	q := db.Table(jobsTable).WhereEq("batch_id", batchID)

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	jobs, err := q.OrderByDesc("dispatched_at").OrderByDesc("id").ForPage(page, perPage).Get[jobRow](ctx)

	return jobsOf(jobs), int64(total), err
}
