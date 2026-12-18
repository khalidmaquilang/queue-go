package queuego_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"

	"github.com/khalidmaquilang/queue-go"
)

func TestTheWrapperKeepsTheDriverContract(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "queue.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(t.Context(), "create table jobs (id integer primary key autoincrement, queue varchar(255) not null, payload text not null, attempts integer not null default 0, reserved_at datetime, available_at datetime not null, created_at datetime not null)"); err != nil {
		t.Fatal(err)
	}

	queuetest.TestDriver(t, queuego.Track("database", queue.NewDatabaseDriver(conn, "jobs")))
}

type plainDriver struct{}

func (plainDriver) Push(context.Context, string, []byte, time.Duration) error { return nil }

func (plainDriver) Reserve(context.Context, []string) (queue.Reserved, error) { return nil, nil }

func (plainDriver) Clear(context.Context, string) (int64, error) { return 0, nil }

type fullDriver struct{ plainDriver }

func (fullDriver) PushBulk(context.Context, string, [][]byte) error { return nil }

func (fullDriver) Sizes(context.Context, string) (queue.Sizes, error) { return queue.Sizes{}, nil }

func (fullDriver) Close() error { return nil }

func TestTrackAddsNoOptionalInterfaces(t *testing.T) {
	for _, tc := range []struct {
		name   string
		driver queue.Driver
		want   bool
	}{
		{"a driver with no optional interfaces", plainDriver{}, false},
		{"a driver with every optional interface", fullDriver{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := queuego.Track("x", tc.driver)
			_, bulk := wrapped.(queue.BulkPusher)
			_, sizer := wrapped.(queue.Sizer)
			_, closer := wrapped.(io.Closer)
			if bulk != tc.want || sizer != tc.want || closer != tc.want {
				t.Fatalf("the wrapper is a BulkPusher %t, Sizer %t, io.Closer %t, want %t for each", bulk, sizer, closer, tc.want)
			}
		})
	}
}

func TestAnUnconfiguredRedisConnectionIsLeftAlone(t *testing.T) {
	options := queuego.AppOptions(queuego.New())
	options.Env = config.NewEnv(map[string]string{"QUEUE_CONNECTION": "redis"})
	options.Configure = func(cfg *config.Config, _ *config.Env) {
		cfg.Redis.Connections = map[string]config.RedisConnection{}
	}

	app, err := laravel.New(options)
	if app != nil {
		t.Cleanup(func() { _ = app.Close() })
	}
	if err == nil || !strings.Contains(err.Error(), "config.Redis.Connections") {
		t.Fatalf("laravel.New returned %v, want the framework's error naming config.Redis.Connections", err)
	}
}

type countingDriver struct {
	plainDriver
	pushes *int
}

func (d countingDriver) Push(context.Context, string, []byte, time.Duration) error {
	*d.pushes++

	return nil
}

func TestTrackPassesThroughInAnApplicationWithoutThePackage(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})
	var pushes int

	if err := queuego.Track("x", countingDriver{pushes: &pushes}).Push(client.Context(), "default", []byte(`{"id":"a"}`), 0); err != nil {
		t.Fatal(err)
	}
	if pushes != 1 {
		t.Fatalf("the driver saw %d pushes, want 1", pushes)
	}
}
