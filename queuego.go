// Package queuego tracks queued jobs and serves a dashboard for them in a
// Laravel for Go application.
package queuego

import (
	"context"

	laravel "go.laravel.com"
)

// Config holds the package's settings.
type Config struct{}

// Package is the queue-go package. Install it with laravel.Options.Packages.
type Package struct {
	config Config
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

	return nil
}

// From returns the Package that ctx's application installed.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}
