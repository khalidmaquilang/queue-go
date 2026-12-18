package queuego

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/queue/redisqueue"
	"go.laravel.com/redis"
)

// databaseDriver builds the database driver for a queue connection.
func databaseDriver(connection, table string) func(ctx context.Context) (queue.Driver, error) {
	return lazily(func(ctx context.Context) queue.Driver {
		// The jobs table is written outside the caller's transaction,
		// as the framework's own driver does.
		ctx = db.Outside(ctx)
		// An empty connection is the default database, which
		// db.Connection does not know by name.
		if connection != "" {
			ctx = db.Connection(ctx, connection)
		}

		return queue.NewDatabaseDriver(db.From(ctx), table)
	})
}

// redisDriver builds the Redis driver for a queue connection.
func redisDriver(connection string, blockFor time.Duration) func(ctx context.Context) (queue.Driver, error) {
	return lazily(func(ctx context.Context) queue.Driver {
		return redisqueue.New(redis.Connection(ctx, connection), blockFor)
	})
}

// lazily builds a driver on its first successful use, because the database
// and Redis are reachable only through a context. The framework's accessors
// panic on a context without an application; that panic fails the call as an
// error, and the next call tries again.
func lazily(build func(ctx context.Context) queue.Driver) func(ctx context.Context) (queue.Driver, error) {
	var (
		mu     sync.Mutex
		driver queue.Driver
	)

	return func(ctx context.Context) (_ queue.Driver, err error) {
		mu.Lock()
		defer mu.Unlock()
		if driver == nil {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("queuego: couldn't build the queue driver: %v", r)
				}
			}()
			driver = build(ctx)
		}

		return driver, nil
	}
}
