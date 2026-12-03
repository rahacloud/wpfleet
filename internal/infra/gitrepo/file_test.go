package gitrepo_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

func TestFileAt(t *testing.T) {
	t.Parallel()

	url := remote(t, site(tagOne))
	r := open(t, url)

	first := r.Head()

	second, err := r.Commit(t.Context(), "Promote blog to two\n\nWith a body.", person, setTag("two"))
	testutil.NoError(t, err)

	// The file as each commit holds it, by full and by short hash.
	v, err := r.FileAt(t.Context(), first, blogFile)
	testutil.NoError(t, err)
	testutil.Equal(t, "first content", string(v.Content), tagOne)
	testutil.Equal(t, "first commit", v.Commit.SHA, first)
	testutil.Equal(t, "first subject", v.Commit.Subject, "Start the fleet")

	v, err = r.FileAt(t.Context(), second[:8], filepath.Join(r.Dir(), blogFile))
	testutil.NoError(t, err)
	testutil.Equal(t, "second content", string(v.Content), "image:\n  tag: two\n")
	testutil.Equal(t, "second commit", v.Commit.SHA, second)
	testutil.Equal(t, "second subject", v.Commit.Subject, "Promote blog to two")
	testutil.Equal(t, "second author", v.Commit.Email, person.Email)

	// A revision relative to the head resolves too.
	v, err = r.FileAt(t.Context(), "HEAD~1", blogFile)
	testutil.NoError(t, err)
	testutil.Equal(t, "HEAD~1", v.Commit.SHA, first)

	_, err = r.FileAt(t.Context(), first, "environments/production/blog.yaml")
	testutil.ErrorIs(t, err, gitrepo.ErrNoFile)

	_, err = r.FileAt(t.Context(), "0123456789abcdef0123456789abcdef01234567", blogFile)
	testutil.ErrorIs(t, err, gitrepo.ErrUnknownCommit)

	_, err = r.FileAt(t.Context(), first, "../x")
	testutil.ErrorIs(t, err, gitrepo.ErrOutsideClone)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = r.FileAt(ctx, first, blogFile)
	testutil.ErrorIs(t, err, context.Canceled)
}
