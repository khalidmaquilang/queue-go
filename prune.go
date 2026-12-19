package queuego

import (
	"context"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schedule"
)

// Prune deletes tracked jobs that are older than the settings keep, with
// their attempts, and returns how many jobs it deleted.
func (p *Package) Prune(ctx context.Context) (int64, error) {
	return store{}.prune(ctx, date.Now(ctx), p.config)
}

func (store) prune(ctx context.Context, now time.Time, cfg Config) (int64, error) {
	ctx = defaultDatabase(ctx)
	deleted, err := db.Table(jobsTable).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("status", string(StatusCompleted)).WhereLt("updated_at", now.Add(-cfg.KeepCompleted))
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("status", string(StatusFailed)).WhereLt("updated_at", now.Add(-cfg.KeepFailed))
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.
				WhereIn("status", []string{string(StatusPending), string(StatusDelayed), string(StatusRunning)}).
				WhereLt("updated_at", now.Add(-cfg.KeepStale)).
				// A job delayed for longer than KeepStale is still waiting.
				WhereGroup(func(q *db.Query) *db.Query {
					return q.WhereNull("available_at").OrWhere("available_at", "<=", now)
				})
		}).
		Delete(ctx)
	if err != nil {
		return 0, err
	}

	// This also catches attempts left by an interrupted prune or clear.
	_, err = db.Table(attemptsTable).WhereNotIn("job_id", db.Table(jobsTable).Select("id")).Delete(ctx)
	if err != nil {
		return deleted, err
	}

	// Rows of processes that died without saying goodbye.
	_, err = db.Table(supervisorsTable).WhereLt("beat_at", now.Add(-time.Minute)).Delete(ctx)

	return deleted, err
}

type pruneCommand struct{ pkg *Package }

func (pruneCommand) Name() string        { return "queue-go:prune" }
func (pruneCommand) Description() string { return "Delete tracked jobs that are past their retention" }

func (c pruneCommand) Run(ctx context.Context, out *console.Console) error {
	n, err := c.pkg.Prune(ctx)
	if err != nil {
		return err
	}
	out.Linef("Deleted %d jobs.", n)

	return nil
}

func (p *Package) schedulePrune(ctx context.Context, s *schedule.Schedule) {
	s.Call("queue-go-prune", func(ctx context.Context) error {
		_, err := p.Prune(ctx)

		return err
	}).Hourly()
}
