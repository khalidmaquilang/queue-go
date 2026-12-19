package queuego_test

import (
	"slices"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/schema"

	"github.com/khalidmaquilang/queue-go"
)

func taggedApp(t *testing.T, tags func(queuego.Job) []string) *laraveltest.Client {
	t.Helper()

	return newAPIApp(t, queuego.New(func(cfg *queuego.Config) { cfg.Tags = tags }))
}

func tagsOf(t *testing.T, client *laraveltest.Client, id queue.JobID) []string {
	t.Helper()
	job, _ := trackedJob(t, client, id)

	return job.Tags
}

func TestAPushedJobStoresItsTags(t *testing.T) {
	var seen queuego.Job
	client := taggedApp(t, func(job queuego.Job) []string {
		seen = job

		return []string{" user:5 ", "", "user:5", "a\nb", "a\x00b", "bad\xffutf", "Invoice"}
	})

	id := dispatch(t, client, queuego.Succeeds{})

	if got := tagsOf(t, client, id); !slices.Equal(got, []string{"user:5", "Invoice"}) {
		t.Fatalf("the tags are %q, want [user:5 Invoice]", got)
	}
	if seen.Name == "" || seen.Connection != "database" || seen.Queue == "" || len(seen.Data) == 0 || seen.DispatchedAt.IsZero() {
		t.Fatalf("Tags was given %+v, want the name, connection, queue, data and dispatch time", seen)
	}
}

func TestEachJobOfABulkPushStoresItsTags(t *testing.T) {
	client := taggedApp(t, func(job queuego.Job) []string { return []string{job.ID} })

	ids, err := queue.Bulk(client.Context(), []queuego.Succeeds{{}, {}})
	if err != nil || len(ids) != 2 {
		t.Fatalf("bulk pushed %v, error %v", ids, err)
	}

	for _, id := range ids {
		if got := tagsOf(t, client, id); !slices.Equal(got, []string{string(id)}) {
			t.Fatalf("job %s has tags %q, want its own ID", id, got)
		}
	}
}

func TestReservingAJobKeepsItsTags(t *testing.T) {
	calls := 0
	client := taggedApp(t, func(queuego.Job) []string {
		calls++

		return []string{"kept"}
	})

	id := dispatch(t, client, queuego.Succeeds{})
	work(client)

	if job, _ := trackedJob(t, client, id); job.Status != queuego.StatusCompleted || !slices.Equal(job.Tags, []string{"kept"}) {
		t.Fatalf("the job is %s with tags %q, want completed with [kept]", job.Status, job.Tags)
	}
	if calls != 1 {
		t.Fatalf("Tags was called %d times, want once", calls)
	}
}

func TestARetriedJobIsTaggedAgain(t *testing.T) {
	calls := 0
	client := taggedApp(t, func(queuego.Job) []string {
		calls++

		return []string{strconv.Itoa(calls)}
	})

	id := dispatch(t, client, queuego.AlwaysFails{})
	work(client)
	client.PostJSON("/queue-go/api/failed/"+string(id)+"/retry", nil).AssertNoContent()

	if got := tagsOf(t, client, id); !slices.Equal(got, []string{"2"}) {
		t.Fatalf("the tags are %q, want [2]", got)
	}
}

func TestAPanicInTagsLeavesTheJobTracked(t *testing.T) {
	var first string
	client := taggedApp(t, func(job queuego.Job) []string {
		if first == "" {
			first = job.ID
			panic("no tags for you")
		}

		return []string{"ok"}
	})

	ids, err := queue.Bulk(client.Context(), []queuego.Succeeds{{}, {}})
	if err != nil || len(ids) != 2 {
		t.Fatalf("bulk pushed %v, error %v", ids, err)
	}

	for _, id := range ids {
		want := []string{"ok"}
		if string(id) == first {
			want = nil
		}
		if got := tagsOf(t, client, id); !slices.Equal(got, want) {
			t.Fatalf("job %s has tags %q, want %q", id, got, want)
		}
	}
}

func TestWithoutATagsFunctionThePushDoesNotNeedTheColumn(t *testing.T) {
	client := newAPIApp(t, queuego.New())
	err := schema.Alter(client.Context(), "queue_go_jobs", func(table *schema.Blueprint) { table.DropColumn("tags") })
	if err != nil {
		t.Fatal(err)
	}

	dispatch(t, client, queuego.Succeeds{})

	// Reading a job selects the column, so count the row instead.
	client.AssertDatabaseCount("queue_go_jobs", 1)
}

func TestAJobWithoutTagsHasNone(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	if got := tagsOf(t, client, dispatch(t, client, queuego.Succeeds{})); len(got) != 0 {
		t.Fatalf("the tags are %q, want none", got)
	}
}
