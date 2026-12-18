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
	"go.laravel.com/mailtest"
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
	says := func(body string) bool {
		return strings.Contains(body, "database:default") && strings.Contains(body, "2m0s")
	}
	sent.AssertSentTimes[queuego.LongWait](3)
	sent.AssertSent(func(s notificationtest.Sent[queuego.LongWait]) bool {
		return !s.Queued && s.Mail != nil && s.Mail.Subject == "Long wait on queue database:default"
	})
	sent.AssertSent(func(s notificationtest.Sent[queuego.LongWait]) bool {
		text, ok := s.Message[sms.Text]()

		return ok && says(text.Body)
	})
	sent.AssertSent(func(s notificationtest.Sent[queuego.LongWait]) bool {
		message, ok := s.Message[slack.Message]()

		return ok && says(string(message.Text))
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

func failsForBad(_ context.Context, w queuego.LongWait) error {
	if w.Queue == "bad" {
		return errors.New("the pager is down")
	}

	return nil
}

func assertFailedFor(t *testing.T, n int, err error, want int, queue string) {
	t.Helper()
	if n != want || err == nil || !strings.Contains(err.Error(), queue) {
		t.Fatalf("Alert returned %d, %v, want %d and an error naming %s", n, err, want, queue)
	}
}

func TestAnAlertNobodyReceivedIsTriedAgainOnTheNextRun(t *testing.T) {
	client := newAlertApp(t, func(*queuego.Config) {}, laravel.Listen(failsForBad))
	insertWaiting(t, client, "bad", 2*time.Minute)
	insertWaiting(t, client, "good", 2*time.Minute)

	n, err := alert(t, client)
	assertFailedFor(t, n, err, 1, "database:bad")

	n, err = alert(t, client)
	assertFailedFor(t, n, err, 0, "database:bad")
}

func TestABrokenListenerDoesNotStopTheNotification(t *testing.T) {
	client := newAlertApp(t, notifyOps, laravel.Listen(failsForBad))
	insertWaiting(t, client, "bad", 2*time.Minute)
	sent := notificationtest.New(client)

	n, err := alert(t, client)
	assertFailedFor(t, n, err, 1, "database:bad")
	sent.AssertSent(func(s notificationtest.Sent[queuego.LongWait]) bool { return s.Notification.Queue == "bad" })

	// The notification arrived, so the queue is not alerted again.
	assertAlerts(t, client, 0)
}

func TestAChannelThatFailsDoesNotRepeatTheOthers(t *testing.T) {
	// Slack is not configured in the test application, so its send fails.
	client := newAlertApp(t, func(cfg *queuego.Config) {
		cfg.AlertRoutes = notification.Routes{"mail": ops["mail"], "slack": ops["slack"]}
	})
	insertWaiting(t, client, "default", 2*time.Minute)
	emails := mailtest.New(client)

	n, err := alert(t, client)
	assertFailedFor(t, n, err, 1, "database:default")
	assertAlerts(t, client, 0)

	if got := len(emails.Emails()); got != 1 {
		t.Fatalf("%d emails were sent, want 1", got)
	}
}

func TestACacheThatFailsDoesNotHideTheAlert(t *testing.T) {
	options := queuego.AppOptions(queuego.New())
	client := laraveltest.New(t, options,
		// The cache table is not migrated, so every cache call fails.
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CACHE_STORE": "database"}),
		laraveltest.RefreshDatabase,
	)
	client.TravelTo(statsNow)
	insertWaiting(t, client, "default", 2*time.Minute)
	dispatched, _ := fakeAlerts(client)

	n, err := alert(t, client)
	assertFailedFor(t, n, err, 1, "database:default")
	dispatched.AssertDispatchedTimes[queuego.LongWait](1)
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
