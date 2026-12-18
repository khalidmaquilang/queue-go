package queuego_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"
	"go.laravel.com/slack"
	"go.laravel.com/sms"

	"github.com/khalidmaquilang/queue-go"
)

var ops = notification.Routes{
	"mail":  mail.Addr("ops@example.com", "Ops"),
	"sms":   "+15555550100",
	"slack": slack.Route{Channel: "C0123ABCDEF"},
}

func newAlertApp(t *testing.T, configure func(cfg *queuego.Config), listeners ...laravel.Listener) *laraveltest.Client {
	t.Helper()

	options := queuego.AppOptions(queuego.New(configure))
	options.Listeners = listeners
	client := laraveltest.New(t, options,
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
	)
	client.TravelTo(statsNow)

	return client
}

func notifyOps(cfg *queuego.Config) { cfg.AlertRoutes = ops }

func insertWaiting(t *testing.T, client *laraveltest.Client, queue string, waited time.Duration) {
	t.Helper()
	insertTracked(t, client, "waiting-"+queue, queue, queuego.StatusPending, statsNow.Add(-waited), statsNow.Add(-waited))
}

func alert(t *testing.T, client *laraveltest.Client) (int, error) {
	t.Helper()

	return queuego.From(client.Context()).Alert(client.Context())
}

func assertAlerts(t *testing.T, client *laraveltest.Client, want int) {
	t.Helper()
	if n, err := alert(t, client); n != want || err != nil {
		t.Fatalf("Alert returned %d, %v, want %d", n, err, want)
	}
}

func fakeAlerts(client *laraveltest.Client) (*eventtest.Fake, *notificationtest.Fake) {
	return eventtest.New(client, eventtest.Only(queuego.LongWait{})), notificationtest.New(client)
}

func TestASlowQueueAlerts(t *testing.T) {
	client := newAlertApp(t, notifyOps)
	insertWaiting(t, client, "default", 2*time.Minute)
	dispatched, sent := fakeAlerts(client)

	assertAlerts(t, client, 1)

	dispatched.AssertDispatchedTimes[queuego.LongWait](1)
	dispatched.AssertDispatched(func(w queuego.LongWait) bool {
		return w.Connection == "database" && w.Queue == "default" && w.Wait == 2*time.Minute
	})
	sent.AssertSentTo(ops, func(s notificationtest.Sent[queuego.LongWait]) bool {
		text, hasText := s.Message[sms.Text]()
		message, hasMessage := s.Message[slack.Message]()
		says := func(body string) bool {
			return strings.Contains(body, "database:default") && strings.Contains(body, "2m0s")
		}

		return !s.Queued && s.Mail != nil && s.Mail.Subject == "Long wait on queue database:default" &&
			hasText && says(text.Body) && hasMessage && says(string(message.Text))
	})
}

func TestAQueueAtItsThresholdDoesNotAlert(t *testing.T) {
	client := newAlertApp(t, notifyOps)
	insertWaiting(t, client, "default", time.Minute)
	dispatched, sent := fakeAlerts(client)

	assertAlerts(t, client, 0)

	dispatched.AssertNotDispatched[queuego.LongWait]()
	sent.AssertNothingSent()
}

func TestASlowQueueAlertsOncePerAlertEvery(t *testing.T) {
	client := newAlertApp(t, notifyOps)
	insertWaiting(t, client, "default", 2*time.Minute)
	dispatched, _ := fakeAlerts(client)

	assertAlerts(t, client, 1)
	client.Travel(4 * time.Minute)
	assertAlerts(t, client, 0)
	client.Travel(time.Minute + time.Second)
	assertAlerts(t, client, 1)

	dispatched.AssertDispatchedTimes[queuego.LongWait](2)
}

func TestAnOverrideAppliesToItsQueueOnly(t *testing.T) {
	client := newAlertApp(t, func(cfg *queuego.Config) {
		cfg.AlertWaits = map[string]time.Duration{
			"database:default": 10 * time.Minute,
			"database:a:b":     30 * time.Second,
			"database:off":     0,
			"database:empty":   time.Second,
		}
	})
	insertWaiting(t, client, "default", 2*time.Minute)
	insertWaiting(t, client, "off", 2*time.Minute)
	insertWaiting(t, client, "a:b", 45*time.Second)
	insertWaiting(t, client, "other", 45*time.Second)
	dispatched, _ := fakeAlerts(client)

	assertAlerts(t, client, 1)

	dispatched.AssertDispatchedTimes[queuego.LongWait](1)
	dispatched.AssertDispatched(func(w queuego.LongWait) bool { return w.Queue == "a:b" })
}

func TestWithoutRoutesOnlyTheEventFires(t *testing.T) {
	client := newAlertApp(t, func(*queuego.Config) {})
	insertWaiting(t, client, "default", 2*time.Minute)
	dispatched, sent := fakeAlerts(client)

	assertAlerts(t, client, 1)

	dispatched.AssertDispatchedTimes[queuego.LongWait](1)
	sent.AssertNothingSent()
}

func TestAFailedAlertIsTriedAgainOnTheNextRun(t *testing.T) {
	client := newAlertApp(t, notifyOps, laravel.Listen(func(_ context.Context, w queuego.LongWait) error {
		if w.Queue == "bad" {
			return errors.New("the pager is down")
		}

		return nil
	}))
	insertWaiting(t, client, "bad", 2*time.Minute)
	insertWaiting(t, client, "good", 2*time.Minute)
	sent := notificationtest.New(client)

	n, err := alert(t, client)
	if n != 1 || err == nil || !strings.Contains(err.Error(), "database:bad") {
		t.Fatalf("Alert returned %d, %v, want 1 and an error naming database:bad", n, err)
	}
	sent.AssertSentTimes[queuego.LongWait](1)
	sent.AssertSent(func(s notificationtest.Sent[queuego.LongWait]) bool { return s.Notification.Queue == "good" })

	n, err = alert(t, client)
	if n != 0 || err == nil || !strings.Contains(err.Error(), "database:bad") {
		t.Fatalf("the second Alert returned %d, %v, want 0 and an error naming database:bad", n, err)
	}
	sent.AssertSentTimes[queuego.LongWait](1)
}

func TestTheAlertCommandReportsItsCount(t *testing.T) {
	client := newAlertApp(t, func(*queuego.Config) {})

	client.Command("queue-go:alert").AssertSuccessful().AssertOutputContains("Raised 0 alerts.")
	insertWaiting(t, client, "default", 2*time.Minute)
	client.Command("queue-go:alert").AssertSuccessful().AssertOutputContains("Raised 1 alert.")
}

func TestTheAlertScheduleIsRegistered(t *testing.T) {
	client := newAlertApp(t, func(*queuego.Config) {})

	client.Command("schedule:list").AssertSuccessful().
		AssertOutputContains("queue-go-alert").
		AssertOutputContains("* * * * *")
}
