// Package migrations holds the tables that queue-go tracks jobs in.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All is every migration the package ships.
var All = []db.Migration{
	{Name: "2026_12_19_000000_create_queue_go_tables", Run: createTables},
}

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "queue_go_jobs", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String("name")
		table.String("connection")
		table.String("queue")
		table.String("status")
		table.LongText("data")
		table.String("batch_id").Default("")
		table.Timestamp("dispatched_at")
		table.Timestamp("available_at").Nullable()
		table.Timestamp("reserved_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Integer("attempts").Default(0)
		table.LongText("error").Default("")
		table.Boolean("backend_failed").Default(false)
		table.Timestamp("updated_at")

		table.Index("status", "updated_at")
		table.Index("status", "dispatched_at")
		table.Index("status", "connection", "queue")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "queue_go_attempts", func(table *schema.Blueprint) {
		table.String("job_id")
		table.Integer("number")
		table.Timestamp("started_at")
		table.BigInteger("duration_ms")
		table.String("outcome")
		table.LongText("error").Default("")

		table.Index("job_id")
	})
}
