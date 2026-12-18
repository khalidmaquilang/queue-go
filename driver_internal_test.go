package queuego

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
)

type recordedCall struct {
	name, connection, queue string
}

type fakeRecorder struct {
	mu    sync.Mutex
	calls []recordedCall
}

func (f *fakeRecorder) record(call recordedCall) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)

	return nil
}

func (f *fakeRecorder) recordPush(_ context.Context, connection, queue string, _ []byte, _ time.Duration) error {
	return f.record(recordedCall{"push", connection, queue})
}

func (f *fakeRecorder) recordReserve(_ context.Context, connection, queue string, _ []byte, _ int) error {
	return f.record(recordedCall{"reserve", connection, queue})
}

func (f *fakeRecorder) recordRelease(context.Context, []byte, time.Duration) error {
	return f.record(recordedCall{name: "release"})
}

func (f *fakeRecorder) recordSettled(context.Context, []byte) error {
	return f.record(recordedCall{name: "settled"})
}

func (f *fakeRecorder) recordClear(_ context.Context, connection, queue string) error {
	return f.record(recordedCall{"clear", connection, queue})
}

func (f *fakeRecorder) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, len(f.calls))
	for i, call := range f.calls {
		names[i] = call.name
	}

	return names
}

func (f *fakeRecorder) last() recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[len(f.calls)-1]
}

func newTrackedApp(t *testing.T) (*laraveltest.Client, *fakeRecorder) {
	t.Helper()
	fake := &fakeRecorder{}
	pkg := New()
	pkg.rec = fake

	client := laraveltest.New(t, AppOptions(pkg),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.Queue("database"),
	)

	return client, fake
}

func assertCalls(t *testing.T, fake *fakeRecorder, want ...string) {
	t.Helper()
	if got := fake.names(); !slices.Equal(got, want) {
		t.Fatalf("the recorder saw %v, want %v", got, want)
	}
}

func TestAJobRunsThroughTheWrapper(t *testing.T) {
	client, fake := newTrackedApp(t)

	if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	assertCalls(t, fake, "push", "reserve", "settled")
}

func TestARetriedJobIsReleasedThenSettled(t *testing.T) {
	client, fake := newTrackedApp(t)

	if _, err := queue.Dispatch(client.Context(), FailsOnce{}); err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	assertCalls(t, fake, "push", "reserve", "release", "reserve", "settled")
}

func TestDispatchingInsideATransactionStillWorks(t *testing.T) {
	client, fake := newTrackedApp(t)

	err := db.Transaction(client.Context(), func(ctx context.Context) error {
		_, err := queue.Dispatch(ctx, Succeeds{})

		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	client.Command("queue:work --stop-when-empty").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	assertCalls(t, fake, "push", "reserve", "settled")
}

func TestClearingAQueueIsRecorded(t *testing.T) {
	client, fake := newTrackedApp(t)

	for range 2 {
		if _, err := queue.Dispatch(client.Context(), Succeeds{}); err != nil {
			t.Fatal(err)
		}
	}
	client.Command("queue:clear database --force").AssertSuccessful()

	client.AssertDatabaseCount("jobs", 0)
	if got, want := fake.last(), (recordedCall{"clear", "database", "default"}); got != want {
		t.Fatalf("the recorder's last call is %+v, want %+v", got, want)
	}
}
