# queue-go

A Go package for the Laravel for Go framework (`go.laravel.com`) that tracks queued jobs and serves a dashboard. It is a plain Go module laid out flat at the repository root, not a Laravel application.

## Commands

- Run tests: `go test ./...`
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Build the frontend (in `frontend/`): `npm run build`

## Conventions

- Module path `github.com/khalidmaquilang/queue-go`; Go package name `queuego`.
- Never guess framework APIs. The docs ship with the module: run `go list -m -f '{{.Dir}}' go.laravel.com` and read `docs/packages.md` and `docs/testing.md` there.
- `Register` may run more than once on one value, so assign, never append.
- Tests build an application through `newApp` in `helpers_test.go`; `AppOptions` in `export_test.go` supplies its options.
- Comments only for a non-obvious why.
