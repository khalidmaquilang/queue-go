package queuego

import (
	"context"
	"errors"
	"sync"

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

// Gated is a job that blocks until the test opens the gate, recording the
// most that ran at once.
type Gated struct{}

var gated struct {
	sync.Mutex
	gate          chan struct{}
	running, peak int
}

func (Gated) Handle(context.Context) error {
	gated.Lock()
	gate := gated.gate
	gated.running++
	gated.peak = max(gated.peak, gated.running)
	gated.Unlock()
	<-gate
	gated.Lock()
	gated.running--
	gated.Unlock()

	return nil
}
