package queuego

import (
	"net/http"
	"time"

	"go.laravel.com/queue"
	"go.laravel.com/web"
)

type batchJSON struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	TotalJobs     int        `json:"total_jobs"`
	PendingJobs   int        `json:"pending_jobs"`
	ProcessedJobs int        `json:"processed_jobs"`
	FailedJobs    int        `json:"failed_jobs"`
	Progress      int        `json:"progress"`
	CreatedAt     *time.Time `json:"created_at"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

// newBatchJSON describes a batch; a nil one is a batch the framework pruned
// while its tracked jobs remain.
func newBatchJSON(id string, b *queue.Batch) batchJSON {
	if b == nil {
		return batchJSON{ID: id, Status: "gone"}
	}
	status := "running"
	switch {
	case b.Cancelled():
		status = "cancelled"
	case b.Finished():
		status = "finished"
	}

	return batchJSON{
		ID: id, Name: b.Name, Status: status, TotalJobs: b.TotalJobs, PendingJobs: b.PendingJobs,
		ProcessedJobs: b.ProcessedJobs(), FailedJobs: b.FailedJobs, Progress: b.Progress(),
		CreatedAt: &b.CreatedAt, CancelledAt: b.CancelledAt, FinishedAt: b.FinishedAt,
	}
}

func (p *Package) batches(r *web.Request) *web.Response {
	page := pageOf(r)
	ids, total, err := store{}.batchIDs(r, page)
	if err != nil {
		return web.Fail(err)
	}
	data := make([]batchJSON, len(ids))
	for i, id := range ids {
		b, _, err := queue.FindBatch(r, queue.BatchID(id))
		if err != nil {
			return web.Fail(err)
		}
		data[i] = newBatchJSON(id, b)
	}

	return web.JSON(pageJSON[batchJSON]{Data: data, Page: page, PerPage: perPage, Total: int(total)})
}

func (p *Package) batch(r *web.Request) *web.Response {
	id := r.PathValue("id")
	b, _, err := queue.FindBatch(r, queue.BatchID(id))
	if err != nil {
		return web.Fail(err)
	}
	page := pageOf(r)
	jobs, total, err := store{}.batchJobs(r, id, page)
	if err != nil {
		return web.Fail(err)
	}
	if b == nil && total == 0 {
		return web.Abort(http.StatusNotFound)
	}
	data, err := listed(r, jobs)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Batch batchJSON               `json:"batch"`
		Jobs  pageJSON[listedJobJSON] `json:"jobs"`
	}{newBatchJSON(id, b), pageJSON[listedJobJSON]{Data: data, Page: page, PerPage: perPage, Total: int(total)}})
}

func (p *Package) retryBatch(r *web.Request) *web.Response {
	id := queue.BatchID(r.PathValue("id"))
	if _, found, err := queue.FindBatch(r, id); err != nil {
		return web.Fail(err)
	} else if !found {
		return web.Abort(http.StatusNotFound)
	}
	retried, err := queue.RetryBatch(r, id)
	if err != nil {
		return conflict(err.Error())
	}

	return web.JSON(map[string]int{"retried": retried})
}

func (p *Package) cancelBatch(r *web.Request) *web.Response {
	id := queue.BatchID(r.PathValue("id"))
	b, found, err := queue.FindBatch(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	if b.Finished() || b.Cancelled() {
		return conflict("The batch is no longer running.")
	}
	if err := queue.CancelBatch(r, id); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
