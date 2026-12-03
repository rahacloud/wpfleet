package rollback_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/cmd/rollback"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// blogFile is blog's production file, relative to the fleet.
const blogFile = "environments/production/blog.yaml"

// blogV1 is the file at the commit to go back to.
const blogV1 = `site: blog
image:
  repository: registry.example.com/sites/blog
  tag: v1
database:
  password: firstpassword00
`

// blogV2 is the file now.
const blogV2 = `site: blog
image:
  repository: registry.example.com/sites/blog
  tag: v2
database:
  password: secondpassword1
`

// fixture makes a fleet repository with two commits of blog's file and
// returns its directory and the first commit. The environment names a
// kubeconfig that does not exist: a rollback only touches files, so it must
// not need a cluster.
func fixture(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", `environments:
  - name: production
    namespace: wp-production
    kubeconfig: no-such-kubeconfig
`)

	repo, err := git.PlainInit(dir, false)
	testutil.NoError(t, err)

	testutil.WriteFile(t, dir, blogFile, blogV1)
	first := commit(t, repo, "Launch blog")

	testutil.WriteFile(t, dir, blogFile, blogV2)
	commit(t, repo, "Publish blog v2")

	return dir, first
}

// commit stages every file and commits it.
func commit(t *testing.T, repo *git.Repository, msg string) string {
	t.Helper()

	wt, err := repo.Worktree()
	testutil.NoError(t, err)

	//nolint:exhaustruct_v5 // all files, nothing else
	testutil.NoError(t, wt.AddWithOptions(&git.AddOptions{All: true}))

	//nolint:exhaustruct_v5 // an author is all a test commit needs
	hash, err := wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com", When: time.Unix(1_800_000_000, 0)},
	})
	testutil.NoError(t, err)

	return hash.String()
}

// run runs wpfleet rollback and returns stdout and the error.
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
		Commands:       []*cli.Command{rollback.Command()},
	}

	err := root.Run(t.Context(), append([]string{"wpfleet"}, args...))

	return stdout.String(), err
}

func TestRollback(t *testing.T) {
	t.Parallel()

	dir, first := fixture(t)
	path := filepath.Join(dir, blogFile)

	// A dry run prints the change and writes nothing.
	out, err := run(t, "-f", dir, "-e", "production", "rollback", "blog", "--to", first[:8], "--dry-run")
	testutil.NoError(t, err)
	testutil.Contains(t, "dry run", out, "-  tag: v2", "+  tag: v1", "would change (dry run)", "Launch blog")
	testutil.Equal(t, "nothing written", testutil.ReadFile(t, path), blogV2)

	out, err = run(t, "-f", dir, "-e", "production", "rollback", "blog", "--to", "HEAD~1")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", out, "written", first[:8])
	testutil.NotContains(t, "no old secret", out, "firstpassword00")
	testutil.NotContains(t, "no new secret", out, "secondpassword1")
	testutil.Equal(t, "the old file with today's password", testutil.ReadFile(t, path),
		"site: blog\nimage:\n  repository: registry.example.com/sites/blog\n  tag: v1\n"+
			"database:\n  password: secondpassword1\n")

	out, err = run(t, "-f", dir, "-e", "production", "-o", "json", "rollback", "blog", "--to", first)
	testutil.NoError(t, err)
	testutil.Contains(t, "json", out, `"changed": false`, `"sha": "`+first+`"`, `"subject": "Launch blog"`)
}

func TestRollbackRefusals(t *testing.T) {
	t.Parallel()

	dir, _ := fixture(t)

	_, err := run(t, "-f", dir, "-e", "production", "rollback", "--to", "HEAD")
	testutil.ErrorIs(t, err, rollback.ErrNoSite)

	_, err = run(t, "-f", dir, "-e", "production", "rollback", "shop", "--to", "HEAD")
	testutil.ErrorIs(t, err, fleet.ErrUnknownSite)

	_, err = run(t, "-f", dir, "-e", "production", "rollback", "blog", "--to", "no-such-revision")
	testutil.ErrorIs(t, err, gitrepo.ErrUnknownCommit)

	_, err = run(t, "-f", dir, "-e", "production", "rollback", "blog")
	testutil.Error(t, err, "a missing --to")

	_, err = run(t, "-f", dir, "rollback", "blog", "--to", "HEAD")
	testutil.ErrorIs(t, err, cmdutil.ErrNoEnv)
}
