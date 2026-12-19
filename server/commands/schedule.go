package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/atproto"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Call("prune-stale-data", atproto.Prune).Hourly()
}
