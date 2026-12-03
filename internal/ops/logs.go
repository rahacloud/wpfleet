package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/domain/sitelog"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
)

// ErrNoLogPods is returned by SiteLogs for a site none of whose pods is
// running, so there is no log to read.
var ErrNoLogPods = errors.New("no pod of the site is running")

// ErrNoLogReader is returned by SiteLogs when the environment's cluster
// client cannot read logs.
var ErrNoLogReader = errors.New("this cluster client cannot read logs")

// maxLogLine is the longest line SiteLogs keeps before it passes the line on
// unfinished, so a container that never writes a line end cannot fill the
// memory.
const maxLogLine = 64 << 10

// LogLine is one line of a site's log.
type LogLine struct {
	// Pod is the pod that wrote the line.
	Pod string `json:"pod"`
	// Text is the line, without its line end.
	Text string `json:"text"`
	// Error says the line is an error, as sitelog.IsError decides.
	Error bool `json:"error"`
}

// LogsOptions select what SiteLogs reads. The zero value reads the whole
// log of every pod once, from the environment's own cluster.
type LogsOptions struct {
	// Follow keeps reading as the pods write, until they end or ctx does.
	Follow bool
	// Since reads only what was written in this long before now; zero reads
	// from the start.
	Since time.Duration
	// Tail reads only the last Tail lines of each pod, or with ErrorsOnly
	// the last Tail errors; zero reads them all.
	Tail int64
	// ErrorsOnly passes on only the lines that are errors.
	ErrorsOnly bool
	// Pods finds the site's pods; nil uses the environment's cluster.
	Pods kube.Pods
	// Logs reads them; nil uses the environment's cluster.
	Logs kube.Logs
}

// SiteLogs reads the log of the WordPress container of every running pod of
// the site, backup pods left out: Apache's access and error logs and what
// PHP writes, as the official image sends them to the container's output.
// It hands every line to emit, from one goroutine at a time; with several
// pods their lines interleave as they come, each naming its pod. With
// ErrorsOnly and a Tail, the whole log of each pod is read to find its last
// Tail errors, since the last Tail lines of a busy site hold none. When
// following, a pod whose log cannot be read stops the others and its error
// is returned. SiteLogs ends without an error when ctx ends, since that is
// how a caller stops it.
func SiteLogs(ctx context.Context, env *Env, site fleet.Site, opts LogsOptions, emit func(LogLine)) error {
	err := siteLogs(ctx, env, site, opts, emit)
	if ctx.Err() != nil {
		return nil //nolint:nilerr // whatever failed after ctx ended only says that it did, and that is how a caller stops
	}

	return err
}

// siteLogs is SiteLogs without the rule for an ended ctx.
func siteLogs(parent context.Context, env *Env, site fleet.Site, opts LogsOptions, emit func(LogLine)) error {
	pods, logs, err := logSources(env, opts)
	if err != nil {
		return err
	}

	list, err := pods.SitePods(parent, site.Name)
	if err != nil {
		return err
	}

	list = slices.DeleteFunc(list, func(p corev1.Pod) bool { return !hasLog(p) })
	if len(list) == 0 {
		return fmt.Errorf("%s in %s: %w", site.Name, env.Env.Namespace, ErrNoLogPods)
	}

	var mu sync.Mutex

	send := func(l LogLine) {
		if opts.ErrorsOnly && !l.Error {
			return
		}

		mu.Lock()
		defer mu.Unlock()

		emit(l)
	}

	// A pod that fails while the others follow would otherwise go unheard
	// until the caller stops, so it stops the others.
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	errs := make([]error, len(list))

	var wg sync.WaitGroup

	for i, p := range list {
		wg.Go(func() {
			err := readPod(ctx, logs, p.Name, opts, send)
			if err == nil || ctx.Err() != nil {
				return // a reader stopped by another pod's failure has nothing to add
			}

			errs[i] = err

			if opts.Follow {
				cancel()
			}
		})
	}

	wg.Wait()

	return errors.Join(errs...)
}

// readPod reads one pod's log as opts select and sends its lines.
func readPod(ctx context.Context, logs kube.Logs, pod string, opts LogsOptions, send func(LogLine)) error {
	line := func(text string) {
		send(LogLine{Pod: pod, Text: text, Error: sitelog.IsError(text)})
	}

	if opts.ErrorsOnly && opts.Tail > 0 {
		return readLastErrors(ctx, logs, pod, opts, line)
	}

	read := kube.LogOptions{
		Follow: opts.Follow, Since: opts.Since, Tail: opts.Tail, SinceTime: time.Time{}, Timestamps: false,
	}

	return copyLines(ctx, logs, pod, read, line)
}

// readLastErrors sends the last opts.Tail errors of a pod's log, then with
// Follow the new lines. The API's tail counts lines, not errors, so the
// whole log is read once with the times the lines were written, and the
// followed read starts from the last of those times and drops what the
// first read already saw.
func readLastErrors(ctx context.Context, logs kube.Logs, pod string, opts LogsOptions, line func(string)) error {
	started := time.Now()

	last, seen, err := lastErrors(ctx, logs, pod, opts)
	if err != nil {
		return err
	}

	for _, text := range last {
		line(text)
	}

	if !opts.Follow {
		return nil
	}

	from := seen
	if from.IsZero() {
		from = started
	}

	// The API starts at a whole second, so the lines up to seen come again;
	// a piece of a cut line has no time and goes with the line it belongs to.
	caughtUp := seen.IsZero()
	follow := kube.LogOptions{Follow: true, Since: 0, Tail: 0, SinceTime: from, Timestamps: true}

	return copyLines(ctx, logs, pod, follow, func(stamped string) {
		at, text := splitTimestamp(stamped)
		if !caughtUp && at.After(seen) {
			caughtUp = true
		}

		if caughtUp {
			line(text)
		}
	})
}

// lastErrors reads a pod's whole log, from opts.Since, and returns its last
// opts.Tail errors and the time of its last line, zero when it has none.
func lastErrors(ctx context.Context, logs kube.Logs, pod string, opts LogsOptions) ([]string, time.Time, error) {
	var (
		last []string
		seen time.Time
	)

	whole := kube.LogOptions{Follow: false, Since: opts.Since, Tail: 0, SinceTime: time.Time{}, Timestamps: true}

	err := copyLines(ctx, logs, pod, whole, func(stamped string) {
		at, text := splitTimestamp(stamped)
		if !at.IsZero() {
			seen = at
		}

		if sitelog.IsError(text) {
			last = append(last, text)
			if int64(len(last)) > opts.Tail {
				last = last[1:]
			}
		}
	})

	return last, seen, err
}

// copyLines reads a pod's WordPress container as read selects and hands
// line every line of it.
func copyLines(ctx context.Context, logs kube.Logs, pod string, read kube.LogOptions, line func(string)) error {
	w := newLineWriter(line)
	err := logs.PodLogs(ctx, pod, kube.WordPressContainer, read, w)

	w.flush()

	return err
}

// splitTimestamp splits the time the API puts before a line from the line.
// A line without one, such as the rest of a cut line, has the zero time.
func splitTimestamp(stamped string) (time.Time, string) {
	stamp, text, ok := strings.Cut(stamped, " ")
	if !ok {
		return time.Time{}, stamped
	}

	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return time.Time{}, stamped
	}

	return at, text
}

// logSources are the pods and logs SiteLogs reads: the options', else the
// environment's cluster.
//
//nolint:ireturn // the sources are fakes in tests, so the caller gets the interfaces
func logSources(env *Env, opts LogsOptions) (kube.Pods, kube.Logs, error) {
	pods, logs := opts.Pods, opts.Logs

	if pods == nil {
		pods = env.Kube
	}

	if logs == nil {
		l, ok := env.Kube.(kube.Logs)
		if !ok {
			return nil, nil, fmt.Errorf("environment %s: %w", env.Env.Name, ErrNoLogReader)
		}

		logs = l
	}

	return pods, logs, nil
}

// hasLog reports whether a pod is running a WordPress container, so the API
// has a log to give: a pod still pending has none yet, and one that failed,
// such as an evicted pod, has usually lost its container and its log with
// it.
func hasLog(p corev1.Pod) bool {
	if p.Status.Phase != corev1.PodRunning {
		return false
	}

	return slices.ContainsFunc(p.Spec.Containers, func(c corev1.Container) bool {
		return c.Name == kube.WordPressContainer
	})
}

// lineWriter cuts what is written to it into lines. It is used by one
// goroutine at a time.
type lineWriter struct {
	buf  []byte
	line func(string)
}

// newLineWriter is a writer that calls line with every line written to it.
func newLineWriter(line func(string)) *lineWriter {
	return &lineWriter{buf: nil, line: line}
}

// Write passes on every whole line in b, keeping the rest for the next
// write. A line longer than maxLogLine is passed on in pieces.
func (w *lineWriter) Write(b []byte) (int, error) {
	w.buf = append(w.buf, b...)

	for {
		i := bytes.IndexByte(w.buf, '\n')

		switch {
		case i >= 0 && i <= maxLogLine:
			w.line(string(bytes.TrimSuffix(w.buf[:i], []byte{'\r'})))
			w.buf = w.buf[i+1:]
		case len(w.buf) > maxLogLine:
			w.line(string(w.buf[:maxLogLine]))
			w.buf = w.buf[maxLogLine:]
		default:
			return len(b), nil
		}
	}
}

// flush passes on what is left after the last line end.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.line(string(bytes.TrimSuffix(w.buf, []byte{'\r'})))
		w.buf = nil
	}
}
