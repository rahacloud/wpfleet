package gitrepo_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// walk collects what WalkCommits hands over, stopping after stop commits.
func walk(t *testing.T, r *gitrepo.Repo, maxCommits, stop int) []gitrepo.Commit {
	t.Helper()

	var got []gitrepo.Commit

	err := r.WalkCommits(t.Context(), maxCommits, func(c gitrepo.Commit) bool {
		got = append(got, c)

		return len(got) < stop
	})
	testutil.NoError(t, err)

	return got
}

func TestWalkCommits(t *testing.T) {
	t.Parallel()

	url := remote(t, site(tagOne))
	r := open(t, url)
	first := r.Head()

	second, err := r.Commit(t.Context(), "Promote blog to two\n\nWith a body.", person, setTag("two"))
	testutil.NoError(t, err)

	third, err := r.Commit(t.Context(), "Move blog", person, func(dir string) ([]string, error) {
		from, to := filepath.Join(dir, blogFile), filepath.Join(dir, "environments/staging/news.yaml")

		return []string{from, to}, os.Rename(from, to)
	})
	testutil.NoError(t, err)

	got := walk(t, r, 10, 10)
	testutil.Equal(t, "commits", len(got), 3)
	testutil.Equal(t, "newest first", got[0].SHA, third)
	testutil.DeepEqual(t, "a move changes both paths", got[0].Paths,
		[]string{blogFile, "environments/staging/news.yaml"})
	testutil.Equal(t, "second", got[1].SHA, second)
	testutil.Equal(t, "subject", got[1].Subject, "Promote blog to two")
	testutil.Equal(t, "author", got[1].Email, person.Email)
	testutil.DeepEqual(t, "an edit changes one path", got[1].Paths, []string{blogFile})
	testutil.Equal(t, "root", got[2].SHA, first)
	testutil.DeepEqual(t, "a root commit holds every path", got[2].Paths, []string{blogFile, "wpfleet.yaml"})

	testutil.Equal(t, "max", len(walk(t, r, 2, 10)), 2)
	testutil.Equal(t, "visit stops", len(walk(t, r, 10, 1)), 1)
	testutil.Equal(t, "no max", len(walk(t, r, 0, 10)), 0)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err = r.WalkCommits(ctx, 10, func(gitrepo.Commit) bool { return true })
	testutil.ErrorIs(t, err, context.Canceled)
}

func TestWalkCommitsFromNothing(t *testing.T) {
	t.Parallel()

	err := gitrepo.WalkCommits(t.Context(), nil, plumbing.ZeroHash, 10, func(gitrepo.Commit) bool {
		t.Error("visited a commit of no history")

		return true
	})
	testutil.NoError(t, err)
}
