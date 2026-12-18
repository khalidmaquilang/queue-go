package queuego_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/khalidmaquilang/queue-go"
)

type batchesBody struct {
	Data  []map[string]any `json:"data"`
	Total int              `json:"total"`
}

func dispatchBatch(t *testing.T, client *laraveltest.Client, batch *queue.PendingBatch) string {
	t.Helper()
	id, err := batch.Dispatch(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return string(id)
}

func batchRow(t *testing.T, body batchesBody, id string) map[string]any {
	t.Helper()
	for _, row := range body.Data {
		if row["id"] == id {
			return row
		}
	}
	t.Fatalf("batch %s is not listed in %+v", id, body.Data)

	return nil
}

func TestBatchesList(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	named := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}, queuego.Succeeds{}).Name("import"))
	unnamed := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))
	work(client)

	body := client.GetJSON("/queue-go/api/batches").AssertOK().JSON[batchesBody]()
	if body.Total != 2 || len(body.Data) != 2 {
		t.Fatalf("the list is %+v, want 2 batches", body)
	}
	if name := batchRow(t, body, unnamed)["name"]; name != "" {
		t.Errorf("the unnamed batch has name %v, want empty", name)
	}
	row := batchRow(t, body, named)
	want := map[string]any{"name": "import", "status": "finished", "total_jobs": 2.0, "pending_jobs": 0.0, "processed_jobs": 2.0, "failed_jobs": 0.0, "progress": 100.0}
	for key, value := range want {
		if row[key] != value {
			t.Errorf("%s is %v, want %v", key, row[key], value)
		}
	}
	if row["finished_at"] == nil || row["created_at"] == nil || row["cancelled_at"] != nil {
		t.Errorf("the times are %v, %v, %v, want created and finished set and cancelled null", row["created_at"], row["finished_at"], row["cancelled_at"])
	}
	t.Logf("list: %v", body.Data)
}

func TestBatchesListRunning(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))

	row := batchRow(t, client.GetJSON("/queue-go/api/batches").AssertOK().JSON[batchesBody](), id)
	if row["status"] != "running" || row["progress"] != 0.0 || row["finished_at"] != nil {
		t.Errorf("the batch is %v, want running at 0%% with no finish time", row)
	}
}

func TestBatchesListPastTheEnd(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))

	body := client.GetJSON("/queue-go/api/batches?page=9").AssertOK().JSON[batchesBody]()
	if body.Data == nil || len(body.Data) != 0 || body.Total != 1 {
		t.Errorf("page 9 answers %+v, want an empty list of 1 batch in total", body)
	}
}

type batchBody struct {
	Batch map[string]any `json:"batch"`
	Jobs  jobsBody       `json:"jobs"`
}

func failingBatch(t *testing.T, client *laraveltest.Client) string {
	t.Helper()

	return dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}, queuego.AlwaysFails{}).AllowFailures())
}

func TestBatchShow(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := failingBatch(t, client)
	work(client)

	body := client.GetJSON("/queue-go/api/batches/" + id).AssertOK().JSON[batchBody]()
	if body.Batch["failed_jobs"] != 1.0 || body.Jobs.Total != 2 {
		t.Fatalf("the batch is %+v, want 1 failed job of 2", body)
	}
	failed := 0
	for _, job := range body.Jobs.Data {
		if job["batch_id"] != id {
			t.Errorf("job %v has batch %v, want %s", job["id"], job["batch_id"], id)
		}
		if job["status"] == "failed" {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("%d jobs failed, want 1", failed)
	}
	t.Logf("show: %v", body)
}

func TestBatchShowUnknown(t *testing.T) {
	newAPIApp(t, queuego.New()).GetJSON("/queue-go/api/batches/nope").AssertNotFound()
}

func TestBatchGone(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))
	work(client)
	if _, err := queue.PruneBatches(client.Context(), time.Now().Add(time.Hour), queue.PruneFinished); err != nil {
		t.Fatal(err)
	}

	row := batchRow(t, client.GetJSON("/queue-go/api/batches").AssertOK().JSON[batchesBody](), id)
	if row["status"] != "gone" {
		t.Errorf("the pruned batch is %v, want gone", row["status"])
	}
	body := client.GetJSON("/queue-go/api/batches/" + id).AssertOK().JSON[batchBody]()
	if body.Batch["status"] != "gone" || body.Jobs.Total != 1 {
		t.Errorf("the pruned batch shows %+v, want gone with 1 job", body)
	}
	client.PostJSON("/queue-go/api/batches/"+id+"/retry", nil).AssertNotFound()
	client.PostJSON("/queue-go/api/batches/"+id+"/cancel", nil).AssertNotFound()
}

func TestBatchRetry(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := failingBatch(t, client)
	work(client)

	client.PostJSON("/queue-go/api/batches/"+id+"/retry", nil).AssertOK().AssertJSONPath("retried", 1)

	pending := client.GetJSON("/queue-go/api/jobs?status=pending").AssertOK().JSON[jobsBody]()
	if pending.Total != 1 || pending.Data[0]["batch_id"] != id {
		t.Errorf("the pending list is %+v, want the retried job of batch %s", pending, id)
	}
}

func TestBatchRetryNothingFailed(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))
	work(client)

	client.PostJSON("/queue-go/api/batches/"+id+"/retry", nil).AssertOK().AssertJSONPath("retried", 0)
}

func TestBatchRetryRefused(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatchBatch(t, client, queue.NewBatch(queuego.AlwaysFails{}))
	work(client)

	res := client.PostJSON("/queue-go/api/batches/"+id+"/retry", nil).AssertConflict()
	if message := res.JSON[map[string]string]()["message"]; message == "" {
		t.Error("a refused retry has no message")
	}
}

func TestBatchCancel(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))

	client.PostJSON("/queue-go/api/batches/"+id+"/cancel", nil).AssertNoContent()
	client.GetJSON("/queue-go/api/batches/"+id).AssertOK().AssertJSONPath("batch.status", "cancelled")
	client.PostJSON("/queue-go/api/batches/"+id+"/cancel", nil).AssertConflict().
		AssertJSONPath("message", "The batch is no longer running.")
}

func TestBatchCancelFinished(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	id := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}))
	work(client)

	client.PostJSON("/queue-go/api/batches/"+id+"/cancel", nil).AssertConflict()
	client.GetJSON("/queue-go/api/batches/"+id).AssertOK().AssertJSONPath("batch.status", "finished")
}

func TestBatchActionsUnknown(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	client.PostJSON("/queue-go/api/batches/nope/retry", nil).AssertNotFound()
	client.PostJSON("/queue-go/api/batches/nope/cancel", nil).AssertNotFound()
}

func TestBatchesNeedAccess(t *testing.T) {
	newAPIApp(t, queuego.New(), production).GetJSON("/queue-go/api/batches").AssertForbidden()
}
