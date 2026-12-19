package queuego

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/slack"
	"go.laravel.com/web"
)

// Config holds the package's settings. The environment sets them, and the
// functions given to New change them afterwards.
type Config struct {
	// Path is where the dashboard is served. QUEUE_GO_PATH sets it.
	Path string
	// KeepCompleted is how long completed jobs are kept.
	// QUEUE_GO_KEEP_COMPLETED sets it, in minutes.
	KeepCompleted time.Duration
	// KeepFailed is how long failed jobs are kept. QUEUE_GO_KEEP_FAILED sets
	// it, in minutes.
	KeepFailed time.Duration
	// KeepStale is how long jobs that never finished are kept, counted from
	// their last change. QUEUE_GO_KEEP_STALE sets it, in minutes.
	KeepStale time.Duration
	// KeepSnapshots is how many five-minute buckets of statistics are kept,
	// from 1 to 2016 (a week). QUEUE_GO_KEEP_SNAPSHOTS sets it.
	KeepSnapshots int
	// AlertWait is how long a queue's longest-waiting job may wait before
	// the queue alerts. QUEUE_GO_ALERT_WAIT sets it, in seconds.
	AlertWait time.Duration
	// AlertWaits replaces AlertWait for the queues it names, keyed
	// "connection:queue". Zero turns that queue's alerts off.
	AlertWaits map[string]time.Duration
	// AlertEvery is the shortest gap between two alerts for one queue.
	// QUEUE_GO_ALERT_EVERY sets it, in minutes.
	AlertEvery time.Duration
	// AlertRoutes is who a LongWait is sent to. Nil sends no notification;
	// the event is dispatched either way.
	AlertRoutes notification.Routes
	// Tags names the tags a job is stored with when it is dispatched, such as
	// "user:5". Nil stores none, and the tags column need not exist. A tag is
	// trimmed, and an empty tag, a repeat, one containing a newline or a NUL
	// byte, or one that isn't valid UTF-8 is dropped.
	Tags func(job Job) []string
	// Silenced lists full job names whose completed jobs the dashboard leaves
	// out of the Completed list.
	Silenced []string
	// Authorize decides who may see the dashboard. Nil lets everyone in
	// when the application runs in the local environment, and no one
	// elsewhere.
	Authorize func(r *web.Request) bool
	// Supervisors are the worker pools queue-go runs. Nil runs one named
	// "default", sized by QUEUE_GO_MAX_JOBS.
	Supervisors []Supervisor
}

// Balance is how a supervisor shares its workers between its queues.
type Balance string

const (
	BalanceOff    Balance = "off"
	BalanceSimple Balance = "simple"
	BalanceAuto   Balance = "auto"
)

// Supervisor is one pool of workers. Zero Balance, MaxJobs, MinJobs and Sleep
// take their defaults: off, 1, 1 and 3 seconds.
type Supervisor struct {
	Name       string
	Connection string   // "" means the default queue connection
	Queues     []string // nil means the connection's default queue
	Balance    Balance
	MaxJobs    int
	MinJobs    int
	Sleep      time.Duration
}

const maxKeepSnapshots = 7 * 24 * 60 / 5

func readConfig(env *config.Env, configure []func(cfg *Config)) (Config, error) {
	cfg := Config{
		Path:          env.String("QUEUE_GO_PATH", "queue-go"),
		KeepCompleted: minutes(env, "QUEUE_GO_KEEP_COMPLETED", 60),
		KeepFailed:    minutes(env, "QUEUE_GO_KEEP_FAILED", 7*24*60),
		KeepStale:     minutes(env, "QUEUE_GO_KEEP_STALE", 7*24*60),
		KeepSnapshots: env.Int("QUEUE_GO_KEEP_SNAPSHOTS", 24),
		AlertWait:     time.Duration(env.Int("QUEUE_GO_ALERT_WAIT", 60)) * time.Second,
		AlertEvery:    minutes(env, "QUEUE_GO_ALERT_EVERY", 5),
	}
	for _, fn := range configure {
		fn(&cfg)
	}
	cfg.Path = strings.Trim(cfg.Path, "/")
	if len(cfg.Supervisors) == 0 {
		cfg.Supervisors = []Supervisor{{Name: "default", MaxJobs: env.Int("QUEUE_GO_MAX_JOBS", 1)}}
	}
	cfg.Supervisors = slices.Clone(cfg.Supervisors)
	for i := range cfg.Supervisors {
		s := &cfg.Supervisors[i]
		if s.Balance == "" {
			s.Balance = BalanceOff
		}
		if s.MaxJobs == 0 {
			s.MaxJobs = 1
		}
		if s.MinJobs == 0 {
			s.MinJobs = 1
		}
		if s.Sleep == 0 {
			s.Sleep = 3 * time.Second
		}
	}

	return cfg, cfg.validate()
}

func minutes(env *config.Env, name string, fallback int) time.Duration {
	return time.Duration(env.Int(name, fallback)) * time.Minute
}

func (c Config) validate() error {
	if c.Path == "" || strings.IndexFunc(c.Path, unicode.IsSpace) >= 0 {
		return fmt.Errorf("QUEUE_GO_PATH %q must not be empty or contain whitespace", c.Path)
	}
	for _, d := range []struct {
		name  string
		value time.Duration
	}{
		{"QUEUE_GO_KEEP_COMPLETED", c.KeepCompleted},
		{"QUEUE_GO_KEEP_FAILED", c.KeepFailed},
		{"QUEUE_GO_KEEP_STALE", c.KeepStale},
		{"QUEUE_GO_ALERT_EVERY", c.AlertEvery},
	} {
		if d.value <= 0 {
			return fmt.Errorf("%s must be more than zero minutes", d.name)
		}
	}
	if c.AlertWait <= 0 {
		return errors.New("QUEUE_GO_ALERT_WAIT must be more than zero seconds")
	}
	for queue, wait := range c.AlertWaits {
		if wait < 0 {
			return fmt.Errorf("AlertWaits[%q] must not be negative", queue)
		}
	}
	for channel, route := range c.AlertRoutes {
		ok := false
		switch channel {
		case "mail":
			_, ok = route.(mail.Address)
		case "slack":
			_, ok = route.(slack.Route)
		case "sms":
			_, ok = route.(string)
		}
		if !ok {
			return fmt.Errorf(`AlertRoutes[%q] is a %T: use "mail" with a mail.Address, "slack" with a slack.Route or "sms" with a phone number string`, channel, route)
		}
	}
	if c.KeepSnapshots < 1 || c.KeepSnapshots > maxKeepSnapshots {
		return errors.New("QUEUE_GO_KEEP_SNAPSHOTS must be from 1 to 2016, a week of five-minute periods")
	}

	names := map[string]bool{}
	for i, s := range c.Supervisors {
		if err := s.validate(); err != nil {
			return fmt.Errorf("Supervisors[%d] %q: %w", i, s.Name, err)
		}
		if names[s.Name] {
			return fmt.Errorf("Supervisors[%d] %q: the name is used twice", i, s.Name)
		}
		names[s.Name] = true
	}

	return nil
}

func (s Supervisor) validate() error {
	if s.Name == "" || strings.IndexFunc(s.Name, func(r rune) bool {
		return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_')
	}) >= 0 {
		return errors.New("the name must be letters, digits, - and _")
	}
	switch s.Balance {
	case BalanceOff, BalanceSimple, BalanceAuto:
	default:
		return fmt.Errorf("Balance %q must be off, simple or auto", s.Balance)
	}
	if s.MaxJobs < 1 || s.MinJobs < 1 || s.Sleep < 0 {
		return errors.New("MaxJobs and MinJobs must be at least 1 and Sleep must not be negative")
	}
	seen := map[string]bool{}
	for _, q := range s.Queues {
		if q == "" || seen[q] {
			return fmt.Errorf("queue %q is empty or repeated", q)
		}
		seen[q] = true
	}
	queues := max(len(s.Queues), 1)
	if s.Balance == BalanceSimple && s.MaxJobs < queues {
		return fmt.Errorf("MaxJobs %d is less than its %d queues", s.MaxJobs, queues)
	}
	if s.Balance == BalanceAuto && s.MinJobs*queues > s.MaxJobs {
		return fmt.Errorf("MinJobs %d for each of %d queues is more than MaxJobs %d", s.MinJobs, queues, s.MaxJobs)
	}

	return nil
}

// Config returns the settings the package registered with.
func (p *Package) Config() Config {
	return p.config
}
