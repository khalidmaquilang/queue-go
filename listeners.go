package queuego

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/queue"
)

// recordTimeout bounds each tracking write. A database that stops answering
// must not hold a job past its lease, or a worker after the job settled.
const recordTimeout = 5 * time.Second

// onProcessed records how a job's attempt ended.
func onProcessed(ctx context.Context, e queue.JobProcessed) error {
	swallow(ctx, "attempt", func(ctx context.Context) error { return store{}.recordProcessed(ctx, e) })

	return nil
}

// onFailed records a job that failed for good.
func onFailed(ctx context.Context, e queue.JobFailed) error {
	swallow(ctx, "failure", func(ctx context.Context) error { return store{}.recordFailed(ctx, e) })

	return nil
}

// swallow runs a tracking write, which must never break the queue: an error
// or a panic is only logged.
func swallow(ctx context.Context, what string, write func(ctx context.Context) error) {
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "queuego couldn't record a job's "+what, "error", fmt.Errorf("panic: %v", r))
		}
	}()
	bounded, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()
	if err := write(bounded); err != nil {
		slog.ErrorContext(ctx, "queuego couldn't record a job's "+what, "error", err)
	}
}
