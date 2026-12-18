package queuego

import (
	"context"
	"io"
	"time"

	"go.laravel.com/queue"
)

// recorder is what the driver tells about each job. Every method may fail;
// the driver logs the error and carries on.
type recorder interface {
	recordPush(ctx context.Context, connection, queue string, payload []byte, delay time.Duration) error
	recordPushBulk(ctx context.Context, connection, queue string, payloads [][]byte) error
	recordReserve(ctx context.Context, connection, queue string, payload []byte, attempts int) error
	recordRelease(ctx context.Context, payload []byte, delay time.Duration) error
	recordSettled(ctx context.Context, payload []byte) error
	// recordBackendFailure is recordSettled for a job whose backend keeps
	// its permanent failure, in place of the application's failed jobs.
	recordBackendFailure(ctx context.Context, payload []byte) error
	recordClear(ctx context.Context, connection, queue string) error
}

type noRecorder struct{}

func (noRecorder) recordPush(context.Context, string, string, []byte, time.Duration) error {
	return nil
}

func (noRecorder) recordPushBulk(context.Context, string, string, [][]byte) error { return nil }

func (noRecorder) recordReserve(context.Context, string, string, []byte, int) error { return nil }

func (noRecorder) recordRelease(context.Context, []byte, time.Duration) error { return nil }

func (noRecorder) recordSettled(context.Context, []byte) error { return nil }

func (noRecorder) recordBackendFailure(context.Context, []byte) error { return nil }

func (noRecorder) recordClear(context.Context, string, string) error { return nil }

// Track wraps driver so the jobs on the queue connection name are tracked.
// The returned driver is a [queue.BulkPusher], a [queue.Sizer] and an
// [io.Closer] exactly when driver is. Jobs are recorded by the Package that
// the context's application installed; without one the driver only passes
// each call through.
func Track(name string, driver queue.Driver) queue.Driver {
	t := &tracked{
		connection: name,
		inner:      func(context.Context) (queue.Driver, error) { return driver, nil },
		rec:        installedRecorder,
	}
	_, bulk := driver.(queue.BulkPusher)
	_, sizes := driver.(queue.Sizer)
	closer, _ := driver.(io.Closer)

	return wrap(t, bulk, sizes, closer)
}

// installedRecorder recovers because From panics for a context without the
// package, such as the one queuetest.TestDriver passes.
func installedRecorder(ctx context.Context) (rec recorder) {
	defer func() {
		if recover() != nil {
			rec = noRecorder{}
		}
	}()

	return From(ctx).recorder()
}

// wrap gives t the optional driver interfaces that its inner driver has, one
// concrete type per combination, so the worker and queue.Queue see exactly
// the capabilities of the driver underneath. A nil closer means none.
func wrap(t *tracked, bulk, sizes bool, closer io.Closer) queue.Driver {
	b, s := bulkPusher{t}, sizer{t}
	closes := closer != nil
	switch {
	case bulk && sizes && closes:
		return struct {
			*tracked
			bulkPusher
			sizer
			io.Closer
		}{t, b, s, closer}
	case bulk && sizes:
		return struct {
			*tracked
			bulkPusher
			sizer
		}{t, b, s}
	case bulk && closes:
		return struct {
			*tracked
			bulkPusher
			io.Closer
		}{t, b, closer}
	case sizes && closes:
		return struct {
			*tracked
			sizer
			io.Closer
		}{t, s, closer}
	case bulk:
		return struct {
			*tracked
			bulkPusher
		}{t, b}
	case sizes:
		return struct {
			*tracked
			sizer
		}{t, s}
	case closes:
		return struct {
			*tracked
			io.Closer
		}{t, closer}
	default:
		return t
	}
}

// tracked wraps the driver that inner returns. It has only the methods of
// queue.Driver; wrap adds the optional ones.
type tracked struct {
	connection string
	inner      func(ctx context.Context) (queue.Driver, error)
	rec        func(ctx context.Context) recorder
}

func (t *tracked) Push(ctx context.Context, queue string, payload []byte, delay time.Duration) error {
	inner, err := t.inner(ctx)
	if err != nil {
		return err
	}
	if err := inner.Push(ctx, queue, payload, delay); err != nil {
		return err
	}
	t.record(ctx, "push", func(ctx context.Context, r recorder) error {
		return r.recordPush(ctx, t.connection, queue, payload, delay)
	})

	return nil
}

func (t *tracked) Reserve(ctx context.Context, queues []string) (queue.Reserved, error) {
	inner, err := t.inner(ctx)
	if err != nil {
		return nil, err
	}
	job, err := inner.Reserve(ctx, queues)
	if job == nil || err != nil {
		return job, err
	}
	t.record(ctx, "reservation", func(ctx context.Context, r recorder) error {
		return r.recordReserve(ctx, t.connection, job.Queue(), job.Payload(), job.Attempts())
	})

	tj := &trackedJob{Reserved: job, t: t}
	if failer, ok := job.(queue.Failer); ok {
		return &failingJob{trackedJob: tj, failer: failer}, nil
	}

	return tj, nil
}

func (t *tracked) Clear(ctx context.Context, queue string) (int64, error) {
	inner, err := t.inner(ctx)
	if err != nil {
		return 0, err
	}
	cleared, err := inner.Clear(ctx, queue)
	if err != nil {
		return cleared, err
	}
	t.record(ctx, "clear", func(ctx context.Context, r recorder) error {
		return r.recordClear(ctx, t.connection, queue)
	})

	return cleared, nil
}

// record hands the recorder one event.
func (t *tracked) record(ctx context.Context, what string, call func(ctx context.Context, r recorder) error) {
	swallow(ctx, what, func(ctx context.Context) error { return call(ctx, t.rec(ctx)) })
}

// bulkPusher is used only when the inner driver is a queue.BulkPusher.
type bulkPusher struct{ t *tracked }

func (b bulkPusher) PushBulk(ctx context.Context, name string, payloads [][]byte) error {
	inner, err := b.t.inner(ctx)
	if err != nil {
		return err
	}
	if err := inner.(queue.BulkPusher).PushBulk(ctx, name, payloads); err != nil {
		return err
	}
	b.t.record(ctx, "push", func(ctx context.Context, r recorder) error {
		return r.recordPushBulk(ctx, b.t.connection, name, payloads)
	})

	return nil
}

// sizer is used only when the inner driver is a queue.Sizer.
type sizer struct{ t *tracked }

func (s sizer) Sizes(ctx context.Context, name string) (queue.Sizes, error) {
	inner, err := s.t.inner(ctx)
	if err != nil {
		return queue.Sizes{}, err
	}

	return inner.(queue.Sizer).Sizes(ctx, name)
}

// trackedJob is a reserved job that tells the recorder how it was settled.
type trackedJob struct {
	queue.Reserved
	t *tracked
}

func (j *trackedJob) Release(ctx context.Context, delay time.Duration) (bool, error) {
	held, err := j.Reserved.Release(ctx, delay)
	if held && err == nil {
		j.t.record(ctx, "release", func(ctx context.Context, r recorder) error {
			return r.recordRelease(ctx, j.Payload(), delay)
		})
	}

	return held, err
}

func (j *trackedJob) Delete(ctx context.Context) (bool, error) {
	held, err := j.Reserved.Delete(ctx)
	if held && err == nil {
		j.settled(ctx)
	}

	return held, err
}

func (j *trackedJob) settled(ctx context.Context) {
	j.t.record(ctx, "settlement", func(ctx context.Context, r recorder) error {
		return r.recordSettled(ctx, j.Payload())
	})
}

// failingJob is a trackedJob whose inner job is a queue.Failer.
type failingJob struct {
	*trackedJob
	failer queue.Failer
}

func (j *failingJob) Fail(ctx context.Context, err error) (bool, error) {
	held, failErr := j.failer.Fail(ctx, err)
	if held && failErr == nil {
		j.t.record(ctx, "settlement", func(ctx context.Context, r recorder) error {
			return r.recordBackendFailure(ctx, j.Payload())
		})
	}

	return held, failErr
}
