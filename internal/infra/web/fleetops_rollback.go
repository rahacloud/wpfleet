package web

import (
	"context"

	"github.com/rahacloud/wpfleet/internal/ops"
)

// PlanRollback says what putting site's file in env back as the commit rev
// held it changes, reading that commit through Revisions.
func (o FleetOps) PlanRollback(ctx context.Context, env, site, rev string) (ops.Rollback, error) {
	f, err := o.load()
	if err != nil {
		return ops.Rollback{}, err
	}

	e, s, err := f.FindSite(env, site)
	if err != nil {
		return ops.Rollback{}, err
	}

	return ops.PlanRollback(ctx, f, e, s, rev, ops.RollbackOptions{Revisions: o.Revisions})
}

// Rollback puts site's file in env back as the commit rev held it, in the
// fleet at dir, which is the clone that Repo.Commit hands its edit. It reads
// the commit from the repository at dir, since the clone's own reader waits
// for the lock Repo.Commit holds, and returns the rollback it applied and
// the changed file relative to dir.
func (o FleetOps) Rollback(ctx context.Context, dir, env, site, rev string) (ops.Rollback, []string, error) {
	f, err := ops.LoadFleet(dir)
	if err != nil {
		return ops.Rollback{}, nil, err
	}

	e, s, err := f.FindSite(env, site)
	if err != nil {
		return ops.Rollback{}, nil, err
	}

	r, err := ops.PlanRollback(ctx, f, e, s, rev, ops.RollbackOptions{Revisions: nil})
	if err != nil {
		return ops.Rollback{}, nil, err
	}

	err = ops.ApplyRollback(ctx, r)
	if err != nil || !r.Changed {
		return r, nil, err
	}

	file, err := relativeTo(dir, s.File())
	if err != nil {
		return ops.Rollback{}, nil, err
	}

	return r, []string{file}, nil
}
