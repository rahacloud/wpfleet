package web_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// healthPath is blog's health fragment in staging.
const healthPath = "/sites/staging/blog/health"

// phaseRunning is the phase of a running pod.
const phaseRunning = "Running"

// fakeHealth is what the fake operations answer about a site's health and
// its restart.
type fakeHealth struct {
	health     ops.Health
	healthErr  error
	restart    ops.RestartResult
	restartErr error
}

// newFakeHealth is a site with one pod that answers after it ran out of
// memory, one that crashes, a warning about the second, and a restart that
// brings up one new pod.
func newFakeHealth() *fakeHealth {
	at := testNow.Add(-time.Hour)
	wordpress := func(usage string) ops.ContainerHealth {
		return ops.ContainerHealth{
			Name: "wordpress", Ready: true, Restarts: 0,
			CPU:    ops.Resource{Usage: usage, Request: "100m", Limit: ""},
			Memory: ops.Resource{Usage: "300Mi", Request: "256Mi", Limit: "512Mi"},
		}
	}

	return &fakeHealth{
		health: ops.Health{
			Site: siteBlog, Env: envStaging, Namespace: "wp-staging", State: ops.SiteDegraded, Metrics: true,
			MetricsError: "", EventsError: "",
			Pods: []ops.PodHealth{
				{
					Name: "blog-abc-1", Node: "node-a", Phase: phaseRunning, Ready: true, State: ops.PodReady, Reason: "",
					Message: "", Restarts: 1, Created: at, Containers: []ops.ContainerHealth{wordpress("25m")},
					LastTermination: &ops.Termination{
						Container: "wordpress", Reason: "OOMKilled", ExitCode: 137, At: testNow.Add(-10 * time.Minute),
					},
				},
				{
					Name: "blog-abc-2", Node: "", Phase: phaseRunning, Ready: false, State: ops.PodCrashing,
					Reason: "CrashLoopBackOff", Message: "back-off 5m0s restarting failed container", Restarts: 6,
					Created: at, Containers: []ops.ContainerHealth{wordpress("")}, LastTermination: nil,
				},
			},
			Events: []ops.HealthEvent{{
				Time: testNow.Add(-2 * time.Minute), Kind: "Pod", Name: "blog-abc-2", Reason: "BackOff",
				Message: "Back-off restarting failed container wordpress", Count: 12,
			}},
		},
		healthErr: nil,
		restart: ops.RestartResult{
			Deployment: siteBlog, RestartedAt: testNow, Pods: []string{"blog-def-1"}, Took: time.Minute,
		},
		restartErr: nil,
	}
}

func (o *fakeOps) Health(_ context.Context, env, site string) (ops.Health, error) {
	o.record("Health", env, site)

	return o.health.health, o.health.healthErr
}

func (o *fakeOps) Restart(_ context.Context, env, site string, progress ops.Progress) (ops.RestartResult, error) {
	o.record("Restart", env, site)
	progress(ops.Event{
		Kind: ops.EventLog, Env: env, Site: site, Job: "", Namespace: "", Text: "deployment blog restarted\n",
	})

	return o.health.restart, o.health.restartErr
}

func TestHealthSection(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)

	// An editor with view sees the health but cannot restart.
	cookie, _ := h.as(editor(), "")
	page := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.Contains(t, "editor page", page, "Health", `hx-get="/sites/staging/blog/health"`,
		`hx-trigger="load, every 10s"`)
	testutil.NotContains(t, "no restart", page, "/restart")

	fragment := h.request(http.MethodGet, healthPath, nil, cookie).Body.String()
	testutil.Contains(t, "fragment", fragment,
		"Partly running: some copies of the site do not answer.",
		"blog-abc-1", "Running and answering", "uses 25m", "requests 100m", "no limit",
		"uses 300Mi", "requests 256Mi", "limit 512Mi", "Ran out of memory and was stopped, 10 minutes ago",
		"blog-abc-2", "Crashing: it keeps stopping", "CrashLoopBackOff", "back-off 5m0s restarting failed container",
		"not placed yet",
		"Recent warnings from the cluster", "Pod/blog-abc-2", "BackOff", "12 times",
		"Back-off restarting failed container wordpress")

	cookie, _ = h.as(maintainer(), "")
	page = h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.Contains(t, "maintainer page", page, `action="/sites/staging/blog/restart"`, "Restart the site")

	fa := h.request(http.MethodGet, healthPath, nil, h.sessions.signIn(maintainer(), "fa")).Body.String()
	testutil.Contains(t, "Persian", fa, "هشدارهای اخیر کلاستر", "حافظه\u200cاش تمام شد و متوقف شد", "۱۲ بار")

	// Production is not the editor's to see.
	cookie, _ = h.as(editor(), "")
	w := h.request(http.MethodGet, "/sites/production/blog/health", nil, cookie)
	testutil.Equal(t, "forbidden", w.Code, http.StatusForbidden)
}

func TestHealthFragmentDegrades(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, _ := h.as(maintainer(), "")

	h.ops.health.health.Metrics = false
	h.ops.health.health.MetricsError = "the server could not find the requested resource"
	h.ops.health.health.EventsError = "events is forbidden"
	h.ops.health.health.Pods[0].Containers[0].CPU.Usage = ""

	fragment := h.request(http.MethodGet, healthPath, nil, cookie).Body.String()
	testutil.Contains(t, "degraded", fragment,
		"Current CPU and memory use is unavailable", "requests 100m",
		"The cluster&#39;s warnings could not be read right now.")
	testutil.NotContains(t, "no usage", fragment, "uses ")

	h.ops.health.healthErr = errFake
	w := h.request(http.MethodGet, healthPath, nil, cookie)
	testutil.Equal(t, "still 200", w.Code, http.StatusOK)
	testutil.Contains(t, "failed", w.Body.String(), "The site&#39;s health could not be read right now.")
}

func TestRestart(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)

	cookie, csrf := h.as(editor(), "")
	w := h.request(http.MethodPost, "/sites/staging/blog/restart", form(csrf), cookie)
	testutil.Equal(t, "editor", w.Code, http.StatusForbidden)
	testutil.Equal(t, "denied", h.audit.only(t).Result, audit.ResultDenied)

	h = newMaintHarness(t)
	cookie, csrf = h.as(maintainer(), "")
	w = h.request(http.MethodPost, "/sites/staging/blog/restart", form(csrf), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	task := w.Header().Get("Location")
	testutil.Contains(t, "task page", h.request(http.MethodGet, task, nil, cookie).Body.String(),
		"Restarting blog in staging")

	events := h.events(task, cookie).Body.String()
	testutil.Contains(t, "events", events, "Restarting the site and waiting until it answers…",
		"deployment blog restarted", "The site is restarted and answering again.")

	h.wait()

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "restart")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "detail", rec.Detail, "deployment blog restarted at 2026-11-27T12:00:00Z, ready: blog-def-1")
}

func TestRestartFails(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	h.ops.health.restartErr = ops.ErrPaused
	// A refused restart patched nothing, so its result has no time.
	h.ops.health.restart = ops.RestartResult{Deployment: siteBlog, RestartedAt: time.Time{}, Pods: nil, Took: 0}
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/restart", form(csrf), cookie)
	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "The restart did not finish.")

	h.wait()

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Equal(t, "detail", rec.Detail, "deployment blog: "+ops.ErrPaused.Error())

	// A restore holds the site: the restart waits for it.
	release, err := h.locks.TryLock(envStaging, siteBlog, "restore")
	testutil.NoError(t, err)

	defer release()

	w = h.request(http.MethodPost, "/sites/staging/blog/restart", form(csrf), cookie)
	testutil.Equal(t, "busy", w.Code, http.StatusConflict)
}
