package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/web"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// groupOperators may read the logs of staging, and nothing else.
const groupOperators = "operators"

// Log lines the fake site writes.
const (
	accessLine = `10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] "GET /?q=<script> HTTP/1.1" 200 512 "-" "curl/8"`
	errorLine  = "[Wed Dec 02 10:00:01 2026] [php:error] [pid 42] PHP Fatal error:  Uncaught Error"
)

// operator is of the operators group.
func operator() access.Identity {
	return access.Identity{
		Subject: "operator", Email: "operator@example.com", Name: "Operator Person", Groups: []string{groupOperators},
	}
}

// FollowLogs hands emit the fake's lines, only the errors when asked, then
// waits for ctx to end when the fake blocks, as a followed log does.
func (o *fakeOps) FollowLogs(
	ctx context.Context, env, site string, tail int64, errorsOnly bool, emit func(ops.LogLine),
) error {
	o.record("FollowLogs", env, site, strconv.FormatInt(tail, 10), strconv.FormatBool(errorsOnly))

	if o.logsErr != nil {
		return o.logsErr
	}

	for _, l := range o.logLines {
		if !errorsOnly || l.Error {
			emit(l)
		}
	}

	if o.block {
		<-ctx.Done()
	}

	return nil
}

// newLogsHarness is a harness whose blog writes an access line and an error.
func newLogsHarness(t *testing.T) *harness {
	t.Helper()

	h := newHarness(t)
	h.ops.logLines = []ops.LogLine{
		{Pod: "blog-0", Text: accessLine, Error: false},
		{Pod: "blog-0", Text: errorLine, Error: true},
	}

	return h
}

// Only logs opens the page: neither the editor's login nor the platform
// team's every other permission does, and the site page links to it only
// for people with logs.
func TestLogsNeedLogs(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)

	for _, id := range []access.Identity{editor(), platform()} {
		cookie, _ := h.as(id, "")

		page := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie)
		testutil.NotContains(t, id.Subject+" site page", page.Body.String(), `data-action="logs"`)

		w := h.request(http.MethodGet, "/sites/staging/blog/logs", nil, cookie)
		testutil.Equal(t, id.Subject+" logs page", w.Code, http.StatusForbidden)

		w = h.request(http.MethodGet, "/sites/staging/blog/logs/stream", nil, cookie)
		testutil.Equal(t, id.Subject+" logs stream", w.Code, http.StatusForbidden)
	}

	records := h.audit.all()
	testutil.Equal(t, "refused streams audited", len(records), 2)

	for _, rec := range records {
		testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
		testutil.Equal(t, "action", rec.Action, "logs")
	}

	testutil.Equal(t, "nothing read", len(h.ops.called("FollowLogs")), 0)
}

func TestLogsPage(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)
	cookie, _ := h.as(operator(), "")

	page := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie)
	testutil.Contains(t, "site page", page.Body.String(), `href="/sites/staging/blog/logs"`)

	w := h.request(http.MethodGet, "/sites/staging/blog/logs", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "page", w.Body.String(),
		"Logs of blog in staging", `sse-connect="/sites/staging/blog/logs/stream"`,
		`href="/sites/staging/blog/logs?errors=1"`, "personal data")
	testutil.Equal(t, "opening the page reads nothing", len(h.ops.called("FollowLogs")), 0)

	errs := h.request(http.MethodGet, "/sites/staging/blog/logs?errors=1", nil, cookie)
	testutil.Contains(t, "errors page", errs.Body.String(),
		`sse-connect="/sites/staging/blog/logs/stream?errors=1"`, "The errors the web server and PHP write")

	fa := h.sessions.signIn(operator(), "fa")
	testutil.Contains(t, "persian", h.request(http.MethodGet, "/sites/staging/blog/logs", nil, fa).Body.String(),
		"گزارش\u200cهای blog")
}

// The stream sends each line escaped, the errors marked, then one end event;
// opening it is audited, and no line reaches the audit log.
func TestLogsStreamIsAuditedWithoutTheLines(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)
	cookie, _ := h.as(operator(), "")

	w := h.request(http.MethodGet, "/sites/staging/blog/logs/stream", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Equal(t, "type", w.Header().Get("Content-Type"), "text/event-stream")
	testutil.Contains(t, "events", w.Body.String(),
		"event: start\ndata: <span></span>\n\n",
		"event: line\ndata: <span>10.0.0.1 - - [02/Dec/2026:10:00:00 +0000] &#34;GET /?q=&lt;script&gt;",
		`event: line`+"\n"+`data: <strong class="wf-page-log-error">[Wed Dec 02`,
		"event: end\n", "The log stopped")
	testutil.NotContains(t, "events", w.Body.String(), "<script>")

	testutil.DeepEqual(t, "read", h.ops.called("FollowLogs")[0].args, []string{"200", "false"})

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "logs")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "site", rec.Site, siteBlog)

	for _, r := range h.audit.all() {
		for _, part := range []string{"GET", "Fatal", "10.0.0.1"} {
			testutil.NotContains(t, "audit detail", r.Detail, part)
		}
	}
}

func TestLogsStreamErrorsOnly(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)
	cookie, _ := h.as(operator(), "")

	w := h.request(http.MethodGet, "/sites/staging/blog/logs/stream?errors=1", nil, cookie)
	testutil.Contains(t, "events", w.Body.String(), "PHP Fatal error")
	testutil.NotContains(t, "events", w.Body.String(), "curl/8")
	testutil.DeepEqual(t, "read", h.ops.called("FollowLogs")[0].args, []string{"200", recordedTrue})
	testutil.Equal(t, "audit detail", h.audit.finished(t).Detail, "errors only")
}

func TestLogsStreamFailures(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, text string
		err        error
	}{
		{"no pods", "no running pod", fmt.Errorf("blog: %w", ops.ErrNoLogPods)},
		{"cluster", "could not be read", errFake},
	} {
		h := newLogsHarness(t)
		h.ops.logsErr = tc.err
		cookie, _ := h.as(operator(), "")

		w := h.request(http.MethodGet, "/sites/staging/blog/logs/stream", nil, cookie)
		testutil.Contains(t, tc.name+" events", w.Body.String(), "event: end\n", tc.text, "wf-badge-bad")

		rec := h.audit.finished(t)
		testutil.Equal(t, tc.name+" result", rec.Result, audit.ResultFailed)
		testutil.Contains(t, tc.name+" detail", rec.Detail, tc.err.Error())
	}
}

func TestLogsStreamUnknownSite(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)
	cookie, _ := h.as(operator(), "")

	w := h.request(http.MethodGet, "/sites/staging/nope/logs/stream", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusNotFound)

	rec := h.audit.only(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
	testutil.Equal(t, "detail", rec.Detail, "unknown site")
}

// A followed log never ends by itself, so a stopping server ends it, and the
// end is still audited. The browser is still there, so it gets the end
// event, without which it would reconnect to the next server and show the
// last lines again.
func TestEndLogStreamsStopsAFollowedLog(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)
	h.ops.block = true
	cookie, _ := h.as(operator(), "")

	done := make(chan *httptest.ResponseRecorder)

	go func() {
		done <- h.request(http.MethodGet, "/sites/staging/blog/logs/stream", nil, cookie)
	}()

	h.server.EndLogStreams()

	w := <-done
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "events", w.Body.String(), "event: end\n", "wpfleet is restarting")
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultOK)
}

// A page left open on a busy site would grow until the browser slowed down,
// so the stream ends after web.MaxLogLines lines, with an end event that
// says to reload, and drops the lines that come after.
func TestLogsStreamStopsWhenThePageIsFull(t *testing.T) {
	t.Parallel()

	h := newLogsHarness(t)
	h.ops.block = true
	h.ops.logLines = make([]ops.LogLine, web.MaxLogLines+10)

	for i := range h.ops.logLines {
		h.ops.logLines[i] = ops.LogLine{Pod: h.ops.logLines[0].Pod, Text: "line " + strconv.Itoa(i), Error: false}
	}

	cookie, _ := h.as(operator(), "")

	w := h.request(http.MethodGet, "/sites/staging/blog/logs/stream", nil, cookie)
	body := w.Body.String()
	testutil.Equal(t, "lines", strings.Count(body, "event: line\n"), web.MaxLogLines)
	testutil.Contains(t, "events", body,
		"line "+strconv.Itoa(web.MaxLogLines-1)+"\n", "event: end\n", "stopped after "+strconv.Itoa(web.MaxLogLines)+" lines",
		"wf-badge-warn")
	testutil.NotContains(t, "events", body, "line "+strconv.Itoa(web.MaxLogLines)+"\n")
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultOK)
}
