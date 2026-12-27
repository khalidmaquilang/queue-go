package queuego

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/event"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/schedule"
	"go.laravel.com/slack"
	"go.laravel.com/sms"
)

// LongWait is dispatched, and sent to Config.AlertRoutes, when a queue's
// longest-waiting job has waited past its threshold.
type LongWait struct {
	Connection, Queue string
	Wait              time.Duration
}

// Messages builds the alert for each channel the routes name.
func (w LongWait) Messages(_ context.Context, _ notification.Routes) (notification.Messages, error) {
	name := w.Connection + ":" + w.Queue
	sentence := fmt.Sprintf("Queue %s has waited %s.", name, w.Wait.Round(time.Second))

	return notification.Messages{
		Mail: mail.Message{Subject: "Long wait on queue " + name, Text: sentence},
		Channels: []any{
			slack.Message{Text: slack.Markdownf("%s", sentence)},
			sms.Text{Body: sentence},
		},
	}, nil
}

// Alert raises a LongWait for each queue over its threshold that has not
// alerted within AlertEvery, and returns how many reached someone. A queue
// whose alert fails does not stop the others, and one that reached no one is
// tried again on the next call.
func (p *Package) Alert(ctx context.Context) (int, error) {
	now := date.Now(ctx)
	waits, err := store{}.queueWaits(ctx, now)
	if err != nil {
		return 0, err
	}

	var raised int
	var errs []error
	for _, w := range waits {
		name := w.Connection + ":" + w.Queue
		threshold, ok := p.config.AlertWaits[name]
		if !ok {
			threshold = p.config.AlertWait
		}
		wait := now.Sub(w.Since)
		if threshold == 0 || wait <= threshold {
			continue
		}
		key := "queue-go:alert:" + name
		// A cache that fails must not hide a slow queue: a repeated alert is
		// better than none.
		fresh, cacheErr := cache.Add(ctx, key, true, p.config.AlertEvery)
		if cacheErr == nil && !fresh {
			continue
		}
		delivered, err := p.raise(ctx, LongWait{Connection: w.Connection, Queue: w.Queue, Wait: wait})
		if delivered {
			raised++
		} else if cacheErr == nil {
			err = errors.Join(err, cache.Forget(ctx, key))
		}
		if err = errors.Join(cacheErr, err); err != nil {
			errs = append(errs, fmt.Errorf("alerting for %s: %w", name, err))
		}
	}

	return raised, errors.Join(errs...)
}

// raise dispatches the alert and sends it to each route, and reports whether
// it reached someone: a route when there are any, the listeners otherwise.
func (p *Package) raise(ctx context.Context, alert LongWait) (bool, error) {
	err := event.Dispatch(ctx, alert)
	if len(p.config.AlertRoutes) == 0 {
		return err == nil, err
	}

	delivered := false
	// One channel at a time: Send stops at the first that fails, which would
	// hide whether an earlier one was delivered.
	for channel, route := range p.config.AlertRoutes {
		sendErr := notification.Send(ctx, alert, notification.Routes{channel: route})
		delivered = delivered || sendErr == nil
		err = errors.Join(err, sendErr)
	}

	return delivered, err
}

type alertCommand struct{ pkg *Package }

func (alertCommand) Name() string { return "queue-go:alert" }
func (alertCommand) Description() string {
	return "Alert for each queue that has waited past its threshold"
}

func (c alertCommand) Run(ctx context.Context, out *console.Console) error {
	n, err := c.pkg.Alert(ctx)
	if n == 1 {
		out.Line("Raised 1 alert.")
	} else {
		out.Linef("Raised %d alerts.", n)
	}

	return err
}

func (p *Package) scheduleAlert(ctx context.Context, s *schedule.Schedule) {
	s.Call("queue-go-alert", func(ctx context.Context) error {
		_, err := p.Alert(ctx)

		return err
	}).EveryMinute()
}
