package ops_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// blogBefore is blog's staging file at the commit a rollback goes back to.
const blogBefore = `site: blog
# Pinned for the launch.
image:
  repository: registry.example.com/sites/blog
  tag: "v1"
database:
  password: oldpassword0000
salts:
  authKey: old-auth-key
`

// blogNow is the same file now: a newer image, other secrets.
const blogNow = `site: blog
image:
  repository: registry.example.com/sites/blog
  tag: "v2"
database:
  password: newpassword1111
salts:
  authKey: new-auth-key
php:
  memoryLimit: 512M
`

// rollbackFleet makes a fleet in a subdirectory of a Git repository with
// two commits of blog's staging file, and returns the environment and the
// first commit.
func rollbackFleet(t *testing.T) (*ops.Env, string) {
	t.Helper()

	root := t.TempDir()
	dir := filepath.Join(root, "fleet")
	env := openStaging(t, dir)

	repo, err := git.PlainInit(root, false)
	testutil.NoError(t, err)

	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", blogBefore)
	first := commitAll(t, repo)

	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", blogNow)
	commitAll(t, repo)

	return env, first
}

func TestRollback(t *testing.T) {
	t.Parallel()

	env, first := rollbackFleet(t)
	blog, err := env.Site("blog")
	testutil.NoError(t, err)

	opts := ops.RollbackOptions{Revisions: nil}

	r, err := ops.PlanRollback(t.Context(), env.Fleet, env.Env, blog, first[:10], opts)
	testutil.NoError(t, err)
	testutil.True(t, "changed", r.Changed)
	testutil.Equal(t, "commit", r.To.SHA, first)
	testutil.Equal(t, "subject", r.To.Subject, "test")
	testutil.Equal(t, "file", r.File, "environments/staging/blog.yaml")
	testutil.Contains(t, "diff", r.Diff, `-  tag: "v2"`, `+  tag: "v1"`, "+# Pinned for the launch.",
		"-  memoryLimit: 512M", "password: (secret)")

	for _, secret := range []string{"oldpassword0000", "newpassword1111", "old-auth-key", "new-auth-key"} {
		testutil.NotContains(t, "no secret in the diff", r.Diff, secret)
	}

	again, err := ops.PlanRollback(t.Context(), env.Fleet, env.Env, blog, first, opts)
	testutil.NoError(t, err)
	testutil.Equal(t, "same digest for the same plan", again.Digest, r.Digest)

	testutil.NoError(t, ops.ApplyRollback(t.Context(), r))

	want := strings.NewReplacer("oldpassword0000", "newpassword1111", "old-auth-key", "new-auth-key").Replace(blogBefore)
	testutil.Equal(t, "the old file with today's secrets", testutil.ReadFile(t, blog.File()), want)

	// Once rolled back there is nothing left to change, and the digest of
	// the old plan no longer matches.
	done, err := ops.PlanRollback(t.Context(), env.Fleet, env.Env, blog, first, opts)
	testutil.NoError(t, err)
	testutil.True(t, "nothing to roll back", !done.Changed)
	testutil.Equal(t, "no diff", done.Diff, "")
	testutil.True(t, "another digest", done.Digest != r.Digest)
	testutil.NoError(t, ops.ApplyRollback(t.Context(), done))
}

func TestRollbackRefusals(t *testing.T) {
	t.Parallel()

	env, first := rollbackFleet(t)
	blog, err := env.Site("blog")
	testutil.NoError(t, err)

	shop, err := env.Site("shop")
	testutil.NoError(t, err)

	// news is a site whose file was never committed.
	newsFile := testutil.WriteFile(t, filepath.Dir(blog.File()), "news.yaml", "site: news\n")
	news := fleet.Site{Name: "news", Env: env.Env, ValuesFiles: []string{newsFile}}

	opts := ops.RollbackOptions{Revisions: nil}

	// A file that changed after the plan is left alone.
	r, err := ops.PlanRollback(t.Context(), env.Fleet, env.Env, blog, first, opts)
	testutil.NoError(t, err)
	testutil.WriteFile(t, filepath.Dir(blog.File()), "blog.yaml", blogNow+"# edited\n")
	testutil.ErrorIs(t, ops.ApplyRollback(t.Context(), r), values.ErrChangedOnDisk)

	_, err = ops.PlanRollback(t.Context(), env.Fleet, env.Env, blog, "0123456789abcdef0123456789abcdef01234567", opts)
	testutil.ErrorIs(t, err, gitrepo.ErrUnknownCommit)

	_, err = ops.PlanRollback(t.Context(), env.Fleet, env.Env, news, first, opts)
	testutil.ErrorIs(t, err, gitrepo.ErrNoFile)

	// A version without the database settings gets today's added.
	testutil.WriteFile(t, filepath.Dir(blog.File()), "shop.yaml",
		"site: shop\ndatabase:\n  host: mariadb-shop\n  password: p\n")

	r, err = ops.PlanRollback(t.Context(), env.Fleet, env.Env, shop, first, ops.RollbackOptions{
		Revisions: fixedFile("site: shop\nreplicas: 1\n"),
	})
	testutil.NoError(t, err)
	testutil.Contains(t, "diff", r.Diff, "+replicas: 1", "  host: mariadb-shop", "  password: (secret)")
	testutil.NotContains(t, "the host stays", r.Diff, "-  host: mariadb-shop")

	// A version that names another database server goes back to today's.
	r, err = ops.PlanRollback(t.Context(), env.Fleet, env.Env, shop, first, ops.RollbackOptions{
		Revisions: fixedFile("site: shop\ndatabase:\n  host: mariadb\n  password: old\n"),
	})
	testutil.NoError(t, err)
	testutil.True(t, "nothing to go back to", !r.Changed)

	// A version that sets a database value the current file leaves to the
	// shared settings cannot keep today's without deleting a key.
	_, err = ops.PlanRollback(t.Context(), env.Fleet, env.Env, shop, first, ops.RollbackOptions{
		Revisions: fixedFile("site: shop\ndatabase:\n  host: mariadb\n  user: shop\n  password: old\n"),
	})
	testutil.ErrorIs(t, err, values.ErrKeptValueMismatch)

	// Outside a repository there is no earlier version.
	plain := openStaging(t, t.TempDir())
	plainBlog, err := plain.Site("blog")
	testutil.NoError(t, err)

	_, err = ops.PlanRollback(t.Context(), plain.Fleet, plain.Env, plainBlog, "HEAD", opts)
	testutil.ErrorIs(t, err, ops.ErrNoRepository)
}

// fixedFile is RevisionFiles that holds one content at every commit.
type fixedFile string

func (f fixedFile) FileAt(_ context.Context, rev, _ string) (gitrepo.FileVersion, error) {
	//nolint:exhaustruct_v5 // a commit needs only its hash here
	return gitrepo.FileVersion{Commit: gitrepo.LogEntry{SHA: rev}, Content: []byte(f)}, nil
}
