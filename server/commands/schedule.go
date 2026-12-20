package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule stays empty: Heft hibernates on Laravel Cloud, and a scheduled task would wake it.
func Schedule(ctx context.Context, s *schedule.Schedule) {}
