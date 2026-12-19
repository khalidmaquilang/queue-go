package queuego

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"
)

type supervisorJSON struct {
	Name           string            `json:"name"`
	Connection     string            `json:"connection"`
	Balance        Balance           `json:"balance"`
	MaxJobs        int               `json:"max_jobs"`
	Paused         bool              `json:"paused"`
	PauseRequested bool              `json:"pause_requested"`
	Queues         []SupervisorQueue `json:"queues"`
}

type processJSON struct {
	Name        string           `json:"name"`
	Supervisors []supervisorJSON `json:"supervisors"`
}

func (p *Package) supervisors(r *web.Request) *web.Response {
	o, err := p.Supervisors(r)
	if err != nil {
		return web.Fail(err)
	}
	processes := []processJSON{}
	for _, s := range o.Supervisors {
		if n := len(processes); n == 0 || processes[n-1].Name != s.Process {
			processes = append(processes, processJSON{Name: s.Process, Supervisors: []supervisorJSON{}})
		}
		last := &processes[len(processes)-1]
		queues := s.Queues
		if queues == nil {
			queues = []SupervisorQueue{}
		}
		last.Supervisors = append(last.Supervisors, supervisorJSON{
			Name: s.Name, Connection: s.Connection, Balance: s.Balance, MaxJobs: s.MaxJobs, Paused: s.Paused,
			PauseRequested: s.PauseRequested, Queues: queues,
		})
	}

	return web.JSON(map[string]any{"state": o.State, "paused": o.Paused, "processes": processes})
}

// supervisorAction runs act on the supervisor the body names, or on everything
// when it names none or is empty. Any other body is refused, so a mistake
// never widens the action to everything.
func supervisorAction(act func(ctx context.Context, supervisor string) error) web.Handler {
	return func(r *web.Request) *web.Response {
		var body struct {
			Supervisor string `json:"supervisor"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
				return web.JSON(map[string]string{"message": `the body must be a JSON object whose "supervisor" is a string`}).
					WithStatus(http.StatusUnprocessableEntity)
			}
		}
		if err := act(r, body.Supervisor); errors.Is(err, ErrUnknownSupervisor) {
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(http.StatusNotFound)
		} else if err != nil {
			return web.Fail(err)
		}

		return web.NoContent()
	}
}

func (p *Package) terminate(r *web.Request) *web.Response {
	if err := p.Terminate(r); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
