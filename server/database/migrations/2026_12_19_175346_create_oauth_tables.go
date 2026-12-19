package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createOAuthTables(ctx context.Context) error {
	err := schema.Create(ctx, "oauth_auth_requests", func(table *schema.Blueprint) {
		table.ID()
		table.String("state").Unique()
		table.Text("data")
		table.Timestamp("created_at").Index()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "oauth_sessions", func(table *schema.Blueprint) {
		table.ID()
		table.String("did")
		table.String("session_id")
		table.Text("data")
		table.Timestamps()

		table.Unique("did", "session_id")
		table.Index("updated_at")
	})
}
