package queuego

import (
	"context"
	"errors"

	"go.laravel.com/queue"
)

// Succeeds is a job that always succeeds.
type Succeeds struct{}

func (Succeeds) Handle(context.Context) error { return nil }

// FailsOnce is a job that fails its first attempt and succeeds on its second.
type FailsOnce struct{}

func (FailsOnce) JobOptions() queue.Options { return queue.Options{Tries: 2} }

func (FailsOnce) Handle(ctx context.Context) error {
	if queue.AttemptOf(ctx).Number() == 1 {
		return errors.New("the first attempt fails")
	}

	return nil
}

// AlwaysFails is a job that fails its only attempt.
type AlwaysFails struct{}

func (AlwaysFails) JobOptions() queue.Options { return queue.Options{Tries: 1} }

func (AlwaysFails) Handle(context.Context) error { return errors.New("the job always fails") }
