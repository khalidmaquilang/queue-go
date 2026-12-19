package queuego

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestSupervisorsAPI(t *testing.T) {
	client := newControlClient(t)
	client.GetJSON("/queue-go/api/supervisors").AssertOK().
		AssertJSONPath("state", "inactive").AssertJSONPath("paused", false).AssertJSONPath("processes", []any{})

	now := client.Now()
	high := status("web-1-k3f9", "default", now, false)
	high.Balance, high.MaxJobs = BalanceAuto, 10
	high.Queues = []SupervisorQueue{{Name: "high", Slots: 7, Running: 7}}
	idle := status("web-2-a1b2", "mail", now, true)
	idle.Queues = nil
	beat(t, client.Context(), idle, high)

	var want any
	if err := json.Unmarshal([]byte(`{"state": "running", "paused": false, "processes": [
		{"name": "web-1-k3f9", "supervisors": [
			{"name": "default", "connection": "database", "balance": "auto", "max_jobs": 10, "paused": false, "pause_requested": false,
			 "queues": [{"name": "high", "slots": 7, "running": 7}]}]},
		{"name": "web-2-a1b2", "supervisors": [
			{"name": "mail", "connection": "database", "balance": "off", "max_jobs": 2, "paused": true, "pause_requested": false, "queues": []}]}]}`), &want); err != nil {
		t.Fatal(err)
	}
	if got := client.GetJSON("/queue-go/api/supervisors").AssertOK().JSON[any](); !reflect.DeepEqual(got, want) {
		t.Fatalf("the body is %v, want %v", got, want)
	}
}

func TestSupervisorsAPIReportsTheRequestedPause(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"}, Supervisor{Name: "mail"})
	now := client.Now()
	beat(t, client.Context(),
		status("web-1", "default", now, false), status("web-1", "mail", now, false),
		status("web-2", "default", now, true))

	check := func(defaults, mail bool) {
		t.Helper()
		client.GetJSON("/queue-go/api/supervisors").AssertOK().
			AssertJSONPath("processes.0.supervisors.0.pause_requested", defaults).
			AssertJSONPath("processes.0.supervisors.0.paused", false).
			AssertJSONPath("processes.0.supervisors.1.pause_requested", mail).
			AssertJSONPath("processes.1.supervisors.0.pause_requested", defaults).
			AssertJSONPath("processes.1.supervisors.0.paused", true)
	}
	check(false, false)
	client.PostJSON("/queue-go/api/supervisors/pause", map[string]string{"supervisor": "default"}).AssertNoContent()
	check(true, false)
	client.PostJSON("/queue-go/api/supervisors/pause", nil).AssertNoContent()
	check(true, true)
	client.PostJSON("/queue-go/api/supervisors/continue", nil).AssertNoContent()
	check(true, false)
}

func TestSupervisorsPauseAndContinue(t *testing.T) {
	client := newControlClient(t, Supervisor{Name: "default"})

	client.PostJSON("/queue-go/api/supervisors/pause", nil).AssertNoContent()
	if !signalsOf(t, client).pauseAll {
		t.Fatal("everything isn't paused")
	}
	client.PostJSON("/queue-go/api/supervisors/continue", nil).AssertNoContent()
	if signalsOf(t, client).pauseAll {
		t.Fatal("everything is still paused")
	}

	client.PostJSON("/queue-go/api/supervisors/pause", map[string]string{"supervisor": "default"}).AssertNoContent()
	if !signalsOf(t, client).paused["default"] {
		t.Fatal("default isn't paused")
	}
	client.PostJSON("/queue-go/api/supervisors/continue", map[string]string{"supervisor": "default"}).AssertNoContent()
	if signalsOf(t, client).paused["default"] {
		t.Fatal("default is still paused")
	}

	client.PostJSON("/queue-go/api/supervisors/pause", map[string]string{"supervisor": "defualt"}).AssertNotFound().
		AssertJSONPath("message", `unknown supervisor "defualt": known supervisors are default`)
	client.PostJSON("/queue-go/api/supervisors/continue", map[string]string{"supervisor": "defualt"}).AssertNoContent()
}

func TestSupervisorsPauseRejectsAMistypedBody(t *testing.T) {
	client := newControlClient(t)
	client.Post("/queue-go/api/supervisors/pause", nil).AssertNoContent()
	if !signalsOf(t, client).pauseAll {
		t.Fatal("an empty body didn't pause everything")
	}

	client.PostJSON("/queue-go/api/supervisors/continue", map[string]int{"supervisor": 5}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("message", `the body must be a JSON object whose "supervisor" is a string`)
	client.PostJSON("/queue-go/api/supervisors/continue", "nope").AssertStatus(http.StatusUnprocessableEntity)
	client.PostBody("/queue-go/api/supervisors/continue", "text/plain", []byte("{nope")).AssertStatus(http.StatusUnprocessableEntity)
	if !signalsOf(t, client).pauseAll {
		t.Fatal("a mistyped body continued everything")
	}
}

func TestSupervisorsTerminate(t *testing.T) {
	client := newControlClient(t)
	client.PostJSON("/queue-go/api/supervisors/terminate", nil).AssertNoContent()
	if signalsOf(t, client).terminate.IsZero() {
		t.Fatal("terminate wasn't signalled")
	}
}

func TestSupervisorsNeedAccess(t *testing.T) {
	client := controlClientIn(t, "production")
	client.GetJSON("/queue-go/api/supervisors").AssertForbidden()
	for _, action := range []string{"pause", "continue", "terminate"} {
		client.PostJSON("/queue-go/api/supervisors/"+action, nil).AssertForbidden()
	}
	if s := signalsOf(t, client); s.pauseAll || !s.terminate.IsZero() {
		t.Fatalf("a refused request changed the signals: %+v", s)
	}
}
