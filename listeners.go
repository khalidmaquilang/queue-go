package queuego

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/queue"
)

// onProcessed records how a job's attempt ended.
func onProcessed(ctx context.Context, e queue.JobProcessed) error {
	swallow(ctx, "attempt", func() error { return store{}.recordProcessed(ctx, e) })

	return nil
}

// onFailed records a job that failed for good.
func onFailed(ctx context.Context, e queue.JobFailed) error {
	swallow(ctx, "failure", func() error { return store{}.recordFailed(ctx, e) })

	return nil
}

// swallow runs a tracking write, which must never break the worker: an error
// or a panic is only logged.
func swallow(ctx context.Context, what string, write func() error) {
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "queuego couldn't record a job's "+what, "error", fmt.Errorf("panic: %v", r))
		}
	}()
	if err := write(); err != nil {
		slog.ErrorContext(ctx, "queuego couldn't record a job's "+what, "error", err)
	}
}
