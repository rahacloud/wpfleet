package web_test

import (
	"context"
	"time"

	"github.com/rahacloud/wpfleet/internal/ops"
)

// Commits the rollback tests go back to.
const (
	oldCommit   = "fedcba9876543210fedcba9876543210fedcba98"
	newCommit   = "0123456789abcdef0123456789abcdef01234567"
	editorEmail = "editor@example.com"
	planDigest  = "digest-of-the-plan"
	movedDigest = "digest-of-another-plan"
)

// fakeRollback is what the fake operations answer for a rollback.
type fakeRollback struct {
	// plan is what PlanRollback returns.
	plan ops.Rollback
	// planErr fails PlanRollback.
	planErr error
	// applied is what Rollback applies in the clone; nil applies plan.
	applied *ops.Rollback
}

// newFakeRollback plans a change of blog's staging file back to oldCommit.
func newFakeRollback() fakeRollback {
	return fakeRollback{
		plan: ops.Rollback{
			Site: siteBlog, Env: envStaging,
			To: ops.RollbackCommit{
				SHA: oldCommit, Author: editorName, When: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
				Subject: "Use the old theme",
			},
			File: stagingBlogFile, Changed: true,
			Diff:   "--- " + stagingBlogFile + " (now)\n+++ " + stagingBlogFile + " (at fedcba98)\n-theme: new\n+theme: old\n",
			Digest: planDigest,
		},
		planErr: nil,
		applied: nil,
	}
}

func (o *fakeOps) PlanRollback(_ context.Context, env, site, rev string) (ops.Rollback, error) {
	o.record("PlanRollback", env, site, rev)

	o.mu.Lock()
	defer o.mu.Unlock()

	return o.rollback.plan, o.rollback.planErr
}

// Rollback applies the plan, or applied when the test moved the branch
// under the rollback.
func (o *fakeOps) Rollback(_ context.Context, dir, env, site, rev string) (ops.Rollback, []string, error) {
	o.record("Rollback", env, site, rev, dir)

	o.mu.Lock()
	defer o.mu.Unlock()

	r := o.rollback.plan
	if o.rollback.applied != nil {
		r = *o.rollback.applied
	}

	if !r.Changed {
		return r, nil, nil
	}

	return r, []string{r.File}, nil
}
