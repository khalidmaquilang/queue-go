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
	{Name: "2026_12_20_000000_create_queue_go_snapshots_table", Run: createSnapshotsTable},
	{Name: "2026_12_21_000000_index_queue_go_jobs_batch", Run: indexBatch},
	{Name: "2026_12_22_000000_add_tags_to_queue_go_jobs", Run: addTags},
	{Name: "2026_12_23_000000_create_queue_go_supervisor_tables", Run: createSupervisorTables},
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

func createSnapshotsTable(ctx context.Context) error {
	err := schema.Create(ctx, "queue_go_snapshots", func(table *schema.Blueprint) {
		table.Timestamp("bucket")
		table.String("kind")
		table.String("name")
		table.Integer("throughput").Default(0)
		table.BigInteger("runtime_ms").Nullable()

		table.Unique("bucket", "kind", "name")
		table.Index("kind", "name", "bucket")
	})
	if err != nil {
		return err
	}

	// The dashboard asks for each queue's longest wait on every poll: these
	// answer it from the index alone. The first one also serves everything the
	// index it replaces did.
	return schema.Alter(ctx, "queue_go_jobs", func(table *schema.Blueprint) {
		table.Index("status", "connection", "queue", "updated_at")
		table.Index("status", "available_at")
		table.DropIndex("queue_go_jobs_status_connection_queue_index")
	})
}

// indexBatch serves the Batches screen: grouping jobs by batch and listing one
// batch's jobs, newest first.
func indexBatch(ctx context.Context) error {
	return schema.Alter(ctx, "queue_go_jobs", func(table *schema.Blueprint) {
		table.Index("batch_id", "dispatched_at")
	})
}

// addTags holds each job's tags, every one wrapped in newlines so a tag can be
// found with a plain substring match.
func addTags(ctx context.Context) error {
	return schema.Alter(ctx, "queue_go_jobs", func(table *schema.Blueprint) {
		table.Text("tags").Default("")
	})
}

// createSupervisorTables holds the signals that pause and stop the workers, and
// what each worker process reports about its supervisors.
func createSupervisorTables(ctx context.Context) error {
	err := schema.Create(ctx, "queue_go_signals", func(table *schema.Blueprint) {
		table.String("name").Primary()
		table.Timestamp("at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "queue_go_supervisors", func(table *schema.Blueprint) {
		table.String("process")
		table.String("name")
		table.String("connection")
		table.String("balance")
		table.Integer("max_jobs")
		table.Text("queues")
		table.Boolean("paused")
		table.Timestamp("started_at")
		table.Timestamp("beat_at")

		table.Primary("process", "name")
		table.Index("beat_at")
	})
}
