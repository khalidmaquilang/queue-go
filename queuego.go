// Package queuego tracks queued jobs and serves a dashboard for them in a
// Laravel for Go application.
package queuego

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/queue"
)

// Config holds the package's settings.
type Config struct{}

// Package is the queue-go package. Install it with laravel.Options.Packages.
type Package struct {
	config Config
	rec    recorder
}

// New returns the package, applying each configure function in order.
func New(configure ...func(cfg *Config)) *Package {
	p := &Package{}
	for _, fn := range configure {
		fn(&p.config)
	}

	return p
}

// Register installs the package in an application.
func (p *Package) Register(app *laravel.Registrar) error {
	app.Services(p)
	for name, c := range app.Config().Queue.Connections {
		if c.Driver != "database" {
			continue
		}
		app.QueueConnection(name, queue.Connection{
			Driver: &tracked{connection: name, inner: databaseDriver(c.Connection, c.Table), rec: p.recorder},
			Queue:  c.Queue,
		})
	}

	return nil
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
