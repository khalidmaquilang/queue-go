package queuego

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/queue"
)

// AppOptions builds the application that package tests run against. It lives
// in package queuego so internal and external tests share it.
func AppOptions(pkg *Package) laravel.Options {
	return laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000003_create_jobs_table", Run: queue.CreateTables},
		},
		Packages: []laravel.Package{pkg},
		Jobs:     []any{Succeeds{}, FailsOnce{}, AlwaysFails{}, Gated{}},
	}
}
