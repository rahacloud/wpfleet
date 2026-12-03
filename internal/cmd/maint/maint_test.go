package maint_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/cmd/maint"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

const namespace = "wp-staging"

// The site and the environment most tests run on.
const (
	siteBlog   = "blog"
	envStaging = "staging"
)

// errBackup is what the fake safety backup fails with.
var errBackup = errors.New("backup failed")

// The database states the fake wp-cli answers.
const (
	outdated = `{"version":57155,"required":60421,"multisite":false}`
	current  = `{"version":60421,"required":60421,"multisite":false}`
)

// fakeWP answers wp-cli by its first two arguments; the database version
// moves to current once update-db ran. Maintenance mode is off, the site is
// visible to search engines, and its clock reads siteClock.
type fakeWP struct {
	mu      sync.Mutex
	updated bool
	calls   []string
	plugins string
	cron    string
}

// steadyAnswers are the fake's answers that never change: the site's clock,
// maintenance mode off and the site visible to search engines.
func steadyAnswers() map[string]string {
	return map[string]string{
		"eval echo time();":       "1800000000",
		"maintenance-mode status": "Maintenance mode is not active.",
		"option get":              "1",
	}
}

func (w *fakeWP) Output(_ context.Context, pod string, args ...string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.calls = append(w.calls, pod+": "+strings.Join(args, " "))

	key := strings.Join(args[:2], " ")
	if answer, ok := steadyAnswers()[key]; ok {
		return answer, nil
	}

	switch key {
	case "eval " + ops.DatabaseStatusCode:
		if w.updated {
			return current, nil
		}

		return outdated, nil
	case "core update-db":
		w.updated = true

		return "Success: WordPress database upgraded successfully.", nil
	case "plugin list":
		return w.plugins, nil
	case "cron event":
		if args[2] == "list" {
			return w.cron, nil
		}

		return "Executed the cron event 'publish_future_post' in 0.01s.\nSuccess: Executed a total of 1 cron event.", nil
	default:
		return "Success.", nil
	}
}

// commands are the calls that change something.
func (w *fakeWP) commands() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	var out []string

	for _, c := range w.calls {
		if !isRead(c) {
			out = append(out, c)
		}
	}

	return out
}

// isRead says a call only reads the site.
func isRead(call string) bool {
	for _, read := range []string{
		": eval ", ": plugin list", ": maintenance-mode status", ": option get", ": cron event list",
	} {
		if strings.Contains(call, read) {
			return true
		}
	}

	return false
}

// fleetDir writes a fleet with blog and shop in staging, with a backup
// bucket when bucket is set, and blog's backups on.
func fleetDir(t *testing.T, bucket bool) string {
	t.Helper()

	dir := t.TempDir()
	config := "environments:\n  - name: staging\n    namespace: wp-staging\n    kubeconfig: kubeconfig\n"

	if bucket {
		config += "backup:\n  s3:\n    endpoint: https://s3.example.com\n    bucket: wordpress-backups\n"
	}

	for name, content := range map[string]string{
		"wpfleet.yaml": config,
		"kubeconfig": `apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://k8s.example.com:6443"}}]
users: [{name: u, user: {token: not-a-real-token}}]
contexts: [{name: c, context: {cluster: c, user: u}}]
current-context: c
`,
		"environments/staging/_shared.yaml": "domainSuffix: staging.example.com\n",
		"environments/staging/blog.yaml":    "site: blog\nbackup:\n  enabled: true\n",
		"environments/staging/shop.yaml":    "site: shop\n",
	} {
		testutil.WriteFile(t, dir, name, content)
	}

	return dir
}

// result is what one run did.
type result struct {
	stdout, stderr string
	wp             *fakeWP
	backups        []string
}

// run runs wpfleet maint with args on a fleet, against a fake cluster where
// blog and shop each have a running pod; the safety backup fails with
// backupErr.
func run(t *testing.T, bucket bool, backupErr error, args ...string) (result, error) {
	t.Helper()

	return runOn(t, false, bucket, backupErr, args...)
}

// runOn is run on databases that are already up to date when current is
// set.
func runOn(t *testing.T, current, bucket bool, backupErr error, args ...string) (result, error) {
	t.Helper()

	pods := kubetest.New(namespace,
		kubetest.RunningPod(namespace, "blog", "blog-0"), kubetest.RunningPod(namespace, "shop", "shop-0"))
	res := result{
		stdout: "", stderr: "", backups: nil,
		wp: &fakeWP{
			mu: sync.Mutex{}, updated: current, calls: nil,
			plugins: `[{"name":"hello","status":"inactive","version":"1.7.2","title":"Hello Dolly"}]`,
			cron: `[{"hook":"publish_future_post","time":1799990000,"recurrence":"Non-repeating"},` +
				`{"hook":"wp_version_check","time":1800003600,"recurrence":"12 hours"}]`,
		},
	}
	backup := func(site string) error {
		res.backups = append(res.backups, site)

		return backupErr
	}

	var stdout, stderr bytes.Buffer

	//nolint:exhaustruct_v5 // a test root needs only these
	root := &cli.Command{
		Name:           "wpfleet",
		Flags:          cmdutil.GlobalFlags(),
		Writer:         &stdout,
		ErrWriter:      &stderr,
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Commands:       []*cli.Command{maint.NewTestCommand(pods, res.wp, backup)},
	}

	argv := slices.Concat([]string{"wpfleet", "--fleet", fleetDir(t, bucket), "--env", envStaging, "maint"}, args)
	err := root.Run(t.Context(), argv)
	res.stdout, res.stderr = stdout.String(), stderr.String()

	if err != nil {
		return res, fmt.Errorf("running: %w", err)
	}

	return res, nil
}

func TestStatus(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "status", "--all")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", res.stdout, "SITE", "DATABASE", "REQUIRED", "UPDATE", "blog", "shop", "57155",
		"60421", "needed")

	res, err = run(t, false, nil, "--output", "json", "status", "blog")
	testutil.NoError(t, err)

	var rows []maint.StatusRow
	testutil.NoError(t, json.Unmarshal([]byte(res.stdout), &rows))
	testutil.DeepEqual(t, "rows", rows, []maint.StatusRow{{
		Site: siteBlog, Env: envStaging, Database: 57155, Required: 60421, NeedsUpdate: true, Multisite: false, Error: "",
	}})

	_, err = run(t, false, nil, "status")
	testutil.ErrorIs(t, err, ops.ErrNoSites)
}

func TestUpdateDBBacksUpFirst(t *testing.T) {
	t.Parallel()

	res, err := run(t, true, nil, "update-db", "blog")
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "backed up", res.backups, []string{"blog"})
	testutil.DeepEqual(t, "commands", res.wp.commands(),
		[]string{"blog-0: core update-db --url=https://blog.staging.example.com/"})
	testutil.Contains(t, "log", res.stdout, "$ wp core update-db", "upgraded successfully")
	testutil.Contains(t, "stderr", res.stderr, "Updated the database of blog in staging from version 57155 to 60421.")

	res, err = run(t, true, nil, "update-db", "--no-backup", "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "no backup", len(res.backups), 0)

	res, err = run(t, true, errBackup, "update-db", "blog")
	testutil.ErrorIs(t, err, errBackup)
	testutil.Equal(t, "no update after a failed backup", len(res.wp.commands()), 0)
}

func TestUpdateDBLeavesACurrentDatabaseAlone(t *testing.T) {
	t.Parallel()

	res, err := runOn(t, true, true, nil, "update-db", "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "no backup", len(res.backups), 0)
	testutil.Equal(t, "no update", len(res.wp.commands()), 0)
	testutil.Contains(t, "stderr", res.stderr, "The database of blog in staging was already at version 60421.")
}

func TestUpdateDBWithoutABucket(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "update-db", "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "no backup", len(res.backups), 0)
	testutil.Contains(t, "stderr", res.stderr, "updating without a backup")
	testutil.Equal(t, "updated", len(res.wp.commands()), 1)

	// shop's backups are off, so even with a bucket nothing backs it up.
	res, err = run(t, true, nil, "update-db", "shop")
	testutil.NoError(t, err)
	testutil.Equal(t, "no backup of shop", len(res.backups), 0)
}

func TestFlush(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "flush", "shop")
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "commands", res.wp.commands(), []string{
		"shop-0: cache flush --url=https://shop.staging.example.com/",
		"shop-0: rewrite flush --url=https://shop.staging.example.com/",
	})
}

func TestPlugins(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "plugin", "list", "blog")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", res.stdout, "NAME", "STATUS", "hello", "inactive", "Hello Dolly")

	res, err = run(t, false, nil, "plugin", "activate", "blog", "hello")
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "commands", res.wp.commands(),
		[]string{"blog-0: plugin activate hello --url=https://blog.staging.example.com/"})
	testutil.Contains(t, "stderr", res.stderr, "Activated hello on blog in staging.")

	res, err = run(t, false, nil, "plugin", "deactivate", "blog", "hello")
	testutil.NoError(t, err)
	testutil.Equal(t, "nothing to change", len(res.wp.commands()), 0)
	testutil.Contains(t, "stderr", res.stderr, "hello was already inactive")

	_, err = run(t, false, nil, "plugin", "activate", "blog", "--", "--all")
	testutil.ErrorIs(t, err, ops.ErrBadPlugin)

	_, err = run(t, false, nil, "plugin", "activate", "blog")
	testutil.ErrorIs(t, err, maint.ErrNoPlugin)

	_, err = run(t, false, nil, "flush")
	testutil.ErrorIs(t, err, maint.ErrNoSite)
}

func TestMaintenanceMode(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "mode", "status", "blog")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", res.stdout, "MAINTENANCE", "blog", "off")
	testutil.Equal(t, "a read changes nothing", len(res.wp.commands()), 0)

	res, err = run(t, false, nil, "--output", "json", "mode", "status", "blog")
	testutil.NoError(t, err)

	var rows []maint.SwitchRow
	testutil.NoError(t, json.Unmarshal([]byte(res.stdout), &rows))
	testutil.DeepEqual(t, "rows", rows, []maint.SwitchRow{{Site: siteBlog, Env: envStaging, On: false}})

	res, err = run(t, false, nil, "mode", "on", "blog")
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "commands", res.wp.commands(),
		[]string{"blog-0: maintenance-mode activate --url=https://blog.staging.example.com/"})
	testutil.Contains(t, "stderr", res.stderr, "visitors see the maintenance page", "after 10m0s")

	res, err = run(t, false, nil, "mode", "off", "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "already off", len(res.wp.commands()), 0)
	testutil.Contains(t, "stderr", res.stderr, "Maintenance mode of blog in staging was already off.")

	_, err = run(t, false, nil, "mode", "on")
	testutil.ErrorIs(t, err, maint.ErrNoSite)
}

func TestSearchVisibility(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "search", "status", "shop")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", res.stdout, "SEARCH ENGINES", "shop", "visible")

	res, err = run(t, false, nil, "search", "hide", "shop")
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "commands", res.wp.commands(),
		[]string{"shop-0: option update blog_public 0 --url=https://shop.staging.example.com/"})
	testutil.Contains(t, "stderr", res.stderr, "shop in staging is hidden from search engines.")

	res, err = run(t, false, nil, "search", "show", "shop")
	testutil.NoError(t, err)
	testutil.Equal(t, "already visible", len(res.wp.commands()), 0)
	testutil.Contains(t, "stderr", res.stderr, "shop in staging is already visible to search engines.")
}

func TestCron(t *testing.T) {
	t.Parallel()

	res, err := run(t, false, nil, "cron", "list", "blog")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", res.stdout, "HOOK", "NEXT RUN", "RECURRENCE", "publish_future_post",
		"2027-01-15 05:13:20 UTC", "overdue", "wp_version_check", "12 hours", "scheduled")
	testutil.Contains(t, "stderr", res.stderr, "Overdue events of blog in staging: 1.")

	res, err = run(t, false, nil, "--output", "json", "cron", "list", "blog")
	testutil.NoError(t, err)

	var events []maint.CronEvent
	testutil.NoError(t, json.Unmarshal([]byte(res.stdout), &events))
	testutil.Equal(t, "events", len(events), 2)
	testutil.True(t, "overdue", events[0].Overdue)

	res, err = run(t, false, nil, "cron", "run", "blog")
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "commands", res.wp.commands(),
		[]string{"blog-0: cron event run --due-now --exec=define('WP_CRON_LOCK_TIMEOUT', 0); " +
			"--url=https://blog.staging.example.com/"})
	testutil.Contains(t, "log", res.stdout,
		"$ wp cron event run --due-now --exec=define('WP_CRON_LOCK_TIMEOUT', 0);", "Executed the cron event")
	testutil.Contains(t, "stderr", res.stderr, "Ran the 1 due event of blog in staging.")
}
