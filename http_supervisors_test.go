package queuego

import (
	"encoding/json"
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
			{"name": "default", "connection": "database", "balance": "auto", "max_jobs": 10, "paused": false,
			 "queues": [{"name": "high", "slots": 7, "running": 7}]}]},
		{"name": "web-2-a1b2", "supervisors": [
			{"name": "mail", "connection": "database", "balance": "off", "max_jobs": 2, "paused": true, "queues": []}]}]}`), &want); err != nil {
		t.Fatal(err)
	}
	if got := client.GetJSON("/queue-go/api/supervisors").AssertOK().JSON[any](); !reflect.DeepEqual(got, want) {
		t.Fatalf("the body is %v, want %v", got, want)
	}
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
	client.PostJSON("/queue-go/api/supervisors/continue", map[string]string{"supervisor": "defualt"}).AssertNotFound()
}

func TestSupervisorsPauseToleratesAnyBody(t *testing.T) {
	client := newControlClient(t)
	client.Post("/queue-go/api/supervisors/pause", nil).AssertNoContent()
	if !signalsOf(t, client).pauseAll {
		t.Fatal("an empty body didn't pause everything")
	}
	client.PostJSON("/queue-go/api/supervisors/continue", "nope").AssertNoContent()
	if signalsOf(t, client).pauseAll {
		t.Fatal("a body that isn't an object didn't continue everything")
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
