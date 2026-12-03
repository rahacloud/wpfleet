package web

import (
	"context"

	"github.com/rahacloud/wpfleet/internal/ops"
)

// Health reads how a site is doing, with the environment's own cluster and
// metrics API.
func (o FleetOps) Health(ctx context.Context, env, site string) (ops.Health, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return ops.Health{}, err
	}

	return ops.SiteHealth(ctx, e, s, ops.HealthOptions{Cluster: nil, Metrics: nil})
}

// Restart replaces a site's pods and waits, up to ops.DefaultRestartTimeout,
// until the new ones are ready.
func (o FleetOps) Restart(ctx context.Context, env, site string, progress ops.Progress) (ops.RestartResult, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return ops.RestartResult{}, err
	}

	return ops.Restart(ctx, e, s, ops.RestartOptions{Cluster: nil, Timeout: 0, Poll: 0, Now: nil}, progress)
}
