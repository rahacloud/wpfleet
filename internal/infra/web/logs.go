package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// logTail is how many of each pod's last lines the logs page starts with,
// before it follows the new ones.
const logTail = 200

// The SSE event names of the logs page.
const (
	eventLogStart = "start"
	eventLogLine  = "line"
	eventLogEnd   = "end"
)

// errorsParam is the query parameter that keeps only the errors.
const errorsParam = "errors"

// LogReader follows the logs of a site's pods; FleetOps implements it.
type LogReader interface {
	// FollowLogs hands emit the last tail lines of each of the site's pods,
	// only the errors when errorsOnly, then the new lines as they come,
	// until the pods end or ctx does.
	FollowLogs(ctx context.Context, env, site string, tail int64, errorsOnly bool, emit func(ops.LogLine)) error
}

// FollowLogs follows a site's logs in the fleet as it is now.
func (o FleetOps) FollowLogs(
	ctx context.Context, env, site string, tail int64, errorsOnly bool, emit func(ops.LogLine),
) error {
	e, s, err := o.site(env, site)
	if err != nil {
		return err
	}

	opts := ops.LogsOptions{Follow: true, Since: 0, Tail: tail, ErrorsOnly: errorsOnly, Pods: nil, Logs: nil}

	return ops.SiteLogs(ctx, e, s, opts, emit)
}

// EndLogStreams ends every followed log, so a stopping server does not wait
// for logs pages that would stay open for ever. serve registers it to run
// when the UI's listener shuts down.
func (s *Server) EndLogStreams() {
	s.endLogStreams()
}

// logsPage renders the logs page of a site, for people with logs. The page
// holds no line itself: they come over logsStream, which is audited.
func (s *Server) logsPage(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")
	if !s.allows(sessionOf(c), env, site, access.Logs) {
		return echo.ErrForbidden
	}

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	l := s.lang(c)
	errorsOnly := c.QueryParam(errorsParam) == "1"
	path := ui.ActionPath(env, site, "logs")
	view := ui.LogsView{
		Env: env, Site: site, EnvLabel: s.envLabels(l).of(env), Tail: logTail, ErrorsOnly: errorsOnly,
		AllURL: path, ErrorsURL: path + "?" + errorsParam + "=1", StreamURL: path + "/stream",
	}

	if errorsOnly {
		view.StreamURL += "?" + errorsParam + "=1"
	}

	return render(c, http.StatusOK, ui.LogsPage(s.page(c, l.T(i18n.LogsTitle, site, view.EnvLabel)), view))
}

// logsStream follows a site's logs as server-sent events: a start event that
// empties the page's lines, each line as it comes, then one end event that
// says why the stream stopped, after which the page does not reconnect.
// Reading the logs is audited like an action that runs in the background,
// started when the stream opens and ok or failed when it ends, since the
// lines can hold personal data; a refusal is audited as denied.
func (s *Server) logsStream(c *echo.Context) error {
	t := target{sess: sessionOf(c), env: c.Param("env"), site: c.Param("site"), action: ui.ActionLogs}
	ctx := c.Request().Context()

	if !s.allows(t.sess, t.env, t.site, access.Logs) {
		s.auditTarget(ctx, t, audit.ResultDenied, "no "+string(access.Logs)+" permission")

		return echo.ErrForbidden
	}

	ok, err := s.siteExists(t.env, t.site)
	if err != nil {
		s.auditTarget(ctx, t, audit.ResultFailed, joinDetail("reading the fleet", err.Error()))

		return err
	}

	if !ok {
		s.auditTarget(ctx, t, audit.ResultDenied, "unknown site")

		return echo.ErrNotFound
	}

	errorsOnly := c.QueryParam(errorsParam) == "1"

	detail := ""
	if errorsOnly {
		detail = "errors only"
	}

	started := s.record(t.sess, t.action, t.env, t.site)
	started.Result, started.Detail = audit.ResultStarted, detail
	s.audit(ctx, started)

	err = s.followLogs(c, t, errorsOnly)

	rec := s.record(t.sess, t.action, t.env, t.site)
	rec.Result, rec.Detail = audit.ResultOK, detail

	if err != nil {
		rec.Result, rec.Detail = audit.ResultFailed, joinDetail(detail, err.Error())
	}

	s.audit(context.WithoutCancel(ctx), rec)

	return nil
}

// followLogs streams the start event, the lines and the end event, and
// returns the error that stopped the logs from being read; a browser that
// went away or a server that stops is not one. A stopping server still
// sends the end, so the page does not reconnect to the next one.
func (s *Server) followLogs(c *echo.Context, t target, errorsOnly bool) error {
	ctx, cancel := context.WithCancel(c.Request().Context())
	defer cancel()

	stop := context.AfterFunc(s.logStreams, cancel)
	defer stop()

	l := s.lang(c)
	w := newEventWriter(ctx, c.Response())

	// A browser that reconnects after a cut gets the last lines again, so
	// they replace what the page shows rather than repeat under it.
	w.event(eventLogStart, ui.LogsStart())

	keepAliveDone := make(chan struct{})

	go func() {
		defer close(keepAliveDone)

		w.keepAlive(ctx)
	}()

	err := s.deps.Ops.FollowLogs(ctx, t.env, t.site, logTail, errorsOnly, func(line ops.LogLine) {
		w.event(eventLogLine, ui.LogLine(line.Text, line.Error))
	})

	// Whether the browser went away or the server stops is read before the
	// keep-alive is stopped, since stopping it ends ctx as well.
	gone, stopping := ctx.Err() != nil, s.logStreams.Err() != nil

	cancel()
	<-keepAliveDone

	text, bad := l.T(i18n.LogsEnded), false

	switch {
	case err == nil && stopping:
		// The browser is still there, and without an end it would reconnect
		// to the next server on its own.
		text = l.T(i18n.LogsServerStopped)
	case err == nil && gone:
		return nil // the browser went away; there is nobody to tell
	case errors.Is(err, ops.ErrNoLogPods):
		text, bad = l.T(i18n.LogsNoPods), true
	case err != nil:
		s.log.WarnContext(ctx, "reading a site's logs", "env", t.env, "site", t.site, "error", err)

		text, bad = l.T(i18n.LogsUnavailable), true
	}

	w.end(eventLogEnd, ui.LogsEnd(l, text, bad))

	return err
}

// eventWriter writes server-sent events to one response from several
// goroutines: the lines and the keep-alive comments.
type eventWriter struct {
	mu     sync.Mutex
	ctx    context.Context //nolint:containedctx // the components of one stream render under its request
	w      http.ResponseWriter
	rc     *http.ResponseController
	broken bool
}

// newEventWriter starts the event stream on w.
func newEventWriter(ctx context.Context, w http.ResponseWriter) *eventWriter {
	rc := http.NewResponseController(w)

	// A server-wide write timeout would cut a followed log.
	_ = rc.SetWriteDeadline(time.Time{})

	h := w.Header()
	h.Set(echo.HeaderContentType, "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()

	return &eventWriter{mu: sync.Mutex{}, ctx: ctx, w: w, rc: rc, broken: false}
}

// event writes one event and flushes it, unless the stream's context ended.
// After a write failed, because the browser went away, it writes nothing
// more.
func (e *eventWriter) event(name string, comp templ.Component) {
	e.write(e.ctx, name, comp)
}

// end writes the last event, also after the stream's context ended.
func (e *eventWriter) end(name string, comp templ.Component) {
	e.write(context.WithoutCancel(e.ctx), name, comp)
}

// write writes an event under ctx.
func (e *eventWriter) write(ctx context.Context, name string, comp templ.Component) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// A line that comes after the stream's context ended is not sent; it
	// must not mark the stream broken either, or the end event would be
	// lost with it.
	if e.broken || ctx.Err() != nil {
		return
	}

	err := writeEvent(ctx, e.w, name, comp)
	if err != nil {
		// An event cut off by its context ending was rendered into a
		// buffer and never written, so only a failure without that is a
		// broken stream.
		e.broken = ctx.Err() == nil

		return
	}

	_ = e.rc.Flush()
}

// keepAlive writes a comment every keepAlive until ctx ends, so proxies do
// not close a quiet stream.
func (e *eventWriter) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(keepAlive)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.comment()
		}
	}
}

// comment writes a keep-alive comment.
func (e *eventWriter) comment() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.broken {
		return
	}

	_, err := fmt.Fprint(e.w, ": keep-alive\n\n")
	if err != nil {
		e.broken = true

		return
	}

	_ = e.rc.Flush()
}
