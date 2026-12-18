package queuego

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/queue"
)

// recorder is what the driver tells about each job. Every method may fail;
// the driver logs the error and carries on.
type recorder interface {
	recordPush(ctx context.Context, connection, queue string, payload []byte, delay time.Duration) error
	recordReserve(ctx context.Context, connection, queue string, payload []byte, attempts int) error
	recordRelease(ctx context.Context, payload []byte, delay time.Duration) error
	recordSettled(ctx context.Context, payload []byte) error
	recordClear(ctx context.Context, connection, queue string) error
}

type noRecorder struct{}

func (noRecorder) recordPush(context.Context, string, string, []byte, time.Duration) error {
	return nil
}

func (noRecorder) recordReserve(context.Context, string, string, []byte, int) error { return nil }

func (noRecorder) recordRelease(context.Context, []byte, time.Duration) error { return nil }

func (noRecorder) recordSettled(context.Context, []byte) error { return nil }

func (noRecorder) recordClear(context.Context, string, string) error { return nil }

// tracked wraps the driver that inner returns, built on first use.
type tracked struct {
	connection string
	inner      func(ctx context.Context) (queue.Driver, error)
	rec        func() recorder
}

func (t *tracked) Push(ctx context.Context, queue string, payload []byte, delay time.Duration) error {
	inner, err := t.inner(ctx)
	if err != nil {
		return err
	}
	if err := inner.Push(ctx, queue, payload, delay); err != nil {
		return err
	}
	logFailure(ctx, "push", t.rec().recordPush(ctx, t.connection, queue, payload, delay))

	return nil
}

func (t *tracked) PushBulk(ctx context.Context, name string, payloads [][]byte) error {
	inner, err := t.inner(ctx)
	if err != nil {
		return err
	}
	bulk, ok := inner.(queue.BulkPusher)
	if !ok {
		for _, payload := range payloads {
			if err := t.Push(ctx, name, payload, 0); err != nil {
				return err
			}
		}

		return nil
	}
	if err := bulk.PushBulk(ctx, name, payloads); err != nil {
		return err
	}
	for _, payload := range payloads {
		logFailure(ctx, "push", t.rec().recordPush(ctx, t.connection, name, payload, 0))
	}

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
	logFailure(ctx, "reservation", t.rec().recordReserve(ctx, t.connection, job.Queue(), job.Payload(), job.Attempts()))

	return &trackedJob{Reserved: job, rec: t.rec}, nil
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
	logFailure(ctx, "clear", t.rec().recordClear(ctx, t.connection, queue))

	return cleared, nil
}

func (t *tracked) Sizes(ctx context.Context, name string) (queue.Sizes, error) {
	inner, err := t.inner(ctx)
	if err != nil {
		return queue.Sizes{}, err
	}
	sizer, ok := inner.(queue.Sizer)
	if !ok {
		return queue.Sizes{}, errors.New("queuego: the wrapped queue driver doesn't report sizes")
	}

	return sizer.Sizes(ctx, name)
}

// trackedJob is a reserved job that tells the recorder how it was settled.
type trackedJob struct {
	queue.Reserved
	rec func() recorder
}

func (j *trackedJob) Release(ctx context.Context, delay time.Duration) (bool, error) {
	held, err := j.Reserved.Release(ctx, delay)
	if held && err == nil {
		logFailure(ctx, "release", j.rec().recordRelease(ctx, j.Payload(), delay))
	}

	return held, err
}

func (j *trackedJob) Delete(ctx context.Context) (bool, error) {
	held, err := j.Reserved.Delete(ctx)
	if held && err == nil {
		logFailure(ctx, "settlement", j.rec().recordSettled(ctx, j.Payload()))
	}

	return held, err
}

func logFailure(ctx context.Context, what string, err error) {
	if err != nil {
		slog.WarnContext(ctx, "queuego couldn't record a job's "+what, "error", err)
	}
}
