package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/domain/sitelog"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
)

// ErrNoLogPods is returned by SiteLogs for a site none of whose pods has
// started its WordPress container, so there is no log to read.
var ErrNoLogPods = errors.New("no pod of the site has started")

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
	// Tail reads only the last Tail lines of each pod; zero reads them all.
	Tail int64
	// ErrorsOnly passes on only the lines that are errors.
	ErrorsOnly bool
	// Pods finds the site's pods; nil uses the environment's cluster.
	Pods kube.Pods
	// Logs reads them; nil uses the environment's cluster.
	Logs kube.Logs
}

// SiteLogs reads the log of the WordPress container of every pod of the site
// that has started, backup pods left out: Apache's access and error logs and
// what PHP writes, as the official image sends them to the container's
// output. It hands every line to emit, from one goroutine at a time; with
// several pods their lines interleave as they come, each naming its pod.
// Following ends without an error when ctx ends, since that is how a caller
// stops it.
func SiteLogs(ctx context.Context, env *Env, site fleet.Site, opts LogsOptions, emit func(LogLine)) error {
	pods, logs, err := logSources(env, opts)
	if err != nil {
		return err
	}

	list, err := pods.SitePods(ctx, site.Name)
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

	read := kube.LogOptions{Follow: opts.Follow, Since: opts.Since, Tail: opts.Tail}
	errs := make([]error, len(list))

	var wg sync.WaitGroup

	for i, p := range list {
		wg.Go(func() {
			w := newLineWriter(func(text string) {
				send(LogLine{Pod: p.Name, Text: text, Error: sitelog.IsError(text)})
			})

			errs[i] = logs.PodLogs(ctx, p.Name, kube.WordPressContainer, read, w)

			w.flush()
		})
	}

	wg.Wait()

	// Following ends when ctx does, and the readers' errors then only say so.
	select {
	case <-ctx.Done():
		return nil
	default:
		return errors.Join(errs...)
	}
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

// hasLog reports whether a pod has a WordPress container that has started,
// so the API has a log to give: a pod still pending has none yet.
func hasLog(p corev1.Pod) bool {
	if p.Status.Phase == corev1.PodPending || p.Status.Phase == corev1.PodUnknown || p.Status.Phase == "" {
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
