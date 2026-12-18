package queuego_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/khalidmaquilang/queue-go"
)

func TestTheDashboardShellLoads(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	client.Get("/queue-go").AssertOK().
		AssertSee(`id="queue-go"`).
		AssertSee(`data-base="/queue-go"`).
		AssertSee(`data-csrf="`).
		AssertDontSee(`data-csrf=""`).
		AssertSee("/vendor/queue-go/app.js").
		AssertSee("/vendor/queue-go/style.css")
}

func TestTheBuiltAssetsAreServed(t *testing.T) {
	client := newAPIApp(t, queuego.New())

	client.Get("/vendor/queue-go/app.js").AssertOK()
	client.Get("/vendor/queue-go/style.css").AssertOK()
}

func TestTheDashboardFollowsTheConfiguredPath(t *testing.T) {
	client := newAPIApp(t, queuego.New(), laraveltest.Env(map[string]string{"QUEUE_GO_PATH": "admin/queues"}))

	client.Get("/admin/queues").AssertOK().AssertSee(`data-base="/admin/queues"`)
	client.Get("/queue-go").AssertNotFound()
}

func TestTheDashboardIsForbiddenInProductionByDefault(t *testing.T) {
	newAPIApp(t, queuego.New(), production).Get("/queue-go").AssertForbidden()
}
