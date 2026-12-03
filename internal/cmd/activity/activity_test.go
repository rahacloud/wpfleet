package activity_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/activity"
	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// fixture makes a fleet repository with a commit of the whole fleet, one of
// blog's staging file, one of shop's development file and one of staging's
// shared values, and returns its directory and the commits, oldest first.
func fixture(t *testing.T) (string, []string) {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", `environments:
  - name: development
    namespace: wp-development
  - name: staging
    namespace: wp-staging
`)

	repo, err := git.PlainInit(dir, false)
	testutil.NoError(t, err)

	start := commit(t, repo, "Start the fleet", 0)

	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", "site: blog\n")
	blog := commit(t, repo, "Add blog to staging", 1)

	testutil.WriteFile(t, dir, "environments/development/shop.yaml", "site: shop\n")
	shop := commit(t, repo, "Add shop to development", 2)

	testutil.WriteFile(t, dir, "environments/staging/_shared.yaml", "replicas: 1\n")
	shared := commit(t, repo, "Share staging's replicas", 3)

	return dir, []string{start, blog, shop, shared}
}

// commit stages every file and commits it as Sara, minutes after the first.
func commit(t *testing.T, repo *git.Repository, msg string, minutes int) string {
	t.Helper()

	wt, err := repo.Worktree()
	testutil.NoError(t, err)

	//nolint:exhaustruct_v5 // all files, nothing else
	testutil.NoError(t, wt.AddWithOptions(&git.AddOptions{All: true}))

	when := time.Date(2026, 12, 1, 9, minutes, 0, 0, time.UTC)

	//nolint:exhaustruct_v5 // an author is all a test commit needs
	hash, err := wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{Name: "Sara Editor", Email: "sara@example.com", When: when},
	})
	testutil.NoError(t, err)

	return hash.String()
}

// run runs wpfleet activity and returns stdout and the error.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var stdout bytes.Buffer

	//nolint:exhaustruct_v5 // a test root needs only these
	root := &cli.Command{
		Name:           "wpfleet",
		Flags:          cmdutil.GlobalFlags(),
		Writer:         &stdout,
		ErrWriter:      &bytes.Buffer{},
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Commands:       []*cli.Command{activity.Command()},
	}

	err := root.Run(t.Context(), append([]string{"wpfleet"}, args...))

	return stdout.String(), err
}

func TestActivity(t *testing.T) {
	t.Parallel()

	dir, commits := fixture(t)

	out, err := run(t, "-f", dir, "activity")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", out,
		"TIME", "AUTHOR", "COMMIT", "TOUCHED", "SUBJECT",
		"2026-12-01 09:03:00", "Sara Editor", commits[3][:8], "staging/*", "Share staging's replicas",
		"development/shop", "staging/blog", "fleet", "Start the fleet")

	out, err = run(t, "-f", dir, "-e", "staging", "activity")
	testutil.NoError(t, err)
	testutil.Contains(t, "env", out, "staging/blog", "staging/*")
	testutil.NotContains(t, "env leaves development out", out, "Add shop to development")
	testutil.NotContains(t, "env leaves the fleet out", out, "Start the fleet")

	out, err = run(t, "-f", dir, "activity", "--site", "blog", "--limit", "1")
	testutil.NoError(t, err)
	testutil.Contains(t, "limit", out, "Share staging's replicas")
	testutil.NotContains(t, "limit leaves the older out", out, "Add blog to staging")

	out, err = run(t, "-f", dir, "-o", "json", "activity", "--site", "shop")
	testutil.NoError(t, err)
	testutil.Contains(t, "json", out, `"sha": "`+commits[2]+`"`, `"env": "development"`, `"site": "shop"`,
		`"email": "sara@example.com"`)
}

func TestActivityRefusals(t *testing.T) {
	t.Parallel()

	dir, _ := fixture(t)

	_, err := run(t, "-f", dir, "-e", "production", "activity")
	testutil.ErrorIs(t, err, fleet.ErrUnknownEnvironment)

	_, err = run(t, "-f", dir, "activity", "--site", "Not_A_Site")
	testutil.ErrorIs(t, err, fleet.ErrInvalidSiteName)

	// urfave/cli quotes a validator's error without wrapping it.
	_, err = run(t, "-f", dir, "activity", "--limit", "0")
	testutil.Error(t, err, "a limit of 0")
	testutil.Contains(t, "limit", err.Error(), activity.ErrBadLimit.Error())

	outside := t.TempDir()
	testutil.WriteFile(t, outside, "wpfleet.yaml", "environments:\n  - name: staging\n    namespace: wp-staging\n")

	_, err = run(t, "-f", outside, "activity")
	testutil.ErrorIs(t, err, ops.ErrNoRepository)
}
