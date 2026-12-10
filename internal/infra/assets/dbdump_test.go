package assets_test

import (
	"os/exec"
	"testing"

	"github.com/rahacloud/wpfleet/internal/infra/assets"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

func TestDBDumpParses(t *testing.T) {
	t.Parallel()

	php := requirePHP(t)
	script := testutil.WriteFile(t, t.TempDir(), assets.DBDumpName, string(assets.DBDump))

	//nolint:gosec // the test lints its own file with the local php
	out, err := exec.CommandContext(t.Context(), php, "-l", script).CombinedOutput()
	testutil.NoError(t, err)
	testutil.Contains(t, "php -l", string(out), "No syntax errors")
}

// Without the database settings, the dump stops before it connects and
// writes nothing to stdout, which is the stream clone loads.
func TestDBDumpNeedsSettings(t *testing.T) {
	t.Parallel()

	php := requirePHP(t)
	script := testutil.WriteFile(t, t.TempDir(), assets.DBDumpName, string(assets.DBDump))

	//nolint:gosec // the test runs its own file with the local php
	cmd := exec.CommandContext(t.Context(), php, "-d", "display_errors=stderr", script)
	cmd.Env = []string{}

	out, err := cmd.Output()
	testutil.Error(t, err, "a dump without WORDPRESS_DB_HOST")
	testutil.Equal(t, "nothing on stdout", string(out), "")
}
