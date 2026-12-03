package sites_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/rahacloud/wpfleet/internal/cmd/sites"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/testutil"
)


// Names the tests of sites new use again and again.
const (
	newCmd   = "new"
	siteNews = "news"
)

func TestNew(t *testing.T) {
	t.Parallel()

	dir := fleetDir(t)
	cluster := fakeCluster{kubetest.New(staging)}

	code, out, stderr := run(t, cluster, "-f", dir, "-e", envStaging, "-o", "json", groupCmd, newCmd, siteNews,
		"--domain", "news.example.com", "--domain", "www.news.example.com")
	testutil.Equal(t, "exit code", code, 0)
	testutil.Equal(t, "stderr", stderr, "")

	var rows []sites.NewResult

	testutil.NoError(t, json.Unmarshal([]byte(out), &rows))
	testutil.DeepEqual(t, "rows", rows, []sites.NewResult{{
		Site: siteNews, Env: envStaging, File: filepath.Join("environments", "staging", "news.yaml"),
		Domains: []string{"news.example.com", "www.news.example.com"}, Image: "",
	}})

	v, err := values.Load(filepath.Join(dir, "environments", "staging", "news.yaml"))
	testutil.NoError(t, err)
	testutil.Equal(t, "site", v.String("site"), siteNews)
	testutil.NotContains(t, "the password never prints", out, v.String("database.password"))
}

func TestNewWithTag(t *testing.T) {
	t.Parallel()

	dir := fleetDir(t)
	config := filepath.Join(dir, "wpfleet.yaml")
	testutil.WriteFile(t, dir, "wpfleet.yaml", "registry: registry.example.com/sites\n"+testutil.ReadFile(t, config))

	code, out, stderr := run(t, fakeCluster{kubetest.New(staging)}, "-f", dir, "-e", envStaging, "-o", "json",
		groupCmd, newCmd, siteNews, "--tag", "1.10")
	testutil.Equal(t, "exit code", code, 0)
	testutil.Equal(t, "stderr", stderr, "")

	v, err := values.Load(filepath.Join(dir, "environments", "staging", "news.yaml"))
	testutil.NoError(t, err)
	testutil.Equal(t, "tag", v.String("image.tag"), "1.10")
	testutil.Contains(t, "output", out, "registry.example.com/sites/news:1.10")
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no environment", []string{groupCmd, newCmd, siteNews}, "--env"},
		{"no site", []string{"-e", envStaging, groupCmd, newCmd}, "exactly one site"},
		{"an existing site", []string{"-e", envStaging, groupCmd, newCmd, blog}, "already has a site"},
		{"a bad domain", []string{"-e", envStaging, groupCmd, newCmd, siteNews, "--domain", siteNews}, "host name"},
		{"a tag without a registry", []string{"-e", envStaging, groupCmd, newCmd, siteNews, "--tag", "1.0"}, "no registry"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := fleetDir(t)
			blog := filepath.Join(dir, "environments", "staging", "blog.yaml")
			before := testutil.ReadFile(t, blog)

			code, _, stderr := run(t, fakeCluster{kubetest.New(staging)}, append([]string{"-f", dir}, tt.args...)...)
			testutil.Equal(t, "exit code", code, 1)
			testutil.Contains(t, "stderr", stderr, tt.want)
			testutil.Equal(t, "blog untouched", testutil.ReadFile(t, blog), before)
		})
	}
}
