package queuego

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"go.laravel.com/web"
)

type supervisorJSON struct {
	Name       string            `json:"name"`
	Connection string            `json:"connection"`
	Balance    Balance           `json:"balance"`
	MaxJobs    int               `json:"max_jobs"`
	Paused     bool              `json:"paused"`
	Queues     []SupervisorQueue `json:"queues"`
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
			Name: s.Name, Connection: s.Connection, Balance: s.Balance, MaxJobs: s.MaxJobs, Paused: s.Paused, Queues: queues,
		})
	}

	return web.JSON(map[string]any{"state": o.State, "paused": o.Paused, "processes": processes})
}

// supervisorAction runs act on the supervisor the body names, or on everything
// when it names none; a body that isn't that JSON counts as naming none.
func supervisorAction(act func(ctx context.Context, supervisor string) error) web.Handler {
	return func(r *web.Request) *web.Response {
		var body struct {
			Supervisor string `json:"supervisor"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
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
