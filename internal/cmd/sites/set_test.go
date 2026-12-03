package sites_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/cmd/sites"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// setCmd is the sites set command's name.
const setCmd = "set"

func TestSet(t *testing.T) {
	t.Parallel()

	dir := fleetDir(t)
	cluster := fakeCluster{kubetest.New(staging)}
	file := filepath.Join(dir, "environments/staging/shop.yaml")
	before := testutil.ReadFile(t, file)

	code, out, errOut := run(t, cluster, "-f", dir, "-e", envStaging, groupCmd, setCmd, "shop",
		"domains=shop.example.com", "php.memoryLimit=512M", "backup.enabled=false")
	testutil.Equal(t, "exit code", code, 0)
	testutil.Equal(t, "stderr", errOut, "")
	testutil.Equal(t, "table", out, `KEY              OLD                                    NEW
domains          shop.example.com,www.shop.example.com  shop.example.com
php.memoryLimit  256M                                   512M
`)

	want := strings.Replace(before,
		"domains: [shop.example.com, www.shop.example.com]", "domains: [shop.example.com]", 1) +
		"php:\n  memoryLimit: 512M\n"
	testutil.Equal(t, "file", testutil.ReadFile(t, file), want)
}

func TestSetRefusesWithoutWriting(t *testing.T) {
	t.Parallel()

	dir := fleetDir(t)
	cluster := fakeCluster{kubetest.New(staging)}
	file := filepath.Join(dir, "environments/staging/blog.yaml")
	before := testutil.ReadFile(t, file)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{blog}, sites.ErrSetUsage.Error()},
		{[]string{blog, "debug"}, `"debug" has no =`},
		{[]string{blog, "wordpress.debug=true", "database.password=x"}, "database.password: holds a secret"},
		{[]string{blog, "replicas=2"}, "ReadWriteMany"},
		{[]string{blog, "backup.hour=25"}, "backup.hour: is out of range: 0 to 23"},
		{[]string{"news", "wordpress.debug=true"}, "unknown site"},
	} {
		args := append([]string{"-f", dir, "-e", envStaging, groupCmd, setCmd}, tc.args...)
		code, _, errOut := run(t, cluster, args...)
		testutil.Equal(t, "exit code", code, 1)
		testutil.Contains(t, "error", errOut, tc.want)
	}

	testutil.Equal(t, "file", testutil.ReadFile(t, file), before)
}
