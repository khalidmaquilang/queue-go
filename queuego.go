// Package queuego tracks queued jobs and serves a dashboard for them in a
// Laravel for Go application.
package queuego

import (
	"context"
	"embed"
	"io/fs"
	"slices"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/queue"
	"go.laravel.com/routing"

	"github.com/khalidmaquilang/queue-go/migrations"
)

//go:embed views
var views embed.FS

// The dashboard's built frontend; frontend/ holds its source.
//
//go:embed dist
var dist embed.FS

// Package is the queue-go package. Install it with laravel.Options.Packages.
type Package struct {
	configure []func(cfg *Config)
	config    Config
	rec       recorder
	// connections are the queue connections the package tracks.
	connections []string
	// snapshotReadLogged keeps a missing snapshot table, which the dashboard
	// polls into, to one log line.
	snapshotReadLogged sync.Once
}

// New returns the package, applying each configure function in order.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// Register installs the package in an application.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := readConfig(app.Env(), p.configure)
	if err != nil {
		return err
	}
	p.config = cfg
	app.Services(p)
	app.Commands(pruneCommand{pkg: p}, snapshotCommand{pkg: p}, clearMetricsCommand{pkg: p}, alertCommand{pkg: p},
		pauseCommand{pkg: p}, continueCommand{pkg: p}, terminateCommand{pkg: p}, statusCommand{pkg: p}, &workCommand{pkg: p})
	app.Schedule(p.schedulePrune)
	app.Schedule(p.scheduleSnapshot)
	app.Schedule(p.scheduleAlert)
	app.Migrations(migrations.All...)
	app.Listeners(laravel.Listen(onProcessed), laravel.Listen(onFailed))
	if p.rec == nil {
		p.rec = store{tags: cfg.Tags}
	}
	appCfg := app.Config()
	p.connections = nil
	for name, c := range appCfg.Queue.Connections {
		var inner func(ctx context.Context) (queue.Driver, error)
		switch c.Driver {
		case "database":
			inner = databaseDriver(c.Connection, c.Table)
		case "redis":
			// The framework turns this connection into one that fails at
			// startup with an error naming the missing Redis connection; a
			// wrapper would hide it.
			if _, ok := appCfg.Redis.Connections[c.Connection]; !ok {
				continue
			}
			inner = redisDriver(c.Connection, c.BlockFor)
		default:
			continue
		}
		p.connections = append(p.connections, name)
		t := &tracked{connection: name, inner: inner, rec: func(context.Context) recorder { return p.recorder() }}
		// Both framework drivers push in bulk and report sizes, and neither
		// is closed by the queue.
		app.QueueConnection(name, queue.Connection{Driver: wrap(t, true, true, nil), Queue: c.Queue})
	}

	slices.Sort(p.connections)
	viewFiles, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("queue-go", viewFiles)
	assetFiles, err := fs.Sub(dist, "dist")
	if err != nil {
		return err
	}
	app.Assets("queue-go", assetFiles)
	app.Web(func(route *routing.Router, _ *config.Config) { p.routes(route) })

	return nil
}

// Job returns the tracked job with the given id and its attempts, and whether
// there is one.
func (p *Package) Job(ctx context.Context, id string) (Job, []Attempt, bool, error) {
	return store{}.findJob(ctx, id)
}

func (p *Package) recorder() recorder {
	if p.rec == nil {
		return noRecorder{}
	}

	return p.rec
}

// From returns the Package that ctx's application installed.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}
