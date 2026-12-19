package queuego

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const sizesTimeout = time.Second

const noFailedStore = "This application does not store failed jobs."

// access lets a request through when Authorize says so, or, with no Authorize,
// when the application runs locally.
type access struct{ pkg *Package }

func (a access) Handle(r *web.Request, next web.Next) *web.Response {
	if authorize := a.pkg.config.Authorize; authorize != nil {
		if !authorize(r) {
			return web.Abort(http.StatusForbidden)
		}
	} else if config.From(r).App.Env != config.Local {
		return web.Abort(http.StatusForbidden)
	}

	return next(r)
}

func (p *Package) routes(route *routing.Router) {
	g := route.Prefix("/" + p.config.Path).Middleware(access{pkg: p})
	g.Get("/", p.dashboard).Name("queue-go.dashboard")
	g.Get("/api/stats", p.stats).Name("queue-go.stats")
	g.Get("/api/metrics", p.metrics).Name("queue-go.metrics")
	g.Get("/api/metrics/series", p.metricSeries).Name("queue-go.metrics.series")
	g.Get("/api/queues", p.queues).Name("queue-go.queues")
	g.Get("/api/jobs", p.jobs).Name("queue-go.jobs")
	g.Get("/api/jobs/{id}", p.job).Name("queue-go.jobs.show")
	g.Get("/api/batches", p.batches).Name("queue-go.batches")
	g.Get("/api/batches/{id}", p.batch).Name("queue-go.batches.show")
	g.Post("/api/batches/{id}/retry", p.retryBatch).Name("queue-go.batches.retry")
	g.Post("/api/batches/{id}/cancel", p.cancelBatch).Name("queue-go.batches.cancel")
	g.Get("/api/failed", p.failed).Name("queue-go.failed")
	g.Post("/api/failed/retry", p.retryAll).Name("queue-go.failed.retry-all")
	g.Post("/api/failed/{id}/retry", p.retry).Name("queue-go.failed.retry")
	g.Delete("/api/failed/{id}", p.forget).Name("queue-go.failed.forget")
	g.Get("/api/supervisors", p.supervisors).Name("queue-go.supervisors")
	g.Post("/api/supervisors/pause", supervisorAction(p.Pause)).Name("queue-go.supervisors.pause")
	g.Post("/api/supervisors/continue", supervisorAction(p.Continue)).Name("queue-go.supervisors.continue")
	g.Post("/api/supervisors/terminate", p.terminate).Name("queue-go.supervisors.terminate")
}

func (p *Package) dashboard(r *web.Request) *web.Response {
	return web.View("queue-go::app", map[string]string{"Base": "/" + p.config.Path})
}

type jobJSON struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Connection   string     `json:"connection"`
	Queue        string     `json:"queue"`
	Status       Status     `json:"status"`
	BatchID      string     `json:"batch_id"`
	DispatchedAt time.Time  `json:"dispatched_at"`
	AvailableAt  *time.Time `json:"available_at"`
	ReservedAt   *time.Time `json:"reserved_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Attempts     int        `json:"attempts"`
	Error        string     `json:"error"`
	Tags         []string   `json:"tags"`
}

func newJobJSON(j Job) jobJSON {
	return jobJSON{
		ID: j.ID, Name: j.Name, Connection: j.Connection, Queue: j.Queue, Status: j.Status, BatchID: j.BatchID,
		DispatchedAt: j.DispatchedAt, AvailableAt: j.AvailableAt, ReservedAt: j.ReservedAt, FinishedAt: j.FinishedAt,
		Attempts: j.Attempts, Error: j.Error, Tags: nonNil(j.Tags),
	}
}

// nonNil keeps a job's tags an array in JSON.
func nonNil(tags []string) []string {
	if tags == nil {
		return []string{}
	}

	return tags
}

// listedJobJSON is a job in a list, with how its last attempt went.
type listedJobJSON struct {
	jobJSON
	Outcome    string `json:"outcome"`
	DurationMS *int64 `json:"duration_ms"`
}

type pageJSON[T any] struct {
	Data    []T `json:"data"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

// pageOf reads the page number, which is 1 unless the query has a positive one.
func pageOf(r *web.Request) int {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		return 1
	}

	// Far enough to be empty, and no risk of overflowing the offset.
	return min(page, 1<<24)
}

type queueJSON struct {
	Connection  string `json:"connection"`
	Queue       string `json:"queue"`
	Pending     int64  `json:"pending"`
	Delayed     int64  `json:"delayed"`
	Running     int64  `json:"running"`
	WaitSeconds *int64 `json:"wait_seconds"`
}

func (p *Package) queues(r *web.Request) *web.Response {
	now := date.Now(r)
	s := store{}
	counts, err := s.queueCounts(r)
	if err != nil {
		return web.Fail(err)
	}
	waits, err := s.queueWaits(r, now)
	if err != nil {
		return web.Fail(err)
	}
	q := queue.From(r)
	// The default queue is listed even when it holds no job yet. Other
	// connections are listed only once they have tracked jobs, so an unused
	// one is never asked for its sizes.
	if name := q.DefaultConnection(); slices.Contains(p.connections, name) {
		def, _ := q.QueueOf(name)
		if !slices.ContainsFunc(counts, func(c queueCount) bool { return c.Connection == name && c.Queue == def }) {
			counts = append(counts, queueCount{Connection: name, Queue: def})
		}
	}
	slices.SortFunc(counts, func(a, b queueCount) int {
		return cmp.Or(cmp.Compare(a.Connection, b.Connection), cmp.Compare(a.Queue, b.Queue))
	})

	queues := make([]queueJSON, len(counts))
	for i, c := range counts {
		queues[i] = queueJSON{Connection: c.Connection, Queue: c.Queue, Pending: c.Pending, Delayed: c.Delayed, Running: c.Running}
		// The driver knows its queue better than the table does, but a backend
		// that is slow or down mustn't stall the dashboard: the table's counts
		// stand then.
		ctx, cancel := context.WithTimeout(r, sizesTimeout)
		sizes, ok, err := q.Sizes(ctx, c.Connection, c.Queue)
		cancel()
		if err == nil && ok {
			queues[i].Pending, queues[i].Delayed, queues[i].Running = sizes.Pending, sizes.Delayed, sizes.Reserved
		}
		// A tracked job can linger as waiting after its backend lost it, so a
		// driver that counts nothing waiting has the last word.
		w := slices.IndexFunc(waits, func(w queueWait) bool { return w.Connection == c.Connection && w.Queue == c.Queue })
		if w >= 0 && !(err == nil && ok && sizes.Pending == 0) {
			seconds := max(int64(now.Sub(waits[w].Since)/time.Second), 0)
			queues[i].WaitSeconds = &seconds
		}
	}

	return web.JSON(map[string]any{"queues": queues})
}

func (p *Package) jobs(r *web.Request) *web.Response {
	statuses := []Status{StatusPending, StatusDelayed, StatusRunning}
	if r.URL.Query().Get("status") == string(StatusCompleted) {
		statuses = []Status{StatusCompleted}
	}
	page := pageOf(r)

	s := store{}
	jobs, total, err := s.listJobs(r, statuses, page, r.URL.Query().Get("tag"), p.config.Silenced)
	if err != nil {
		return web.Fail(err)
	}
	data, err := listed(r, jobs)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(pageJSON[listedJobJSON]{Data: data, Page: page, PerPage: perPage, Total: int(total)})
}

// listed adds to each job how its last attempt went.
func listed(ctx context.Context, jobs []Job) ([]listedJobJSON, error) {
	ids := make([]string, len(jobs))
	for i, j := range jobs {
		ids[i] = j.ID
	}
	last, err := store{}.lastAttempts(ctx, ids)
	if err != nil {
		return nil, err
	}
	data := make([]listedJobJSON, len(jobs))
	for i, j := range jobs {
		data[i] = listedJobJSON{jobJSON: newJobJSON(j)}
		if a, ok := last[j.ID]; ok {
			ms := a.Duration.Milliseconds()
			data[i].Outcome, data[i].DurationMS = a.Outcome, &ms
		}
	}

	return data, nil
}

type attemptJSON struct {
	Number     int       `json:"number"`
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Outcome    string    `json:"outcome"`
	Error      string    `json:"error"`
}

func (p *Package) job(r *web.Request) *web.Response {
	job, attempts, found, err := p.Job(r, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	log := make([]attemptJSON, len(attempts))
	for i, a := range attempts {
		log[i] = attemptJSON{Number: a.Number, StartedAt: a.StartedAt, DurationMS: a.Duration.Milliseconds(), Outcome: a.Outcome, Error: a.Error}
	}
	data := json.RawMessage(job.Data)
	if len(data) == 0 {
		data = json.RawMessage("null")
	}

	return web.JSON(struct {
		jobJSON
		Data       json.RawMessage `json:"data"`
		AttemptLog []attemptJSON   `json:"attempt_log"`
	}{newJobJSON(job), data, log})
}

type failedJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Connection string     `json:"connection"`
	Queue      string     `json:"queue"`
	Error      string     `json:"error"`
	FailedAt   *time.Time `json:"failed_at"`
	Attempts   int        `json:"attempts"`
	Retryable  bool       `json:"retryable"`
	Tags       []string   `json:"tags"`
}

type failedPageJSON struct {
	pageJSON[failedJSON]
	Retryable bool `json:"retryable"`
	// RetryableTotal is how many failed jobs the application stored.
	RetryableTotal int    `json:"retryable_total"`
	Reason         string `json:"reason"`
}

// failed lists the application's failed jobs, then the tracked jobs that
// failed without the application storing them: every tracked failure when the
// application keeps none, and otherwise those whose backend kept the failure,
// such as Laravel Cloud's. A tracked failure the application stored and then
// forgot isn't listed again. Only the application's can be retried.
func (p *Package) failed(r *web.Request) *web.Response {
	page := pageOf(r)
	s := store{}
	body := failedPageJSON{pageJSON: pageJSON[failedJSON]{Data: []failedJSON{}, Page: page, PerPage: perPage}}

	var stored []queue.FailedJob
	if failed := queue.From(r).Failed(); failed != nil {
		all, err := failed.All(r)
		if err != nil {
			return web.Fail(err)
		}
		stored, body.Retryable, body.RetryableTotal = all, true, len(all)
	} else {
		body.Reason = noFailedStore
	}
	isStored := make(map[string]bool, len(stored))
	for _, f := range stored {
		isStored[string(f.ID)] = true
	}
	failedIDs, err := s.failedIDs(r, body.Retryable)
	if err != nil {
		return web.Fail(err)
	}
	if tag := strings.TrimSpace(r.URL.Query().Get("tag")); tag != "" {
		tagged, err := s.taggedIDs(r, tag)
		if err != nil {
			return web.Fail(err)
		}
		stored = slices.DeleteFunc(stored, func(f queue.FailedJob) bool { return !tagged[string(f.ID)] })
		failedIDs = slices.DeleteFunc(failedIDs, func(id string) bool { return !tagged[id] })
	}
	trackedOnly := slices.DeleteFunc(failedIDs, func(id string) bool { return isStored[id] })

	body.Total = len(stored) + len(trackedOnly)
	start := min((page-1)*perPage, body.Total)
	end := min(start+perPage, body.Total)
	shownStored := stored[min(start, len(stored)):min(end, len(stored))]
	shownTracked := trackedOnly[max(start-len(stored), 0):max(end-len(stored), 0)]

	ids := slices.Clone(shownTracked)
	for _, f := range shownStored {
		ids = append(ids, string(f.ID))
	}
	tracked, err := s.jobsByID(r, ids)
	if err != nil {
		return web.Fail(err)
	}
	for _, f := range shownStored {
		t := tracked[string(f.ID)]
		at := f.FailedAt
		body.Data = append(body.Data, failedJSON{
			ID: string(f.ID), Name: cmp.Or(t.Name, f.Name()), Connection: f.Connection, Queue: f.Queue, Error: f.Error,
			FailedAt: &at, Attempts: t.Attempts, Retryable: true, Tags: nonNil(t.Tags),
		})
	}
	for _, id := range shownTracked {
		j, ok := tracked[id]
		if !ok {
			continue
		}
		body.Data = append(body.Data, failedJSON{
			ID: j.ID, Name: j.Name, Connection: j.Connection, Queue: j.Queue, Error: j.Error, FailedAt: j.FinishedAt, Attempts: j.Attempts, Tags: nonNil(j.Tags),
		})
	}

	return web.JSON(body)
}

func conflict(message string) *web.Response {
	return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusConflict)
}

func (p *Package) retry(r *web.Request) *web.Response {
	failed := queue.From(r).Failed()
	if failed == nil {
		return conflict(noFailedStore)
	}
	job, found, err := failed.Find(r, queue.JobID(r.PathValue("id")))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	if err := queue.Retry(r, job); err != nil {
		return conflict(err.Error())
	}

	return web.NoContent()
}

func (p *Package) forget(r *web.Request) *web.Response {
	failed := queue.From(r).Failed()
	if failed == nil {
		return conflict(noFailedStore)
	}
	forgotten, err := failed.Forget(r, queue.JobID(r.PathValue("id")))
	if err != nil {
		return web.Fail(err)
	}
	if !forgotten {
		return web.Abort(http.StatusNotFound)
	}

	return web.NoContent()
}

func (p *Package) retryAll(r *web.Request) *web.Response {
	failed := queue.From(r).Failed()
	if failed == nil {
		return conflict(noFailedStore)
	}
	all, err := failed.All(r)
	if err != nil {
		return web.Fail(err)
	}
	var retried, refused int
	for _, job := range all {
		if err := queue.Retry(r, job); err != nil {
			refused++
		} else {
			retried++
		}
	}

	return web.JSON(map[string]int{"retried": retried, "failed": refused})
}
