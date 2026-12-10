package code_test

import (
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

const (
	site     = "blog"
	registry = "registry.example.com/sites"
	sha      = "1A2B3C4D5E6F708192a3b4c5d6e7f80912345678"
	tag      = "1a2b3c4d"
)

func TestTag(t *testing.T) {
	t.Parallel()

	got, err := code.Tag(sha, code.DefaultTagLength)
	testutil.NoError(t, err)
	testutil.Equal(t, "short sha", got, tag)

	got, err = code.Tag(sha, 12)
	testutil.NoError(t, err)
	testutil.Equal(t, "longer", got, "1a2b3c4d5e6f")

	for _, bad := range []struct {
		sha    string
		length int
	}{
		{"1a2b3c", code.DefaultTagLength},        // too short
		{"zzzzzzzzzzzz", 8},                      // not hex
		{sha, 0},                                 // no digits
		{sha, code.MaxTagLength + 1},             // longer than any commit
		{"1a2b-c4d5e6f7", code.DefaultTagLength}, // a dash
	} {
		_, err := code.Tag(bad.sha, bad.length)
		testutil.ErrorIs(t, err, code.ErrBadCommit)
	}
}

func TestProjectPath(t *testing.T) {
	t.Parallel()

	testutil.Equal(t, "path", code.ProjectPath("web/sites", site), "web/sites/blog")
	testutil.Equal(t, "slashes", code.ProjectPath("/web/sites/", site), "web/sites/blog")
}

func TestReleaseReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status     string
		autoFailed bool
		want       code.Reason
	}{
		{"", false, code.NotInstalled},
		{"", true, code.NotInstalled},
		{code.ReleaseDeployed, false, code.NoReason},
		{code.ReleaseFailed, false, code.ReleaseNotDeployed},
		{code.ReleaseFailed, true, code.NoReason},
		{"pending-upgrade", true, code.ReleaseNotDeployed},
		{"pending-install", false, code.ReleaseNotDeployed},
		{"uninstalled", false, code.ReleaseNotDeployed},
	}

	for _, tt := range tests {
		testutil.Equal(t, tt.status, code.ReleaseReason(tt.status, tt.autoFailed), tt.want)
	}
}

// decideCase is one case of Decide: blog in an environment, its build and
// the tag that failed last, and the verdict.
type decideCase struct {
	name    string
	release string
	repo    string
	tag     string
	build   *code.Pipeline
	tried   string
	verdict code.Verdict
	reason  code.Reason
}

func TestDecide(t *testing.T) {
	t.Parallel()

	build := &code.Pipeline{
		ID: 7, SHA: sha, Ref: "main", Status: code.StatusSuccess, WebURL: "", Created: time.Time{}, Updated: time.Time{},
	}
	noTag := &code.Pipeline{
		ID: 8, SHA: "abc", Ref: "main", Status: code.StatusSuccess, WebURL: "", Created: time.Time{}, Updated: time.Time{},
	}
	own := registry + "/" + site
	const old = "old"
	deployed, failed := code.ReleaseDeployed, code.ReleaseFailed

	for _, tt := range []decideCase{
		{"no release", "", own, old, build, "", code.Wait, code.NotInstalled},
		{"a failed release a person left", failed, own, old, build, "", code.Wait, code.ReleaseNotDeployed},
		{"a failed release of an earlier update", failed, own, old, build, "0ld0ld00", code.Deploy, code.NoReason},
		{"no build", deployed, own, old, nil, "", code.Wait, code.NoBuild},
		{"a commit with no tag", deployed, own, old, noTag, "", code.Wait, code.BadCommit},
		{"the same tag", deployed, own, tag, build, "", code.Current, code.NoReason},
		{"a new tag", deployed, own, old, build, "", code.Deploy, code.NoReason},
		{"no image in the site file", deployed, "", "", build, "", code.Deploy, code.NoReason},
		{"the right tag but no repository", deployed, "", tag, build, "", code.Deploy, code.NoReason},
		{"another image", deployed, "docker.io/library/wordpress", "7", build, "", code.Wait, code.OtherImage},
		{"the build that failed", failed, own, old, build, tag, code.Wait, code.Tried},
	} {
		d := code.Decide(code.Input{
			Site:     code.Site{Name: site, Release: tt.release, Repository: tt.repo, Tag: tt.tag},
			Registry: registry, Build: tt.build, TagLength: code.DefaultTagLength, Tried: tt.tried,
		})

		testutil.Equal(t, tt.name+": verdict", d.Verdict, tt.verdict)
		testutil.Equal(t, tt.name+": reason", d.Reason, tt.reason)

		if d.Verdict == code.Deploy {
			testutil.Equal(t, tt.name+": repository", d.Repository, own)
			testutil.Equal(t, tt.name+": tag", d.Tag, tag)
		}
	}
}
