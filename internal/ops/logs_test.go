package ops_test

import (
	"context"
	"errors"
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
	// fail makes a pod's read fail at once with its error.
	fail map[string]error
}

// podA and podB are the running pods of the fake blog.
const (
	podA = "blog-a"
	podB = "blog-b"
)

func newFakeLogs(pieces map[string][]string) *fakeLogs {
	return &fakeLogs{mu: sync.Mutex{}, pieces: pieces, asked: map[string]kube.LogOptions{}, fail: nil}
}

func (f *fakeLogs) PodLogs(ctx context.Context, pod, container string, opts kube.LogOptions, w io.Writer) error {
	f.mu.Lock()
	f.asked[pod+"/"+container] = opts
	pieces, failure := f.pieces[pod], f.fail[pod]
	f.mu.Unlock()

	if failure != nil {
		return failure
	}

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

// sitePods are blog's pods: two running, and one still pending, one evicted
// and a backup pod, which SiteLogs leaves out.
func sitePods() *kubetest.Fake {
	pending := kubetest.RunningPod("wp-staging", "blog", "blog-pending")
	pending.Status.Phase = corev1.PodPending

	evicted := kubetest.RunningPod("wp-staging", "blog", "blog-evicted")
	evicted.Status.Phase = corev1.PodFailed
	evicted.Status.Reason = "Evicted"

	backupPod := kubetest.RunningPod("wp-staging", "blog", "blog-backup-1")
	backupPod.Labels[kube.LabelComponent] = kube.ComponentBackup

	return kubetest.New("wp-staging",
		kubetest.RunningPod("wp-staging", "blog", podA), kubetest.RunningPod("wp-staging", "blog", podB),
		pending, evicted, backupPod, kubetest.RunningPod("wp-staging", "shop", "shop-a"))
}

func TestSiteLogsReadsEveryStartedPod(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	logs := newFakeLogs(map[string][]string{
		podA:     {accessLine[:10], accessLine[10:] + "\r\n" + errorLine + "\n"},
		podB: {"no line end"},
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
		{Pod: podB, Text: "no line end", Error: false},
	})

	asked, ok := logs.options(podA)
	testutil.True(t, "the WordPress container is read", ok)
	testutil.Equal(t, "options", asked, kube.LogOptions{
		Follow: false, Since: time.Hour, Tail: 100, SinceTime: time.Time{}, Timestamps: false,
	})

	for _, skipped := range []string{"blog-pending", "blog-evicted", "blog-backup-1", "shop-a"} {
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
	opts := ops.LogsOptions{Follow: true, Since: 0, Tail: 10, ErrorsOnly: false, Pods: sitePods(), Logs: logs}

	var got int

	err = ops.SiteLogs(ctx, env, site, opts, func(ops.LogLine) {
		got++

		cancel()
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "lines before the end", got, 1)
}

// A pod whose log cannot be read while the others are followed stops them,
// and its error is returned rather than lost when the caller stops.
func TestSiteLogsFollowStopsOnAFailingPod(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	logs := newFakeLogs(map[string][]string{podA: {accessLine + "\n"}})
	logs.fail = map[string]error{podB: errFakeLogs}

	opts := ops.LogsOptions{Follow: true, Since: 0, Tail: 0, ErrorsOnly: false, Pods: sitePods(), Logs: logs}
	err = ops.SiteLogs(t.Context(), env, site, opts, func(ops.LogLine) {})
	testutil.ErrorIs(t, err, errFakeLogs)
}

// A caller that stops before the pods are listed gets no error either.
func TestSiteLogsEndsQuietlyBeforeThePods(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	opts := ops.LogsOptions{
		Follow: true, Since: 0, Tail: 0, ErrorsOnly: false, Pods: cancelledPods{Pods: nil}, Logs: newFakeLogs(nil),
	}
	testutil.NoError(t, ops.SiteLogs(ctx, env, site, opts, func(ops.LogLine) {}))
}

// errFakeLogs is the error of a pod whose log the fake cannot read.
var errFakeLogs = errors.New("container not found")

// cancelledPods lists pods the way the API does once ctx ended; nothing
// else of it is used.
type cancelledPods struct {
	kube.Pods
}

func (cancelledPods) SitePods(ctx context.Context, _ string) ([]corev1.Pod, error) {
	return nil, fmt.Errorf("listing pods: %w", ctx.Err())
}

// stampedLine is a line the fake container wrote at a time.
type stampedLine struct {
	at   time.Time
	text string
}

// stampedLogs answers podA with its lines, each after its time when the
// times are asked for, from the second SinceTime names on as the API does.
// With Follow it then writes the lines that come later, and waits for ctx.
type stampedLogs struct {
	mu    sync.Mutex
	lines []stampedLine
	later []stampedLine
	asked []kube.LogOptions
}

func (f *stampedLogs) PodLogs(ctx context.Context, _, _ string, opts kube.LogOptions, w io.Writer) error {
	f.mu.Lock()
	f.asked = append(f.asked, opts)
	lines := slices.Clone(f.lines)

	if opts.Follow {
		lines = append(lines, f.later...)
	}
	f.mu.Unlock()

	from := opts.SinceTime.Truncate(time.Second)

	for _, l := range lines {
		if l.at.Before(from) {
			continue
		}

		text := l.text
		if opts.Timestamps {
			text = l.at.Format(time.RFC3339Nano) + " " + text
		}

		_, err := io.WriteString(w, text+"\n")
		if err != nil {
			return fmt.Errorf("writing: %w", err)
		}
	}

	if opts.Follow {
		<-ctx.Done()
	}

	return nil
}

// busyLog is a log whose last errors are followed by many access lines, as
// on a site with traffic.
func busyLog() []stampedLine {
	at := time.Date(2026, time.December, 2, 10, 0, 0, 0, time.UTC)
	lines := make([]stampedLine, 0, 303)
	lines = append(lines,
		stampedLine{at: at, text: errorLine + " one"},
		stampedLine{at: at.Add(time.Millisecond), text: errorLine + " two"},
		stampedLine{at: at.Add(2 * time.Millisecond), text: errorLine + " three"},
	)

	for i := range 300 {
		lines = append(lines, stampedLine{at: at.Add(time.Duration(10+i) * time.Millisecond), text: accessLine})
	}

	return lines
}

// With errors only, Tail counts errors: the last ones are found however
// many access lines came after them.
func TestSiteLogsLastErrors(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	logs := &stampedLogs{mu: sync.Mutex{}, lines: busyLog(), later: nil, asked: nil}
	pods := kubetest.New("wp-staging", kubetest.RunningPod("wp-staging", "blog", podA))

	var lines []ops.LogLine

	opts := ops.LogsOptions{Follow: false, Since: time.Hour, Tail: 2, ErrorsOnly: true, Pods: pods, Logs: logs}
	testutil.NoError(t, ops.SiteLogs(t.Context(), env, site, opts, collect(&lines)))
	testutil.DeepEqual(t, "the last two errors", lines, []ops.LogLine{
		{Pod: podA, Text: errorLine + " two", Error: true},
		{Pod: podA, Text: errorLine + " three", Error: true},
	})
	testutil.DeepEqual(t, "asked", logs.asked, []kube.LogOptions{
		{Follow: false, Since: time.Hour, Tail: 0, SinceTime: time.Time{}, Timestamps: true},
	})
}

// Following after the last errors starts where the first read ended: the
// lines of the same second that the API sends again are not sent twice.
func TestSiteLogsLastErrorsFollowed(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())
	site, err := env.Site("blog")
	testutil.NoError(t, err)

	lines := busyLog()
	last := lines[len(lines)-1].at
	logs := &stampedLogs{
		mu: sync.Mutex{}, lines: lines,
		later: []stampedLine{{at: last.Add(time.Millisecond), text: errorLine + " new"}}, asked: nil,
	}
	pods := kubetest.New("wp-staging", kubetest.RunningPod("wp-staging", "blog", podA))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var got []string

	opts := ops.LogsOptions{Follow: true, Since: 0, Tail: 1, ErrorsOnly: true, Pods: pods, Logs: logs}
	err = ops.SiteLogs(ctx, env, site, opts, func(l ops.LogLine) {
		got = append(got, l.Text)

		if strings.HasSuffix(l.Text, " new") {
			cancel()
		}
	})
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "each error once", got, []string{errorLine + " three", errorLine + " new"})

	logs.mu.Lock()
	defer logs.mu.Unlock()

	testutil.Equal(t, "reads", len(logs.asked), 2)
	testutil.Equal(t, "followed from the last line", logs.asked[1].SinceTime, last)
}
