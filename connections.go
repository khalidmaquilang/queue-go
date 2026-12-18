package queuego

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/queue/redisqueue"
	"go.laravel.com/redis"
)

// databaseDriver builds the database driver for a queue connection.
func databaseDriver(connection, table string) func(ctx context.Context) (queue.Driver, error) {
	return lazily(func(ctx context.Context) queue.Driver {
		// The driver is built once, from whichever context comes first, and
		// the jobs table must not follow that context's connection or
		// transaction.
		ctx = defaultDatabase(ctx)
		if connection != "" {
			ctx = db.Connection(ctx, connection)
		}

		return queue.NewDatabaseDriver(db.From(ctx), table)
	})
}

// defaultDatabase returns a copy of ctx whose queries run on the application's
// default database, outside any transaction, whatever connection ctx was bound
// to. The framework has no accessor for the default database, and db.Outside
// keeps a named connection, so the copy hides package db's binding: db.From
// then falls back to the application's default, as it documents.
func defaultDatabase(ctx context.Context) context.Context {
	return unbound{ctx}
}

// binding is a context with nothing but package db's binding. Its key is
// unexported, so unbound recognises it by asking binding for each key.
var (
	bound   = new(db.DB)
	binding = bound.Context(context.Background())
)

type unbound struct{ context.Context }

func (c unbound) Value(key any) any {
	if binding.Value(key) == bound {
		return nil
	}

	return c.Context.Value(key)
}

// redisDriver builds the Redis driver for a queue connection.
func redisDriver(connection string, blockFor time.Duration) func(ctx context.Context) (queue.Driver, error) {
	return lazily(func(ctx context.Context) queue.Driver {
		return redisqueue.New(redis.Connection(ctx, connection), blockFor)
	})
}

// Both drivers must keep the optional interfaces that Register's wrapper
// claims for them.
var (
	_ queue.BulkPusher = (*queue.DatabaseDriver)(nil)
	_ queue.Sizer      = (*queue.DatabaseDriver)(nil)
	_ queue.BulkPusher = (*redisqueue.Driver)(nil)
	_ queue.Sizer      = (*redisqueue.Driver)(nil)
)

// lazily builds a driver on its first successful use, because the database
// and Redis are reachable only through a context. The framework's accessors
// panic on a context without an application; that panic fails the call as an
// error, and the next call tries again.
func lazily(build func(ctx context.Context) queue.Driver) func(ctx context.Context) (queue.Driver, error) {
	var (
		built atomic.Pointer[queue.Driver]
		mu    sync.Mutex
	)

	return func(ctx context.Context) (_ queue.Driver, err error) {
		if d := built.Load(); d != nil {
			return *d, nil
		}
		mu.Lock()
		defer mu.Unlock()
		if d := built.Load(); d != nil {
			return *d, nil
		}
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("queuego: couldn't build the queue driver: %v", r)
			}
		}()
		driver := build(ctx)
		built.Store(&driver)

		return driver, nil
	}
}
