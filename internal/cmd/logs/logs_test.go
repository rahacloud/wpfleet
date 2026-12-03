package logs_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/cmd/logs"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

const (
	namespace  = "wp-staging"
	accessLine = `10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] "GET / HTTP/1.1" 200 512 "-" "curl/8"`
	errorLine  = "[Wed Dec 02 10:00:01.000000 2026] [php:error] [pid 42] PHP Fatal error:  Uncaught Error"
)

// fakeLogs answers every pod with the same text and keeps the options it
// was last asked with.
type fakeLogs struct {
	text  string
	asked kube.LogOptions
}

func (f *fakeLogs) PodLogs(_ context.Context, _, _ string, opts kube.LogOptions, w io.Writer) error {
	f.asked = opts

	_, err := io.WriteString(w, f.text)
	if err != nil {
		return fmt.Errorf("writing: %w", err)
	}

	return nil
}

// fleetDir writes a fleet with blog in staging, and a kubeconfig that
// nothing contacts.
func fleetDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml",
		"environments:\n  - name: staging\n    namespace: wp-staging\n    kubeconfig: kubeconfig\n")
	testutil.WriteFile(t, dir, "kubeconfig", `apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://k8s.example.com:6443"}}]
users: [{name: u, user: {token: not-a-real-token}}]
contexts: [{name: c, context: {cluster: c, user: u}}]
current-context: c
`)
	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", "site: blog\n")

	return dir
}

// runLogs runs wpfleet with the global flags and logs with args, against a
// fake cluster where blog has one running pod.
func runLogs(t *testing.T, fake *fakeLogs, globals []string, args ...string) (string, error) {
	t.Helper()

	var stdout bytes.Buffer

	pods := kubetest.New(namespace, kubetest.RunningPod(namespace, "blog", "blog-0"))

	//nolint:exhaustruct_v5 // a test root needs only these
	root := &cli.Command{
		Name:           "wpfleet",
		Flags:          cmdutil.GlobalFlags(),
		Writer:         &stdout,
		ErrWriter:      &bytes.Buffer{},
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Commands:       []*cli.Command{logs.NewTestCommand(pods, fake)},
	}

	argv := append([]string{"wpfleet", "--fleet", fleetDir(t), "--env", "staging"}, globals...)

	err := root.Run(t.Context(), append(append(argv, "logs"), args...))
	if err != nil {
		return stdout.String(), fmt.Errorf("running: %w", err)
	}

	return stdout.String(), nil
}

// noOptions are log options with nothing set.
func noOptions() kube.LogOptions {
	return kube.LogOptions{Follow: false, Since: 0, Tail: 0, SinceTime: time.Time{}, Timestamps: false}
}

func TestCommand(t *testing.T) {
	t.Parallel()

	fake := &fakeLogs{text: accessLine + "\n" + errorLine + "\n", asked: noOptions()}

	out, err := runLogs(t, fake, nil, "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "stdout", out, accessLine+"\n"+errorLine+"\n")
	testutil.Equal(t, "options", fake.asked, noOptions())
}

func TestCommandFlags(t *testing.T) {
	t.Parallel()

	fake := &fakeLogs{text: accessLine + "\n" + errorLine + "\n", asked: noOptions()}

	out, err := runLogs(t, fake, nil, "--since", "2h", "--tail", "50", "--errors", "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "only the error", out, errorLine+"\n")
	testutil.Equal(t, "since", fake.asked.Since.String(), "2h0m0s")
	// With --errors, --tail counts errors: the whole log is read, with the
	// times, and the last 50 errors kept.
	testutil.Equal(t, "tail", fake.asked.Tail, int64(0))
	testutil.Equal(t, "timestamps", fake.asked.Timestamps, true)
}

func TestCommandJSON(t *testing.T) {
	t.Parallel()

	fake := &fakeLogs{text: errorLine + "\n", asked: noOptions()}

	out, err := runLogs(t, fake, []string{"--output", "json"}, "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "one object per line", out,
		`{"pod":"blog-0","text":"[Wed Dec 02 10:00:01.000000 2026] [php:error] [pid 42] `+
			`PHP Fatal error:  Uncaught Error","error":true}`+"\n")
}

func TestCommandErrors(t *testing.T) {
	t.Parallel()

	fake := &fakeLogs{text: "", asked: noOptions()}

	_, err := runLogs(t, fake, nil)
	testutil.ErrorIs(t, err, logs.ErrNoSite)

	_, err = runLogs(t, fake, nil, "shop")
	testutil.Error(t, err, "unknown site")

	_, err = runLogs(t, fake, nil, "--tail", "-1", "blog")
	testutil.Error(t, err, "negative tail")

	_, err = runLogs(t, fake, nil, "--since", "-5m", "blog")
	testutil.Error(t, err, "negative since")
}
