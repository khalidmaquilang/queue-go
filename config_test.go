package queuego_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/slack"

	"github.com/khalidmaquilang/queue-go"
)

func TestConfigDefaults(t *testing.T) {
	cfg := queuego.From(newApp(t).Context()).Config()

	if cfg.Path != "queue-go" || cfg.KeepCompleted != time.Hour || cfg.KeepFailed != 7*24*time.Hour || cfg.KeepStale != 7*24*time.Hour || cfg.KeepSnapshots != 24 || cfg.Authorize != nil {
		t.Fatalf("defaults are %+v", cfg)
	}
}

func TestConfigReadsTheEnvironment(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{
		"QUEUE_GO_PATH":           "/admin/queues/",
		"QUEUE_GO_KEEP_COMPLETED": "5",
		"QUEUE_GO_KEEP_SNAPSHOTS": "6",
	}))

	cfg := queuego.From(client.Context()).Config()
	if cfg.Path != "admin/queues" || cfg.KeepCompleted != 5*time.Minute || cfg.KeepSnapshots != 6 {
		t.Fatalf("settings are %+v", cfg)
	}
}

func TestAWeekOfSnapshotsCanBeKept(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"QUEUE_GO_KEEP_SNAPSHOTS": "2016"}))

	if got := queuego.From(client.Context()).Config().KeepSnapshots; got != 2016 {
		t.Fatalf("KeepSnapshots is %d, want 2016", got)
	}
}

func TestConfigureFunctionsChangeTheEnvironmentsSettings(t *testing.T) {
	pkg := queuego.New(func(cfg *queuego.Config) { cfg.KeepFailed = time.Minute })
	client := laraveltest.New(t, queuego.AppOptions(pkg), laraveltest.Env(map[string]string{
		"DATABASE_URL":            "sqlite::memory:",
		"QUEUE_GO_KEEP_COMPLETED": "5",
	}))

	cfg := queuego.From(client.Context()).Config()
	if cfg.KeepFailed != time.Minute || cfg.KeepCompleted != 5*time.Minute {
		t.Fatalf("settings are %+v", cfg)
	}
	cfg.Path = "changed"
	if queuego.From(client.Context()).Config().Path != "queue-go" {
		t.Fatal("Config returns the package's own settings")
	}
}

func TestABadSettingStopsTheApplication(t *testing.T) {
	tests := map[string]struct {
		name, value string
	}{
		"slash only":             {"QUEUE_GO_PATH", "/"},
		"whitespace":             {"QUEUE_GO_PATH", "a b"},
		"zero completed":         {"QUEUE_GO_KEEP_COMPLETED", "0"},
		"negative failed":        {"QUEUE_GO_KEEP_FAILED", "-1"},
		"zero stale":             {"QUEUE_GO_KEEP_STALE", "0"},
		"not a number":           {"QUEUE_GO_KEEP_COMPLETED", "soon"},
		"not a number, too":      {"QUEUE_GO_KEEP_STALE", "1.5"},
		"zero snapshots":         {"QUEUE_GO_KEEP_SNAPSHOTS", "0"},
		"negative snapshots":     {"QUEUE_GO_KEEP_SNAPSHOTS", "-1"},
		"snapshots not a number": {"QUEUE_GO_KEEP_SNAPSHOTS", "abc"},
		"over a week of buckets": {"QUEUE_GO_KEEP_SNAPSHOTS", "2017"},
		"zero alert wait":        {"QUEUE_GO_ALERT_WAIT", "0"},
		"zero alert gap":         {"QUEUE_GO_ALERT_EVERY", "0"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(map[string]string{tt.name: tt.value}),
				Packages: []laravel.Package{queuego.New()},
			})

			if err == nil || !strings.Contains(err.Error(), tt.name) {
				t.Fatalf("got %v, want an error naming %s", err, tt.name)
			}
		})
	}
}

func TestABadSettingFromCodeNamesTheVariable(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{queuego.New(func(cfg *queuego.Config) { cfg.Path = "" })},
	})

	if err == nil || !strings.Contains(err.Error(), "QUEUE_GO_PATH") {
		t.Fatalf("got %v, want an error naming QUEUE_GO_PATH", err)
	}
}

func TestSupervisorDefaults(t *testing.T) {
	got := queuego.From(newApp(t).Context()).Config().Supervisors

	want := []queuego.Supervisor{{Name: "default", Balance: queuego.BalanceOff, MaxJobs: 1, MinJobs: 1, Sleep: 3 * time.Second}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("supervisors are %+v, want %+v", got, want)
	}
}

func TestTheDefaultSupervisorReadsMaxJobs(t *testing.T) {
	env := laraveltest.Env(map[string]string{"QUEUE_GO_MAX_JOBS": "8"})

	if got := queuego.From(newApp(t, env).Context()).Config().Supervisors[0].MaxJobs; got != 8 {
		t.Fatalf("MaxJobs is %d, want 8", got)
	}

	pkg := queuego.New(func(cfg *queuego.Config) { cfg.Supervisors = []queuego.Supervisor{{Name: "mail"}} })
	client := laraveltest.New(t, queuego.AppOptions(pkg), laraveltest.Env(map[string]string{
		"DATABASE_URL":      "sqlite::memory:",
		"QUEUE_GO_MAX_JOBS": "8",
	}))
	if got := queuego.From(client.Context()).Config().Supervisors[0].MaxJobs; got != 1 {
		t.Fatalf("MaxJobs is %d, want 1 when Supervisors is set in code", got)
	}
}

func TestAnEmptySupervisorListGetsTheDefaultSupervisor(t *testing.T) {
	pkg := queuego.New(func(cfg *queuego.Config) { cfg.Supervisors = []queuego.Supervisor{} })
	client := laraveltest.New(t, queuego.AppOptions(pkg), laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))

	got := queuego.From(client.Context()).Config().Supervisors
	want := []queuego.Supervisor{{Name: "default", Balance: queuego.BalanceOff, MaxJobs: 1, MinJobs: 1, Sleep: 3 * time.Second}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("supervisors are %+v, want %+v", got, want)
	}
}

func TestSupervisorZeroValuesAreFilledIn(t *testing.T) {
	in := []queuego.Supervisor{{Name: "mail"}}
	pkg := queuego.New(func(cfg *queuego.Config) { cfg.Supervisors = in })
	client := laraveltest.New(t, queuego.AppOptions(pkg), laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}))

	got := queuego.From(client.Context()).Config().Supervisors
	want := []queuego.Supervisor{{Name: "mail", Balance: queuego.BalanceOff, MaxJobs: 1, MinJobs: 1, Sleep: 3 * time.Second}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("supervisors are %+v, want %+v", got, want)
	}
	if in[0].MaxJobs != 0 {
		t.Fatal("the caller's slice was changed")
	}
}

func TestABadSupervisorStopsTheApplication(t *testing.T) {
	tests := map[string][]queuego.Supervisor{
		"empty name":       {{}},
		"name with space":  {{Name: "a b"}},
		"same name twice":  {{Name: "a"}, {Name: "a"}},
		"empty queue":      {{Name: "a", Queues: []string{""}}},
		"repeated queue":   {{Name: "a", Queues: []string{"x", "x"}}},
		"unknown balance":  {{Name: "a", Balance: "fast"}},
		"negative max":     {{Name: "a", MaxJobs: -1}},
		"negative min":     {{Name: "a", MinJobs: -1}},
		"negative sleep":   {{Name: "a", Sleep: -1}},
		"simple too small": {{Name: "a", Balance: queuego.BalanceSimple, Queues: []string{"x", "y", "z"}, MaxJobs: 2}},
		"auto too small":   {{Name: "a", Balance: queuego.BalanceAuto, Queues: []string{"x", "y"}, MinJobs: 3, MaxJobs: 5}},
	}
	for name, supervisors := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(nil),
				Packages: []laravel.Package{queuego.New(func(cfg *queuego.Config) { cfg.Supervisors = supervisors })},
			})

			if err == nil || !strings.Contains(err.Error(), "Supervisors[") {
				t.Fatalf("got %v, want an error naming the supervisor", err)
			}
		})
	}
}

func TestTwoSupervisorsMayShareAQueue(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Env:    config.NewEnv(nil),
		Packages: []laravel.Package{queuego.New(func(cfg *queuego.Config) {
			cfg.Supervisors = []queuego.Supervisor{{Name: "a", Queues: []string{"x"}}, {Name: "b", Queues: []string{"x"}}}
		})},
	})

	if err != nil {
		t.Fatalf("startup failed: %v", err)
	}
}

func TestAlertDefaults(t *testing.T) {
	cfg := queuego.From(newApp(t).Context()).Config()

	if cfg.AlertWait != time.Minute || cfg.AlertEvery != 5*time.Minute || cfg.AlertWaits != nil || cfg.AlertRoutes != nil {
		t.Fatalf("defaults are %+v", cfg)
	}
}

func TestAlertSettingsReadTheEnvironment(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{
		"QUEUE_GO_ALERT_WAIT":  "90",
		"QUEUE_GO_ALERT_EVERY": "10",
	}))

	cfg := queuego.From(client.Context()).Config()
	if cfg.AlertWait != 90*time.Second || cfg.AlertEvery != 10*time.Minute {
		t.Fatalf("settings are %+v", cfg)
	}
}

func TestAQueuesAlertWaitMayBeZeroButNotNegative(t *testing.T) {
	register := func(wait time.Duration) error {
		_, err := laravel.New(laravel.Options{
			Config: laraveltest.Config(),
			Env:    config.NewEnv(nil),
			Packages: []laravel.Package{queuego.New(func(cfg *queuego.Config) {
				cfg.AlertWaits = map[string]time.Duration{"database:default": wait}
			})},
		})

		return err
	}

	if err := register(0); err != nil {
		t.Fatalf("zero is refused: %v", err)
	}
	if err := register(-time.Second); err == nil || !strings.Contains(err.Error(), "database:default") {
		t.Fatalf("got %v, want an error naming database:default", err)
	}
}

func TestAlertRoutesAreCheckedAtStartup(t *testing.T) {
	register := func(routes notification.Routes) error {
		_, err := laravel.New(laravel.Options{
			Config:   laraveltest.Config(),
			Env:      config.NewEnv(nil),
			Packages: []laravel.Package{queuego.New(func(cfg *queuego.Config) { cfg.AlertRoutes = routes })},
		})

		return err
	}

	good := notification.Routes{"mail": mail.Addr("ops@example.com"), "slack": slack.Route{Channel: "C0123ABCDEF"}, "sms": "+15555550100"}
	if err := register(good); err != nil {
		t.Fatalf("good routes are refused: %v", err)
	}
	for name, routes := range map[string]notification.Routes{
		"a string for mail":  {"mail": "ops@example.com"},
		"an unknown key":     {"email": mail.Addr("ops@example.com")},
		"a string for slack": {"slack": "C0123ABCDEF"},
	} {
		if err := register(routes); err == nil || !strings.Contains(err.Error(), "AlertRoutes") {
			t.Fatalf("%s: got %v, want an error naming AlertRoutes", name, err)
		}
	}
}
