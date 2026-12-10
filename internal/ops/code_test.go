package ops_test

import (
	"context"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/infra/config"
	"github.com/rahacloud/wpfleet/internal/infra/gitlab"
	"github.com/rahacloud/wpfleet/internal/infra/helm"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// codeFleet is a fleet whose sites' code is on a GitLab, with blog in
// development.
const codeFleet = `registry: registry.example.com/sites
environments:
  - {name: development, namespace: wp-development, kubeconfig: kubeconfig}
code:
  gitlab: {url: https://git.example.com, group: web/sites}
  deploy: development
`

// fakeCodeHost has the project web/sites/blog with one successful pipeline
// and a newer failed one.
type fakeCodeHost struct {
	noPipelines bool
}

func (h fakeCodeHost) Project(_ context.Context, path string) (code.Project, error) {
	if path != "web/sites/blog" {
		return code.Project{}, gitlab.ErrNotFound
	}

	return code.Project{ID: 42, Path: path, DefaultBranch: "main", WebURL: "https://git.example.com/" + path}, nil
}

func (h fakeCodeHost) LatestPipeline(_ context.Context, id int64, ref, status string) (code.Pipeline, error) {
	if id != 42 || ref != "main" || h.noPipelines {
		return code.Pipeline{}, gitlab.ErrNoPipeline
	}

	//nolint:exhaustruct_v5 // times do not count here
	if status == code.StatusSuccess {
		return code.Pipeline{ID: 7, SHA: "1a2b3c4d5e6f", Ref: ref, Status: code.StatusSuccess}, nil
	}

	//nolint:exhaustruct_v5 // times do not count here
	return code.Pipeline{ID: 8, SHA: "99999999aaaa", Ref: ref, Status: "failed"}, nil
}

// statusReleases answers one status for every site, or no release.
type statusReleases struct {
	status string
}

func (r statusReleases) Status(site, namespace string) (helm.Release, error) {
	if r.status == "" {
		return helm.Release{}, helm.ErrReleaseNotFound
	}

	//nolint:exhaustruct_v5 // the status is what counts
	return helm.Release{Name: site, Namespace: namespace, Status: r.status}, nil
}

func loadCodeFleet(t *testing.T, siteFile string) *ops.Fleet {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", codeFleet)
	testutil.WriteFile(t, dir, "kubeconfig", `apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://k8s.example.com:6443"}}]
users: [{name: u, user: {token: not-a-real-token}}]
contexts: [{name: c, context: {cluster: c, user: u}}]
current-context: c
`)
	testutil.WriteFile(t, dir, "environments/development/blog.yaml", siteFile)

	f, err := ops.LoadFleet(dir)
	testutil.NoError(t, err)

	return f
}

func TestReadSiteCode(t *testing.T) {
	t.Parallel()

	f := loadCodeFleet(t, "site: blog\n")

	sc, err := ops.ReadSiteCode(context.Background(), f, "blog", fakeCodeHost{noPipelines: false})
	testutil.NoError(t, err)
	testutil.Equal(t, "project", sc.Project, "web/sites/blog")
	testutil.Equal(t, "url", sc.URL, "https://git.example.com/web/sites/blog")
	testutil.Equal(t, "branch", sc.DefaultBranch, "main")
	testutil.Equal(t, "build", sc.Build.ID, int64(7))
	testutil.Equal(t, "last", sc.Last.Status, "failed")
	testutil.Equal(t, "image", sc.Image, "registry.example.com/sites/blog:1a2b3c4d")
	testutil.Equal(t, "deploy", sc.Deploy, "development")

	sc, err = ops.ReadSiteCode(context.Background(), f, "blog", fakeCodeHost{noPipelines: true})
	testutil.NoError(t, err)
	testutil.True(t, "no build", sc.Build == nil && sc.Last == nil && sc.Image == "")

	_, err = ops.ReadSiteCode(context.Background(), f, "shop", fakeCodeHost{noPipelines: false})
	testutil.ErrorIs(t, err, gitlab.ErrNotFound)
}

func TestCodeSite(t *testing.T) {
	t.Parallel()

	f := loadCodeFleet(t, "site: blog\nimage:\n  repository: registry.example.com/sites/blog\n  tag: old\n")

	env, err := f.Open("development")
	testutil.NoError(t, err)

	site, err := env.Site("blog")
	testutil.NoError(t, err)

	s, err := ops.CodeSite(env, site, statusReleases{status: deployed})
	testutil.NoError(t, err)
	testutil.Equal(t, "site", s, code.Site{
		Name: historySite, Release: deployed, Repository: "registry.example.com/sites/blog", Tag: "old",
	})

	s, err = ops.CodeSite(env, site, statusReleases{status: ""})
	testutil.NoError(t, err)
	testutil.Equal(t, "no release", s.Release, "")
}

func TestPlanSiteImage(t *testing.T) {
	t.Parallel()

	f := loadCodeFleet(t, "site: blog\n# the image the pipeline built\nimage:\n  tag: old # set by hand\n")

	edit, err := ops.PlanSiteImage(f, "development", "blog", "registry.example.com/sites/blog", "1a2b3c4d")
	testutil.NoError(t, err)
	testutil.NoError(t, edit.Write())

	got := testutil.ReadFile(t, edit.Path)
	testutil.Contains(t, "file", got, "# the image the pipeline built", "tag: 1a2b3c4d # set by hand",
		"repository: registry.example.com/sites/blog")

	_, err = ops.PlanSiteImage(f, "development", "shop", "r", "t")
	testutil.Error(t, err, "an unknown site")
}

func TestCodeHosts(t *testing.T) {
	t.Parallel()

	section := config.DefaultCode()

	var hosts ops.CodeHosts

	hosts.Getenv = func(string) string { return "" }

	_, err := hosts.For(section)
	testutil.ErrorIs(t, err, ops.ErrNoCode)

	section.GitLab = config.GitLab{URL: "https://git.example.com", Group: "web/sites"}

	_, err = hosts.For(section)
	testutil.ErrorIs(t, err, ops.ErrNoCodeToken)

	hosts.Getenv = func(string) string { return "glpat-test" }

	first, err := hosts.For(section)
	testutil.NoError(t, err)

	again, err := hosts.For(section)
	testutil.NoError(t, err)
	testutil.True(t, "the same host is kept, with its cache", first == again)

	section.GitLab.URL = "https://git2.example.com"

	other, err := hosts.For(section)
	testutil.NoError(t, err)
	testutil.True(t, "another instance gets another host", other != first)
}
