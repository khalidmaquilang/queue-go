package queuego_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/khalidmaquilang/queue-go"
)

func setColumn(t *testing.T, client *laraveltest.Client, id, column, value string) {
	t.Helper()
	if _, err := db.Table("queue_go_jobs").WhereEq("id", id).Update(client.Context(), db.Values{column: value}); err != nil {
		t.Fatal(err)
	}
}

func tagJob(t *testing.T, client *laraveltest.Client, id string, tags ...string) {
	t.Helper()
	stored := ""
	for _, tag := range tags {
		stored += "\n" + tag
	}
	if stored != "" {
		stored += "\n"
	}
	setColumn(t, client, id, "tags", stored)
}

func ids(body jobsBody) []string {
	var got []string
	for _, row := range body.Data {
		got = append(got, row["id"].(string))
	}

	return got
}

func TestJobsFilterByTag(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		insertTracked(t, client, id, "default", queuego.StatusPending, statsNow, statsNow)
	}
	tagJob(t, client, "a", "user:5")
	tagJob(t, client, "b", "user:50")
	tagJob(t, client, "c", "user_5")
	tagJob(t, client, "d", "USER:5")

	for tag, want := range map[string]string{"user:5": "a", "user_5": "c"} {
		body := client.GetJSON("/queue-go/api/jobs?tag=" + tag).AssertOK().JSON[jobsBody]()
		if got := ids(body); body.Total != 1 || len(got) != 1 || got[0] != want {
			t.Errorf("tag %q lists %v of %d, want only %s", tag, got, body.Total, want)
		}
	}
	if body := client.GetJSON("/queue-go/api/jobs?tag=user%25").AssertOK().JSON[jobsBody](); body.Total != 0 || len(body.Data) != 0 {
		t.Errorf("tag user%% lists %+v, want none", body)
	}
}

func TestATagThatNeedsEncodingFilters(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	insertTracked(t, client, "odd", "default", queuego.StatusPending, statsNow, statsNow)
	insertTracked(t, client, "plain", "default", queuego.StatusPending, statsNow, statsNow)
	tag := "a b&c#d%é"
	tagJob(t, client, "odd", tag)

	body := client.GetJSON("/queue-go/api/jobs?tag=" + url.QueryEscape(tag)).AssertOK().JSON[jobsBody]()
	if got := ids(body); len(got) != 1 || got[0] != "odd" {
		t.Errorf("the list is %v, want only odd", got)
	}
}

func TestABlankTagDoesNotFilter(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	insertTracked(t, client, "a", "default", queuego.StatusPending, statsNow, statsNow)
	insertTracked(t, client, "b", "default", queuego.StatusPending, statsNow, statsNow)
	tagJob(t, client, "a", "user:5")

	for _, tag := range []string{"", "%20"} {
		if body := client.GetJSON("/queue-go/api/jobs?tag=" + tag).AssertOK().JSON[jobsBody](); body.Total != 2 {
			t.Errorf("tag=%q lists %d jobs, want 2", tag, body.Total)
		}
	}
}

func assertTags(t *testing.T, row map[string]any, want ...string) {
	t.Helper()
	got, ok := row["tags"].([]any)
	if !ok || len(got) != len(want) {
		t.Errorf("job %v has tags %#v, want %v", row["id"], row["tags"], want)

		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("job %v has tags %#v, want %v", row["id"], row["tags"], want)
		}
	}
}

func TestJobsCarryTheirTags(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	insertTracked(t, client, "tagged", "default", queuego.StatusPending, statsNow, statsNow)
	insertTracked(t, client, "bare", "default", queuego.StatusPending, statsNow.Add(-time.Hour), statsNow)
	tagJob(t, client, "tagged", "user:5", "invoice:812")

	list := client.GetJSON("/queue-go/api/jobs").AssertOK().JSON[jobsBody]()
	assertTags(t, list.Data[0], "user:5", "invoice:812")
	assertTags(t, list.Data[1])

	assertTags(t, client.GetJSON("/queue-go/api/jobs/tagged").AssertOK().JSON[map[string]any](), "user:5", "invoice:812")
	assertTags(t, client.GetJSON("/queue-go/api/jobs/bare").AssertOK().JSON[map[string]any]())

	id := dispatchBatch(t, client, queue.NewBatch(queuego.Succeeds{}, queuego.Succeeds{}))
	members, err := db.Table("queue_go_jobs").WhereEq("batch_id", id).Pluck[string](client.Context(), "id")
	if err != nil || len(members) != 2 {
		t.Fatalf("the batch has jobs %v, %v, want 2", members, err)
	}
	tagJob(t, client, members[0], "batch:1")
	body := client.GetJSON("/queue-go/api/batches/" + id).AssertOK().JSON[batchBody]()
	withTag := 0
	for _, row := range body.Jobs.Data {
		if tags, _ := row["tags"].([]any); len(tags) == 1 {
			withTag++
		} else {
			assertTags(t, row)
		}
	}
	if len(body.Jobs.Data) != 2 || withTag != 1 {
		t.Errorf("the batch lists %d jobs with %d tagged, want 2 with 1", len(body.Jobs.Data), withTag)
	}
}

func TestFailedJobsFilterByTag(t *testing.T) {
	client := newAPIApp(t, queuego.New(), withBackendKeepingFailures)
	tagged := dispatch(t, client, queuego.AlwaysFails{})
	dispatch(t, client, queuego.AlwaysFails{})
	work(client)
	insertFailed(t, client, "old-1", "database", `{"job":"app.OldJob"}`)
	kept, err := queue.OnConnection("backend").Dispatch(client.Context(), queuego.AlwaysFails{})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work backend --stop-when-empty").AssertSuccessful()
	tagJob(t, client, string(tagged), "user:5")
	tagJob(t, client, string(kept), "user:5", "other")

	body := client.GetJSON("/queue-go/api/failed?tag=user:5").AssertOK().
		AssertJSONPath("total", 2).
		AssertJSONPath("retryable_total", 3).
		AssertJSONCount("data", 2).
		AssertJSONPath("data.0.id", string(tagged)).
		AssertJSONPath("data.1.id", string(kept)).
		JSON[jobsBody]()
	assertTags(t, body.Data[0], "user:5")
	assertTags(t, body.Data[1], "user:5", "other")

	client.GetJSON("/queue-go/api/failed?tag=nope").AssertOK().AssertJSONPath("total", 0).AssertJSONPath("retryable_total", 3)
	client.GetJSON("/queue-go/api/failed").AssertOK().AssertJSONPath("total", 4)
}

func TestSilencedJobsStayOutOfCompleted(t *testing.T) {
	client := newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.Silenced = []string{"app.Noisy"} }))
	for id, status := range map[string]queuego.Status{"done-noisy": queuego.StatusCompleted, "wait-noisy": queuego.StatusPending, "fail-noisy": queuego.StatusFailed} {
		insertTracked(t, client, id, "default", status, statsNow, statsNow)
		setColumn(t, client, id, "name", "app.Noisy")
		tagJob(t, client, id, "user:5")
	}
	insertTracked(t, client, "done-job", "default", queuego.StatusCompleted, statsNow, statsNow)
	tagJob(t, client, "done-job", "user:5")

	for _, query := range []string{"?status=completed", "?status=completed&tag=user:5"} {
		body := client.GetJSON("/queue-go/api/jobs" + query).AssertOK().JSON[jobsBody]()
		if got := ids(body); body.Total != 1 || len(got) != 1 || got[0] != "done-job" {
			t.Errorf("%s lists %v of %d, want only done-job", query, got, body.Total)
		}
	}
	if body := client.GetJSON("/queue-go/api/jobs?status=pending").AssertOK().JSON[jobsBody](); body.Total != 1 || body.Data[0]["name"] != "app.Noisy" {
		t.Errorf("the pending list is %+v, want the noisy job", body)
	}
	if _, err := db.Table("queue_go_jobs").WhereEq("id", "fail-noisy").Update(client.Context(), db.Values{"backend_failed": true}); err != nil {
		t.Fatal(err)
	}
	client.GetJSON("/queue-go/api/failed").AssertOK().AssertJSONPath("data.0.name", "app.Noisy")
	client.GetJSON("/queue-go/api/jobs/done-noisy").AssertOK().AssertJSONPath("name", "app.Noisy")
}
