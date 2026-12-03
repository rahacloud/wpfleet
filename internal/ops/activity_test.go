package ops_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"

	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// activitySite is the site the activity tests change.
const activitySite = "shop"

// everything is Activity's options without a filter, up to limit commits.
func everything(limit int) ops.ActivityOptions {
	return ops.ActivityOptions{Filter: activity.Filter{Env: "", Site: ""}, Visible: nil, Limit: limit, Log: nil}
}

// logEntry is a commit of the fake log.
func logEntry(sha, subject string) gitrepo.LogEntry {
	return gitrepo.LogEntry{SHA: sha, Author: "", Email: "", When: time.Time{}, Subject: subject}
}

// activityFleet makes a fleet in a subdirectory of a Git repository with a
// commit of every kind: the fleet's start, a commit outside the fleet, one
// of shop's file and one of the shared values. It returns the fleet and the
// commits, oldest first.
func activityFleet(t *testing.T) (*ops.Fleet, []string) {
	t.Helper()

	root := t.TempDir()
	dir := filepath.Join(root, "fleet")
	env := openStaging(t, dir)

	repo, err := git.PlainInit(root, false)
	testutil.NoError(t, err)

	start := commitAll(t, repo)

	testutil.WriteFile(t, root, "README.md", "not the fleet\n")
	outside := commitAll(t, repo)

	testutil.WriteFile(t, dir, "environments/staging/shop.yaml", "site: shop\nphp:\n  memoryLimit: 512M\n")
	shop := commitAll(t, repo)

	testutil.WriteFile(t, dir, "environments/staging/_shared.yaml", "replicas: 1\n")
	shared := commitAll(t, repo)

	return env.Fleet, []string{start, outside, shop, shared}
}

func TestActivity(t *testing.T) {
	t.Parallel()

	f, commits := activityFleet(t)
	shopStaging := activity.Touch{Env: stagingEnv, Site: activitySite}
	sharedStaging := activity.Touch{Env: stagingEnv, Site: ""}

	got, err := ops.Activity(t.Context(), f, everything(10))
	testutil.NoError(t, err)
	testutil.Equal(t, "commits under the fleet", len(got), 3)
	testutil.Equal(t, "newest first", got[0].SHA, commits[3])
	testutil.DeepEqual(t, "shared", got[0].Touches, []activity.Touch{sharedStaging})
	testutil.DeepEqual(t, "shop", got[1].Touches, []activity.Touch{shopStaging})
	testutil.Equal(t, "the commit outside the fleet is left out", got[2].SHA, commits[0])
	testutil.DeepEqual(t, "the start", got[2].Touches, []activity.Touch{
		{Env: stagingEnv, Site: historySite}, shopStaging, {Env: "", Site: ""},
	})
	testutil.Equal(t, "author", got[0].Email, "test@example.com")

	got, err = ops.Activity(t.Context(), f, ops.ActivityOptions{
		Filter: activity.Filter{Env: "", Site: historySite}, Visible: nil, Limit: 1, Log: nil,
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "limit", len(got), 1)
	testutil.DeepEqual(t, "a site keeps its shared values", got[0].Touches, []activity.Touch{sharedStaging})

	hideShared := func(t activity.Touch) bool { return !t.Shared() }
	got, err = ops.Activity(t.Context(), f, ops.ActivityOptions{
		Filter: activity.Filter{Env: "", Site: activitySite}, Visible: hideShared, Limit: 10, Log: nil,
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "visible", len(got), 2)
	testutil.Equal(t, "shop's own commit", got[0].SHA, commits[2])

	got, err = ops.Activity(t.Context(), f, everything(0))
	testutil.NoError(t, err)
	testutil.Equal(t, "no limit", len(got), 0)
}

// fakeLog is a CommitLog of fixed commits.
type fakeLog []gitrepo.Commit

func (l fakeLog) WalkCommits(_ context.Context, maxCommits int, visit func(gitrepo.Commit) bool) error {
	for i, c := range l {
		if i >= maxCommits || !visit(c) {
			break
		}
	}

	return nil
}

func TestActivityFromALog(t *testing.T) {
	t.Parallel()

	f, _ := activityFleet(t)
	log := fakeLog{
		{LogEntry: logEntry("c2", "Publish blog"), Paths: []string{"environments/staging/blog.yaml"}},
		{LogEntry: logEntry("c1", "Brand"), Paths: []string{"brand/logo.svg"}},
	}

	// The log's paths are the fleet's own: no prefix is cut.
	got, err := ops.Activity(t.Context(), f, ops.ActivityOptions{
		Filter: activity.Filter{Env: "", Site: ""}, Visible: nil, Limit: 10, Log: log,
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "commits", len(got), 2)
	testutil.DeepEqual(t, "site", got[0].Touches, []activity.Touch{{Env: stagingEnv, Site: historySite}})
	testutil.True(t, "fleet", got[1].Touches[0].Fleet())
}

func TestActivityOutsideGit(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())

	_, err := ops.Activity(t.Context(), env.Fleet, everything(10))
	testutil.ErrorIs(t, err, ops.ErrNoRepository)
}

func TestActivityWithoutCommits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	env := openStaging(t, dir)

	_, err := git.PlainInit(dir, false)
	testutil.NoError(t, err)

	got, err := ops.Activity(t.Context(), env.Fleet, everything(10))
	testutil.NoError(t, err)
	testutil.Equal(t, "no commits", len(got), 0)
}
