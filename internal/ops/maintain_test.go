package ops_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// maintPod is the running pod of blog in the maintenance tests.
const maintPod = "blog-wordpress-0"

// maintURL is the --url every maintenance call carries.
const maintURL = "--url=https://blog.example.com/"

// errMaintWP is what the scripted wp-cli fails with.
var errMaintWP = errors.New("wp-cli failed")

// scriptedWP is a wp-cli whose answers to a command, keyed by its first two
// arguments, come one after another, the last one repeating.
type scriptedWP struct {
	mu      sync.Mutex
	answers map[string][]string
	fail    string
	calls   [][]string
}

func newScriptedWP(answers map[string][]string) *scriptedWP {
	return &scriptedWP{mu: sync.Mutex{}, answers: answers, fail: "", calls: nil}
}

func (w *scriptedWP) Output(_ context.Context, pod string, args ...string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.calls = append(w.calls, append([]string{pod}, args...))
	key := strings.Join(args[:min(2, len(args))], " ")

	if key == w.fail {
		return "", errMaintWP
	}

	list := w.answers[key]
	if len(list) == 0 {
		return "", nil
	}

	answer := list[0]
	if len(list) > 1 {
		w.answers[key] = list[1:]
	}

	return answer, nil
}

// commands are the calls but the reads, each as its arguments joined.
func (w *scriptedWP) commands() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	var out []string

	for _, c := range w.calls {
		if c[1] == "eval" || (c[1] == "plugin" && c[2] == "list") {
			continue
		}

		out = append(out, strings.Join(c[1:], " "))
	}

	return out
}

// maintEnv opens staging of a fleet with blog at blog.example.com, with a
// backup bucket when bucket is set.
func maintEnv(t *testing.T, bucket string, blogValues string) (*ops.Env, fleet.Site, ops.MaintainOptions) {
	t.Helper()

	dir := t.TempDir()
	config := "environments:\n  - name: staging\n    namespace: wp-staging\n    kubeconfig: kubeconfig\n"

	if bucket != "" {
		config += "backup:\n  s3:\n    endpoint: https://s3.example.com\n    bucket: " + bucket + "\n"
	}

	testutil.WriteFile(t, dir, "wpfleet.yaml", config)
	testutil.WriteFile(t, dir, "kubeconfig", `apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://k8s.example.com:6443"}}]
users: [{name: u, user: {token: not-a-real-token}}]
contexts: [{name: c, context: {cluster: c, user: u}}]
current-context: c
`)
	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", "site: blog\ndomains: [blog.example.com]\n"+blogValues)

	f, err := ops.LoadFleet(dir)
	testutil.NoError(t, err)

	env, err := f.Open("staging")
	testutil.NoError(t, err)

	site, err := env.Site("blog")
	testutil.NoError(t, err)

	pods := kubetest.New("wp-staging", kubetest.RunningPod("wp-staging", "blog", maintPod))

	return env, site, ops.MaintainOptions{Pods: pods, WP: nil}
}

// logs collects the text of the EventLog events.
type logs struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

func (l *logs) progress() ops.Progress {
	return func(e ops.Event) {
		l.mu.Lock()
		defer l.mu.Unlock()

		if e.Kind == ops.EventLog {
			l.text.WriteString(e.Text)
		}
	}
}

func TestReadDatabaseStatus(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	// The answer is the last line, after a PHP notice.
	wp := newScriptedWP(map[string][]string{
		evalKey(): {"PHP Notice: something\n" + `{"version":57155,"required":60421,"multisite":false}`},
	})
	opts.WP = wp

	status, err := ops.ReadDatabaseStatus(t.Context(), env, site, opts)
	testutil.NoError(t, err)
	testutil.Equal(t, "status", status, ops.DatabaseStatus{Version: 57155, Required: 60421, Multisite: false, Network: 0})
	testutil.True(t, "needs an update", status.NeedsUpdate())
	testutil.Equal(t, "pod", wp.calls[0][0], maintPod)
	testutil.Equal(t, "url", wp.calls[0][len(wp.calls[0])-1], maintURL)

	testutil.True(t, "newer database needs nothing",
		!ops.DatabaseStatus{Version: 60500, Required: 60421, Multisite: false, Network: 0}.NeedsUpdate())
	testutil.True(t, "a single site ignores the network",
		!ops.DatabaseStatus{Version: 60421, Required: 60421, Multisite: false, Network: 0}.NeedsUpdate())
	testutil.True(t, "a network behind its main site needs an update",
		ops.DatabaseStatus{Version: 60421, Required: 60421, Multisite: true, Network: 57155}.NeedsUpdate())
	testutil.True(t, "a current network needs nothing",
		!ops.DatabaseStatus{Version: 60421, Required: 60421, Multisite: true, Network: 60421}.NeedsUpdate())

	wp.answers[evalKey()] = []string{"not json"}
	_, err = ops.ReadDatabaseStatus(t.Context(), env, site, opts)
	testutil.ErrorIs(t, err, ops.ErrBadDatabaseStatus)

	wp.answers[evalKey()] = []string{`{"version":1,"required":0,"multisite":false}`}
	_, err = ops.ReadDatabaseStatus(t.Context(), env, site, opts)
	testutil.ErrorIs(t, err, ops.ErrBadDatabaseStatus)
}

// evalKey is the scripted wp-cli's key of the database version's eval.
func evalKey() string {
	return "eval " + ops.DatabaseStatusCode
}

func TestUpdateDatabase(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	wp := newScriptedWP(map[string][]string{
		evalKey(): {
			`{"version":57155,"required":60421,"multisite":false}`,
			`{"version":60421,"required":60421,"multisite":false}`,
		},
		"core update-db": {"Success: WordPress database upgraded successfully from db version 57155 to 60421."},
	})
	opts.WP = wp

	var l logs

	res, err := ops.UpdateDatabase(t.Context(), env, site, opts, l.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "result", res, ops.DatabaseUpdate{From: 57155, To: 60421, Network: false, Updated: true})
	testutil.DeepEqual(t, "commands", wp.commands(), []string{"core update-db " + maintURL})
	testutil.Contains(t, "log", l.String(), "$ wp core update-db\n", "upgraded successfully")

	// Up to date: nothing runs.
	res, err = ops.UpdateDatabase(t.Context(), env, site, opts, nil)
	testutil.NoError(t, err)
	testutil.Equal(t, "nothing to do", res, ops.DatabaseUpdate{From: 60421, To: 60421, Network: false, Updated: false})
	testutil.Equal(t, "no second update", len(wp.commands()), 1)
}

func TestUpdateDatabaseMultisite(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	wp := newScriptedWP(map[string][]string{
		evalKey(): {
			`{"version":57155,"required":60421,"multisite":true,"network":57155}`,
			`{"version":60421,"required":60421,"multisite":true,"network":60421}`,
		},
	})
	opts.WP = wp

	res, err := ops.UpdateDatabase(t.Context(), env, site, opts, nil)
	testutil.NoError(t, err)
	testutil.True(t, "network", res.Network && res.Updated)
	testutil.DeepEqual(t, "commands", wp.commands(), []string{"core update-db --network " + maintURL})

	// A super admin's visit to wp-admin updated the main site alone: the
	// rest of the network still needs the update.
	wp.answers[evalKey()] = []string{
		`{"version":60421,"required":60421,"multisite":true,"network":57155}`,
		`{"version":60421,"required":60421,"multisite":true,"network":60421}`,
	}

	res, err = ops.UpdateDatabase(t.Context(), env, site, opts, nil)
	testutil.NoError(t, err)
	testutil.Equal(t, "the network is updated", res,
		ops.DatabaseUpdate{From: 57155, To: 60421, Network: true, Updated: true})
	testutil.Equal(t, "a second network update", len(wp.commands()), 2)

	wp.answers[evalKey()] = []string{`{"version":57155,"required":60421,"multisite":true,"network":57155}`}
	wp.fail = "core update-db"

	var l logs

	_, err = ops.UpdateDatabase(t.Context(), env, site, opts, l.progress())
	testutil.ErrorIs(t, err, errMaintWP)
	testutil.Contains(t, "the failure is in the log", l.String(), errMaintWP.Error())
}

func TestFlush(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	wp := newScriptedWP(map[string][]string{
		"cache flush":   {"Success: The cache was flushed."},
		"rewrite flush": {"Success: Rewrite rules flushed."},
	})
	opts.WP = wp

	var l logs

	testutil.NoError(t, ops.Flush(t.Context(), env, site, opts, l.progress()))
	testutil.DeepEqual(t, "commands", wp.commands(), []string{"cache flush " + maintURL, "rewrite flush " + maintURL})
	testutil.Contains(t, "log", l.String(), "The cache was flushed.", "Rewrite rules flushed.")

	wp.fail = "cache flush"
	err := ops.Flush(t.Context(), env, site, opts, nil)
	testutil.ErrorIs(t, err, errMaintWP)
	testutil.Equal(t, "rewrite rules are not flushed after a failure", len(wp.commands()), 3)
}

// pluginList is a site with every kind of plugin.
const pluginList = `[{"name":"woocommerce","status":"active","version":"9.4.1","title":"WooCommerce"},` +
	`{"name":"akismet","status":"active-network","version":"5.3","title":"Akismet Anti-spam"},` +
	`{"name":"hello","status":"inactive","version":"1.7.2","title":"Hello Dolly"},` +
	`{"name":"wpfleet-login","status":"must-use","version":"","title":"wpfleet login"}]`

func TestListPlugins(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	wp := newScriptedWP(map[string][]string{"plugin list": {pluginList}})
	opts.WP = wp

	plugins, err := ops.ListPlugins(t.Context(), env, site, opts)
	testutil.NoError(t, err)

	names := make([]string, 0, len(plugins))
	for _, p := range plugins {
		names = append(names, p.Name)
	}

	testutil.DeepEqual(t, "sorted by name", names, []string{"akismet", "hello", "woocommerce", "wpfleet-login"})
	testutil.DeepEqual(t, "no update check", wp.calls[0][1:], []string{
		"plugin", "list", "--format=json", "--fields=name,status,version,title", "--skip-update-check", maintURL,
	})
	testutil.True(t, "states", plugins[0].Active() && !plugins[1].Active() && plugins[3].Active())
	testutil.True(t, "must-use is fixed", !plugins[3].Switchable() && plugins[0].Switchable())

	wp.answers["plugin list"] = []string{"oops"}
	_, err = ops.ListPlugins(t.Context(), env, site, opts)
	testutil.Error(t, err, "an unreadable list")
}

func TestSetPlugin(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	wp := newScriptedWP(map[string][]string{"plugin list": {pluginList}})
	opts.WP = wp
	ctx := t.Context()

	change, err := ops.SetPlugin(ctx, env, site, "hello", true, opts, nil)
	testutil.NoError(t, err)
	testutil.True(t, "activated", change.Changed && change.Active && change.Plugin.Status == ops.PluginInactive)

	change, err = ops.SetPlugin(ctx, env, site, "akismet", false, opts, nil)
	testutil.NoError(t, err)
	testutil.True(t, "network", change.Changed && change.Network)

	change, err = ops.SetPlugin(ctx, env, site, "woocommerce", true, opts, nil)
	testutil.NoError(t, err)
	testutil.True(t, "already active", !change.Changed)

	testutil.DeepEqual(t, "commands", wp.commands(), []string{
		"plugin activate hello " + maintURL,
		"plugin deactivate akismet --network " + maintURL,
	})

	_, err = ops.SetPlugin(ctx, env, site, "wpfleet-login", false, opts, nil)
	testutil.ErrorIs(t, err, ops.ErrPluginFixed)

	_, err = ops.SetPlugin(ctx, env, site, "missing", true, opts, nil)
	testutil.ErrorIs(t, err, ops.ErrUnknownPlugin)

	before := len(wp.calls)

	for _, bad := range []string{"", "--all", "-x", "../hello", "hello world", "a/b", strings.Repeat("a", 201)} {
		_, err = ops.SetPlugin(ctx, env, site, bad, true, opts, nil)
		testutil.ErrorIs(t, err, ops.ErrBadPlugin)
	}

	testutil.Equal(t, "a bad name never reaches wp-cli", len(wp.calls), before)
	testutil.Equal(t, "commands unchanged", len(wp.commands()), 2)
	testutil.NoError(t, ops.ValidPluginName("my_plugin.v2-beta"))
}

func TestSafetyBackupAvailable(t *testing.T) {
	t.Parallel()

	env, site, _ := maintEnv(t, "", "backup:\n  enabled: true\n")
	ok, err := ops.SafetyBackupAvailable(env, site)
	testutil.NoError(t, err)
	testutil.True(t, "no bucket, no backup", !ok)

	_, err = ops.SafetyBackup(t.Context(), env, site, ops.BackupOptions{Now: nil, Poll: 0, Getenv: nil}, nil)
	testutil.ErrorIs(t, err, ops.ErrNoSafetyBackup)

	env, site, _ = maintEnv(t, "wordpress-backups", "backup:\n  enabled: true\n")
	ok, err = ops.SafetyBackupAvailable(env, site)
	testutil.NoError(t, err)
	testutil.True(t, "bucket and backups on", ok)

	env, site, _ = maintEnv(t, "wordpress-backups", "backup:\n  enabled: false\n")
	ok, err = ops.SafetyBackupAvailable(env, site)
	testutil.NoError(t, err)
	testutil.True(t, "backups off", !ok)
}

func TestMaintenanceNeedsARunningPod(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	opts.Pods = kubetest.New("wp-staging")
	wp := newScriptedWP(map[string][]string{})
	opts.WP = wp

	err := ops.Flush(t.Context(), env, site, opts, nil)
	testutil.Error(t, err, "no running pod")
	testutil.True(t, "nothing ran", slices.Equal(wp.commands(), nil))
}
