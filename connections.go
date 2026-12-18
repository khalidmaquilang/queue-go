package queuego

import (
	"context"
	"sync"

	"go.laravel.com/db"
	"go.laravel.com/queue"
)

// databaseDriver builds the database driver for a queue connection on its
// first use, because the database is reachable only through a context.
func databaseDriver(connection, table string) func(ctx context.Context) (queue.Driver, error) {
	var (
		once   sync.Once
		driver *queue.DatabaseDriver
	)

	return func(ctx context.Context) (queue.Driver, error) {
		once.Do(func() {
			// The jobs table is written outside the caller's transaction,
			// as the framework's own driver does.
			ctx := db.Outside(ctx)
			// An empty connection is the default database, which
			// db.Connection does not know by name.
			if connection != "" {
				ctx = db.Connection(ctx, connection)
			}
			driver = queue.NewDatabaseDriver(db.From(ctx), table)
		})

		return driver, nil
	}
}
