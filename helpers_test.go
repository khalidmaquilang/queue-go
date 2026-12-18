package queuego_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/khalidmaquilang/queue-go"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, queuego.AppOptions(queuego.New()), with...)
}
