package ops_test

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Log lines the tests read.
const (
	accessLine = `10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] "GET /?q=[a:crit] HTTP/1.1" 200 512 "-" "curl/8"`
	errorLine  = "[Wed Dec 02 10:00:01.000000 2026] [php:error] [pid 42] PHP Fatal error:  Uncaught Error"
)

// fakeLogs answers every pod with its text, written in the pieces given,
// and records what was asked. With Follow it then waits for ctx to end, as
// a followed container that keeps running does.
type fakeLogs struct {
	mu     sync.Mutex
	pieces map[string][]string
	asked  map[string]kube.LogOptions
}

// podA is the first pod of the fake blog.
const podA = "blog-a"

func newFakeLogs(pieces map[string][]string) *fakeLogs {
	return &fakeLogs{mu: sync.Mutex{}, pieces: pieces, asked: map[string]kube.LogOptions{}}
}

func (f *fakeLogs) PodLogs(ctx context.Context, pod, container string, opts kube.LogOptions, w io.Writer) error {
	f.mu.Lock()
	f.asked[pod+"/"+container] = opts
	pieces := f.pieces[pod]
	f.mu.Unlock()

	for _, p := range pieces {
		_, err := io.WriteString(w, p)
		if err != nil {
			return fmt.Errorf("writing: %w", err)
		}
	}

	if opts.Follow {
		<-ctx.Done()

		return fmt.Errorf("following %s: %w", pod, ctx.Err())
	}

	return nil
}

// options returns what was asked of a pod's container, and whether it was.
func (f *fakeLogs) options(pod string) (kube.LogOptions, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	opts, ok := f.asked[pod+"/"+kube.WordPressContainer]

	return opts, ok
}

// collect gathers the lines SiteLogs emits.
func collect(lines *[]ops.LogLine) func(ops.LogLine) {
	return func(l ops.LogLine) { *lines = append(*lines, l) }
}

// sitePods are blog's pods: two running, one still pending and a backup
// pod, which SiteLogs leaves out.
func sitePods() *kubetest.Fake {
	pending := kubetest.RunningPod("wp-staging", "blog", "blog-pending")
	pending.Status.Phase = corev1.PodPending

	backupPod := kubetest.RunningPod("wp-staging", "blog", "blog-backup-1")
	backupPod.Labels[kube.LabelComponent] = kube.ComponentBackup

	return kubetest.New("wp-staging",
		kubetest.RunningPod("wp-staging", "blog", podA), kubetest.RunningPod("wp-staging", "blog", "blog-b"),
		pending, backupPod, kubetest.RunningPod("wp-staging", "shop", "shop-a"))
}

func TestSiteLogsReadsEveryStartedPod(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	logs := newFakeLogs(map[string][]string{
		podA:     {accessLine[:10], accessLine[10:] + "\r\n" + errorLine + "\n"},
		"blog-b": {"no line end"},
	})

	var lines []ops.LogLine

	opts := ops.LogsOptions{
		Follow: false, Since: time.Hour, Tail: 100, ErrorsOnly: false, Pods: sitePods(), Logs: logs,
	}
	testutil.NoError(t, ops.SiteLogs(t.Context(), env, site, opts, collect(&lines)))

	slices.SortStableFunc(lines, func(a, b ops.LogLine) int { return strings.Compare(a.Pod, b.Pod) })
	testutil.DeepEqual(t, "lines", lines, []ops.LogLine{
		{Pod: podA, Text: accessLine, Error: false},
		{Pod: podA, Text: errorLine, Error: true},
		{Pod: "blog-b", Text: "no line end", Error: false},
	})

	asked, ok := logs.options(podA)
	testutil.True(t, "the WordPress container is read", ok)
	testutil.Equal(t, "options", asked, kube.LogOptions{Follow: false, Since: time.Hour, Tail: 100})

	for _, skipped := range []string{"blog-pending", "blog-backup-1", "shop-a"} {
		_, ok := logs.options(skipped)
		testutil.True(t, skipped+" is not read", !ok)
	}
}

func TestSiteLogsErrorsOnly(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	logs := newFakeLogs(map[string][]string{podA: {accessLine + "\n" + errorLine + "\n"}})

	var lines []ops.LogLine

	opts := ops.LogsOptions{Follow: false, Since: 0, Tail: 0, ErrorsOnly: true, Pods: sitePods(), Logs: logs}
	testutil.NoError(t, ops.SiteLogs(t.Context(), env, site, opts, collect(&lines)))
	testutil.DeepEqual(t, "only the error", lines, []ops.LogLine{{Pod: podA, Text: errorLine, Error: true}})
}

func TestSiteLogsCutsLongLines(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	long := strings.Repeat("x", ops.MaxLogLine+5)
	logs := newFakeLogs(map[string][]string{podA: {long + "\n"}})

	var lines []ops.LogLine

	opts := ops.LogsOptions{Follow: false, Since: 0, Tail: 0, ErrorsOnly: false, Pods: sitePods(), Logs: logs}
	testutil.NoError(t, ops.SiteLogs(t.Context(), env, site, opts, collect(&lines)))
	testutil.Equal(t, "pieces", len(lines), 2)
	testutil.Equal(t, "first piece", len(lines[0].Text), ops.MaxLogLine)
	testutil.Equal(t, "rest", lines[1].Text, "xxxxx")
}

func TestSiteLogsWithoutAStartedPod(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("shop")
	testutil.NoError(t, err)

	pending := kubetest.RunningPod("wp-staging", "shop", "shop-a")
	pending.Status.Phase = corev1.PodPending

	opts := ops.LogsOptions{
		Follow: false, Since: 0, Tail: 0, ErrorsOnly: false,
		Pods: kubetest.New("wp-staging", pending), Logs: newFakeLogs(nil),
	}
	err = ops.SiteLogs(t.Context(), env, site, opts, func(ops.LogLine) {})
	testutil.ErrorIs(t, err, ops.ErrNoLogPods)
}

// Without sources in the options, the environment's own cluster is read.
func TestSiteLogsFromTheEnvironment(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	env.Kube = kubetest.New("wp-staging", kubetest.RunningPod("wp-staging", "blog", podA))
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	var lines []ops.LogLine

	opts := ops.LogsOptions{} //nolint:exhaustruct_v5 // the zero value is the default
	testutil.NoError(t, ops.SiteLogs(t.Context(), env, site, opts, collect(&lines)))

	// The fake clientset answers every log request with this text.
	testutil.DeepEqual(t, "lines", lines, []ops.LogLine{{Pod: podA, Text: "fake logs", Error: false}})
}

// Following stops without an error when the caller ends the context.
func TestSiteLogsFollowEndsWithTheContext(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	logs := newFakeLogs(map[string][]string{podA: {errorLine + "\n"}})
	opts := ops.LogsOptions{Follow: true, Since: 0, Tail: 10, ErrorsOnly: true, Pods: sitePods(), Logs: logs}

	var got int

	err = ops.SiteLogs(ctx, env, site, opts, func(ops.LogLine) {
		got++

		cancel()
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "lines before the end", got, 1)
}
