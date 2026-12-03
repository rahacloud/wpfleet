package web_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/rahacloud/wpfleet/internal/testutil"
)

// commitFleet commits every file of the repository and returns the
// commit's hash.
func commitFleet(t *testing.T, repo *git.Repository, subject string) string {
	t.Helper()

	wt, err := repo.Worktree()
	testutil.NoError(t, err)

	//nolint:exhaustruct_v5 // all files, nothing else
	testutil.NoError(t, wt.AddWithOptions(&git.AddOptions{All: true}))

	//nolint:exhaustruct_v5 // an author is all a test commit needs
	hash, err := wt.Commit(subject, &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com", When: time.Unix(1_800_000_000, 0)},
	})
	testutil.NoError(t, err)

	return hash.String()
}

func TestFleetOpsRollsBackInTheGivenDirectory(t *testing.T) {
	t.Parallel()

	dir := fleetDir(t)

	repo, err := git.PlainInit(dir, false)
	testutil.NoError(t, err)

	testutil.WriteFile(t, dir, stagingBlogFile, "site: blog\nimage:\n  repository: r.example.com/blog\n  tag: v1\n"+
		"database:\n  password: oldpassword0000\n")
	first := commitFleet(t, repo, "Launch blog")

	testutil.WriteFile(t, dir, stagingBlogFile, "site: blog\nimage:\n  repository: r.example.com/blog\n  tag: v2\n"+
		"database:\n  password: newpassword1111\n")
	commitFleet(t, repo, "Upgrade blog")

	o := fleetOps(dir)

	plan, err := o.PlanRollback(t.Context(), envStaging, siteBlog, first)
	testutil.NoError(t, err)
	testutil.True(t, "changed", plan.Changed)
	testutil.Equal(t, "subject", plan.To.Subject, "Launch blog")
	testutil.Contains(t, "diff", plan.Diff, "-  tag: v2", "+  tag: v1", "password: (secret)")
	testutil.NotContains(t, "no old secret in the diff", plan.Diff, "oldpassword0000")
	testutil.NotContains(t, "no new secret in the diff", plan.Diff, "newpassword1111")

	applied, files, err := o.Rollback(t.Context(), dir, envStaging, siteBlog, first)
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "files", files, []string{stagingBlogFile})
	testutil.Equal(t, "the planned rollback", applied.Digest, plan.Digest)
	testutil.Equal(t, "the old file with today's password", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)),
		"site: blog\nimage:\n  repository: r.example.com/blog\n  tag: v1\ndatabase:\n  password: newpassword1111\n")

	again, files, err := o.Rollback(t.Context(), dir, envStaging, siteBlog, first)
	testutil.NoError(t, err)
	testutil.True(t, "nothing left to change", !again.Changed)
	testutil.Equal(t, "no files", len(files), 0)
}
