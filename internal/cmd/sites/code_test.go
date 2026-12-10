package sites_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd"
	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/cmd/sites"
	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// codeSection names where the sites' code lives.
const codeSection = `registry: registry.example.com/sites
code:
  gitlab: {url: https://git.example.com, group: web/sites}
  deploy: staging
`

// rootName is the name of the test's root command.
const rootName = "wpfleet"

// fakeCodeHost has blog's project with one successful build.
type fakeCodeHost struct{}

func (fakeCodeHost) Project(_ context.Context, path string) (code.Project, error) {
	return code.Project{ID: 42, Path: path, DefaultBranch: "main", WebURL: "https://git.example.com/" + path}, nil
}

func (fakeCodeHost) LatestPipeline(_ context.Context, _ int64, ref, _ string) (code.Pipeline, error) {
	return code.Pipeline{
		ID: 1001, SHA: "1a2b3c4d5e6f7081", Ref: ref, Status: code.StatusSuccess,
		WebURL:  "https://git.example.com/web/sites/blog/-/pipelines/1001",
		Created: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Updated: time.Date(2026, 12, 1, 10, 5, 0, 0, time.UTC),
	}, nil
}

// runCode runs sites show on a fleet with a code section, reading the code
// from host, or from the real Git host with no token when host is nil.
func runCode(t *testing.T, host sites.CodeHost, args ...string) (int, string) {
	t.Helper()

	dir := fleetDir(t)
	path := filepath.Join(dir, "wpfleet.yaml")
	content := testutil.ReadFile(t, path)
	testutil.NoError(t, os.WriteFile(path, []byte(codeSection+content), 0o600))

	cluster := fakeCluster{kubetest.New(staging, stagingObjects()...)}

	var codeFor func(*cmdutil.Fleet) (sites.CodeHost, error)
	if host != nil {
		codeFor = func(*cmdutil.Fleet) (sites.CodeHost, error) { return host, nil }
	}

	var stdout, stderr bytes.Buffer

	//nolint:exhaustruct_v5 // a test root needs only these
	root := &cli.Command{
		Name: rootName, Flags: cmdutil.GlobalFlags(), Writer: &stdout, ErrWriter: &stderr,
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Commands: []*cli.Command{sites.CommandWithCode(
			func(*cmdutil.Env) (sites.Cluster, error) { return cluster, nil },
			func(*cmdutil.Env) (sites.Releases, error) { return fakeReleases{}, nil },
			codeFor,
		)},
	}

	code := cmd.Run(t.Context(), root, append([]string{rootName, "-f", dir, "-e", envStaging}, args...))

	return code, stdout.String()
}

func TestShowCode(t *testing.T) {
	t.Parallel()

	code, out := runCode(t, fakeCodeHost{}, groupCmd, showCmd, blog)
	testutil.Equal(t, "exit code", code, 0)
	testutil.Contains(t, "table", out,
		"web/sites/blog, branch main",
		"registry.example.com/sites/blog:1a2b3c4d, 2026-12-01 10:05:00 UTC, "+
			"https://git.example.com/web/sites/blog/-/pipelines/1001",
		"every new build goes to staging",
	)

	code, out = runCode(t, fakeCodeHost{}, "-o", "json", groupCmd, showCmd, blog)
	testutil.Equal(t, "exit code", code, 0)

	var got sites.ShowJSON

	testutil.NoError(t, json.Unmarshal([]byte(out), &got))
	testutil.Equal(t, "site", got.Site, blog)
	testutil.Equal(t, "project", got.Code.Project, "web/sites/blog")
	testutil.Equal(t, "build", got.Code.Build.ID, int64(1001))
	testutil.Equal(t, "image", got.Code.Image, "registry.example.com/sites/blog:1a2b3c4d")
	testutil.Equal(t, "no error", got.Code.Error, "")
}

// Without the token the code is unknown, and the rest of the site shows.
func TestShowCodeWithoutToken(t *testing.T) {
	t.Setenv("WPFLEET_GITLAB_TOKEN", "")

	code, out := runCode(t, nil, "-o", "json", groupCmd, showCmd, blog)
	testutil.Equal(t, "exit code", code, 0)

	var got sites.ShowJSON

	testutil.NoError(t, json.Unmarshal([]byte(out), &got))
	testutil.Equal(t, "host", got.Host, "blog.staging.example.com")
	testutil.Equal(t, "project", got.Code.Project, "web/sites/blog")
	testutil.Equal(t, "error", got.Code.Error, ops.ErrNoCodeToken.Error())
}

// A fleet without a code section prints no code.
func TestShowWithoutCode(t *testing.T) {
	t.Parallel()

	cluster := fakeCluster{kubetest.New(staging, stagingObjects()...)}

	_, out, _ := run(t, cluster, "-f", fleetDir(t), "-e", envStaging, groupCmd, showCmd, blog)
	testutil.NotContains(t, "table", out, "last build")

	_, out, _ = run(t, cluster, "-f", fleetDir(t), "-e", envStaging, "-o", "json", groupCmd, showCmd, blog)
	testutil.NotContains(t, "json", out, `"code"`)
}
