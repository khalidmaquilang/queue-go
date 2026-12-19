package queuego

import (
	"context"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

var supervisorArgument = []laravel.Argument{{Name: "SUPERVISOR", Description: "The supervisor to act on; every one when omitted"}}

type pauseCommand struct{ pkg *Package }

func (pauseCommand) Name() string                  { return "queue-go:pause" }
func (pauseCommand) Description() string           { return "Pause the workers, or one supervisor" }
func (pauseCommand) Arguments() []laravel.Argument { return supervisorArgument }

func (c pauseCommand) Run(ctx context.Context, out *console.Console) error {
	return c.pkg.Pause(ctx, firstArg(out))
}

type continueCommand struct{ pkg *Package }

func (continueCommand) Name() string                  { return "queue-go:continue" }
func (continueCommand) Description() string           { return "Resume the workers, or one supervisor" }
func (continueCommand) Arguments() []laravel.Argument { return supervisorArgument }

func (c continueCommand) Run(ctx context.Context, out *console.Console) error {
	return c.pkg.Continue(ctx, firstArg(out))
}

type terminateCommand struct{ pkg *Package }

func (terminateCommand) Name() string { return "queue-go:terminate" }
func (terminateCommand) Description() string {
	return "Ask every worker process to finish its jobs and exit"
}

func (c terminateCommand) Run(ctx context.Context, out *console.Console) error {
	return c.pkg.Terminate(ctx)
}

type statusCommand struct{ pkg *Package }

func (statusCommand) Name() string        { return "queue-go:status" }
func (statusCommand) Description() string { return "Show whether the workers are running" }

func (c statusCommand) Run(ctx context.Context, out *console.Console) error {
	o, err := c.pkg.Supervisors(ctx)
	if err != nil {
		return err
	}
	out.Line(string(o.State))
	if o.State == StateInactive {
		return console.Exit(1)
	}
	rows := make([][]string, len(o.Supervisors))
	for i, s := range o.Supervisors {
		state, queues := StateRunning, make([]string, len(s.Queues))
		if s.Paused {
			state = StatePaused
		}
		for j, q := range s.Queues {
			switch {
			case s.Paused:
				queues[j] = q.Name
			case s.Balance == BalanceOff:
				queues[j] = fmt.Sprintf("%s %d", q.Name, q.Running)
			default:
				queues[j] = fmt.Sprintf("%s %d/%d", q.Name, q.Running, q.Slots)
			}
		}
		rows[i] = []string{s.Process, s.Name, string(state), s.Connection, string(s.Balance), strings.Join(queues, ", ")}
	}
	out.Table([]string{"Process", "Supervisor", "Status", "Connection", "Balance", "Queues"}, rows)

	return nil
}

func firstArg(out *console.Console) string {
	if len(out.Args) == 0 {
		return ""
	}

	return out.Args[0]
}
