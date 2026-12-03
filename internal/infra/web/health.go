package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// FleetHealth reads how a site is doing and restarts its pods.
type FleetHealth interface {
	// Health reads the site's pods, their usage and the cluster's recent
	// warnings about them.
	Health(ctx context.Context, env, site string) (ops.Health, error)
	// Restart replaces the site's pods as kubectl rollout restart does and
	// waits until the new ones are ready.
	Restart(ctx context.Context, env, site string, progress ops.Progress) (ops.RestartResult, error)
}

// healthRoutes registers the health fragment and the restart of a site.
func (s *Server) healthRoutes(site *echo.Group) {
	site.GET("/health", s.healthFragment)
	site.POST("/restart", s.restart)
}

// healthFragment is the health section of a site's page, for everyone who
// may view the site; the page loads it again every ten seconds. Pods that
// cannot be read show as such; missing metrics or events only leave their
// part out.
func (s *Server) healthFragment(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	h, err := s.deps.Ops.Health(ctx, env, site)
	if err != nil {
		s.log.WarnContext(ctx, "reading a site's health", "env", env, "site", site, "error", err)

		//nolint:exhaustruct_v5 // a failed read shows nothing else
		return render(c, http.StatusOK, ui.HealthFragment(s.lang(c), ui.HealthView{Now: s.now(), Failed: true}))
	}

	if h.MetricsError != "" {
		s.log.DebugContext(ctx, "reading a site's metrics", "env", env, "site", site, "error", h.MetricsError)
	}

	if h.EventsError != "" {
		s.log.WarnContext(ctx, "reading a site's events", "env", env, "site", site, "error", h.EventsError)
	}

	return render(c, http.StatusOK, ui.HealthFragment(s.lang(c), healthView(h, s.now())))
}

// siteStates are the site states the UI says, by the operations' names.
//
//nolint:gochecknoglobals // a fixed table
var siteStates = map[ops.SiteState]ui.SiteState{
	ops.SiteHealthy:  ui.SiteRunning,
	ops.SiteDegraded: ui.SitePartly,
	ops.SiteDown:     ui.SiteNotAnswering,
	ops.SiteNoPods:   ui.SiteNotRunning,
}

// podStates are the pod states the UI says, by the operations' names.
//
//nolint:gochecknoglobals // a fixed table
var podStates = map[ops.PodState]ui.PodState{
	ops.PodReady:         ui.PodReady,
	ops.PodNotReady:      ui.PodNotReady,
	ops.PodStarting:      ui.PodStarting,
	ops.PodCrashing:      ui.PodCrashing,
	ops.PodImageError:    ui.PodImageError,
	ops.PodConfigError:   ui.PodConfigError,
	ops.PodUnschedulable: ui.PodUnschedulable,
	ops.PodFailed:        ui.PodFailed,
	ops.PodCompleted:     ui.PodCompleted,
	ops.PodStopping:      ui.PodStopping,
}

// healthView turns a site's health into the fragment's view.
func healthView(h ops.Health, now time.Time) ui.HealthView {
	view := ui.HealthView{
		Now: now, Failed: false, State: siteStates[h.State], Pods: nil, Metrics: h.Metrics, Events: nil,
		EventsFailed: h.EventsError != "",
	}

	for _, p := range h.Pods {
		pod := ui.PodView{
			Name: p.Name, Node: p.Node, State: podStates[p.State], Reason: p.Reason, Message: p.Message,
			Restarts: int(p.Restarts), Created: p.Created, LastStop: nil, Containers: nil,
		}

		if t := p.LastTermination; t != nil {
			pod.LastStop = &ui.StopView{Reason: t.Reason, ExitCode: int(t.ExitCode), At: t.At}
		}

		for _, c := range p.Containers {
			pod.Containers = append(pod.Containers, ui.ContainerView{
				Name:   c.Name,
				CPU:    ui.ResourceView{Usage: c.CPU.Usage, Request: c.CPU.Request, Limit: c.CPU.Limit},
				Memory: ui.ResourceView{Usage: c.Memory.Usage, Request: c.Memory.Request, Limit: c.Memory.Limit},
			})
		}

		view.Pods = append(view.Pods, pod)
	}

	for _, e := range h.Events {
		view.Events = append(view.Events, ui.EventView{
			Time: e.Time, Object: e.Kind + "/" + e.Name, Reason: e.Reason, Message: e.Message, Count: int(e.Count),
		})
	}

	return view
}

// restart replaces the site's pods and waits until the new ones answer, as
// a task under the site's lock. It needs maintain: like a cache flush, it
// fixes a site without changing what it runs.
func (s *Server) restart(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionRestart, access.Maintain)
	if !ok {
		return err
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		step := say(i18n.RestartingSite)
		tk.lineFor(step, step)

		res, err := s.deps.Ops.Restart(ctx, t.env, t.site, tk.progress())

		// A restart that failed before its patch has no time, and one that
		// failed before it knew the site's Deployment names none either.
		detail := ""
		if res.Deployment != "" {
			detail = "deployment " + res.Deployment
		}

		if !res.RestartedAt.IsZero() {
			detail += " restarted at " + res.RestartedAt.Format(time.RFC3339)
		}

		if err != nil {
			return failed(i18n.FailedRestart, err, "", detail)
		}

		if len(res.Pods) == 0 {
			return maintained(say(i18n.SiteRestartedNoPods), detail+", no pods")
		}

		return maintained(say(i18n.SiteRestarted), detail+", ready: "+strings.Join(res.Pods, ", "))
	})
}
