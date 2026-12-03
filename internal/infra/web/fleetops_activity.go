package web

import (
	"context"

	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Activity reads the fleet's newest commits that filter and visible keep,
// from the clone's history, with the layout of the fleet as it is now.
func (o FleetOps) Activity(
	ctx context.Context, filter activity.Filter, visible func(activity.Touch) bool, limit int,
) ([]activity.Commit, error) {
	f, err := o.load()
	if err != nil {
		return nil, err
	}

	return ops.Activity(ctx, f, ops.ActivityOptions{Filter: filter, Visible: visible, Limit: limit, Log: o.Commits})
}
