package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDeletedRecordsTable(ctx context.Context) error {
	return schema.Create(ctx, "deleted_records", func(table *schema.Blueprint) {
		table.ID()
		table.String("did")
		table.String("collection")
		table.String("rkey")
		table.Timestamp("deleted_at").Index()

		table.Unique("did", "collection", "rkey")
	})
}
