package web

import (
	"context"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// The values of the search engine form's state field.
const (
	searchStateHide = "hide"
	searchStateShow = "show"
)

// FleetSwitches reads and changes what visitors and search engines get from
// a site and runs its scheduled tasks, with wp-cli in its pod.
type FleetSwitches interface {
	// MaintenanceMode reads whether WordPress's maintenance mode is on.
	MaintenanceMode(ctx context.Context, env, site string) (bool, error)
	// SetMaintenanceMode turns maintenance mode on or off.
	SetMaintenanceMode(ctx context.Context, env, site string, on bool, progress ops.Progress) (ops.Switch, error)
	// SearchHidden reads whether the site asks search engines not to list
	// it.
	SearchHidden(ctx context.Context, env, site string) (bool, error)
	// SetSearchHidden hides the site from search engines or shows it.
	SetSearchHidden(ctx context.Context, env, site string, hidden bool, progress ops.Progress) (ops.Switch, error)
	// ListCronEvents reads the scheduled WP-Cron events.
	ListCronEvents(ctx context.Context, env, site string) (ops.CronSchedule, error)
	// RunDueCron runs the due WP-Cron events now.
	RunDueCron(ctx context.Context, env, site string, progress ops.Progress) (ops.CronRun, error)
}

// wordpressRoutes registers the WordPress fragment of a site and its
// actions.
func (s *Server) wordpressRoutes(site *echo.Group) {
	site.GET("/wordpress", s.wordpressFragment)
	site.POST("/maintenance-mode", s.setMaintenanceMode)
	site.POST("/search-engines", s.setSearchHidden)
	site.POST("/cron", s.runDueCron)
}

// wordpressFragment says what visitors and search engines get from the site
// and lists its scheduled tasks, for everyone who may see it; the switches
// and the button show for people with maintain. What cannot be read shows
// as unknown; the rest still renders.
func (s *Server) wordpressFragment(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	sess := sessionOf(c)

	environment, _, err := s.environment(env)
	if err != nil {
		return err
	}

	view := ui.WordPressView{
		Env: env, Site: site, CSRF: sess.CSRF, Live: environment.Live,
		CanChange: s.allows(sess, env, site, access.Maintain),
		Mode:      ui.SwitchUnknown, Hidden: ui.SwitchUnknown, CronFailed: false, Now: s.now(), Cron: nil, Due: 0,
		Overdue: 0,
	}

	on, err := s.deps.Ops.MaintenanceMode(ctx, env, site)
	view.Mode = s.switchState(ctx, on, err, "reading maintenance mode", env, site)

	hidden, err := s.deps.Ops.SearchHidden(ctx, env, site)
	view.Hidden = s.switchState(ctx, hidden, err, "reading the search engine visibility", env, site)

	schedule, err := s.deps.Ops.ListCronEvents(ctx, env, site)
	if err != nil {
		s.log.WarnContext(ctx, "listing cron events", "env", env, "site", site, "error", err)

		view.CronFailed = true
	} else {
		view.Now, view.Due, view.Overdue = schedule.Now, schedule.Due(), schedule.Overdue()
	}

	for _, e := range schedule.Events {
		view.Cron = append(view.Cron, ui.CronRow{
			Hook: e.Hook, Next: e.Next, Interval: e.Interval, Due: e.Due, Overdue: e.Overdue,
		})
	}

	return render(c, http.StatusOK, ui.WordPressFragment(s.lang(c), view))
}

// switchState is a switch read as on, or unknown when the read failed,
// which is logged.
func (s *Server) switchState(ctx context.Context, on bool, err error, what, env, site string) ui.SwitchState {
	switch {
	case err != nil:
		s.log.WarnContext(ctx, what, "env", env, "site", site, "error", err)

		return ui.SwitchUnknown
	case on:
		return ui.SwitchOn
	default:
		return ui.SwitchOff
	}
}

// setMaintenanceMode turns WordPress's maintenance mode on or off.
func (s *Server) setMaintenanceMode(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionMaintenanceMode, access.Maintain)
	if !ok {
		return err
	}

	state := c.FormValue("state")
	if state != pluginStateOn && state != pluginStateOff {
		return s.refuseSwitch(c, t, state)
	}

	on := state == pluginStateOn
	detail := "turn maintenance mode " + state

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		step, done, already := say(i18n.TurningMaintenanceModeOff), say(i18n.MaintenanceModeTurnedOff),
			say(i18n.MaintenanceModeAlreadyOff)
		if on {
			step, done, already = say(i18n.TurningMaintenanceModeOn), say(i18n.MaintenanceModeTurnedOn),
				say(i18n.MaintenanceModeAlreadyOn)
		}

		tk.lineFor(step, step)

		res, err := s.deps.Ops.SetMaintenanceMode(ctx, t.env, t.site, on, tk.progress())
		if err != nil {
			return failed(i18n.FailedMaintenanceMode, err, "", detail)
		}

		if !res.Changed {
			return maintained(already, detail+": already "+state)
		}

		return maintained(done, detail)
	})
}

// setSearchHidden hides the site from search engines or shows it again.
func (s *Server) setSearchHidden(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionSearch, access.Maintain)
	if !ok {
		return err
	}

	state := c.FormValue("state")
	if state != searchStateHide && state != searchStateShow {
		return s.refuseSwitch(c, t, state)
	}

	hidden := state == searchStateHide
	detail := state + " the site to search engines"

	if hidden {
		detail = "hide the site from search engines"
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		step, done, already := say(i18n.ShowingToSearch), say(i18n.SiteShownToSearch), say(i18n.SearchAlreadyVisible)
		if hidden {
			step, done, already = say(i18n.HidingFromSearch), say(i18n.SiteHiddenFromSearch),
				say(i18n.SearchAlreadyHidden)
		}

		tk.lineFor(step, step)

		res, err := s.deps.Ops.SetSearchHidden(ctx, t.env, t.site, hidden, tk.progress())
		if err != nil {
			return failed(i18n.FailedSearch, err, "", detail)
		}

		if !res.Changed {
			return maintained(already, detail+": already so")
		}

		return maintained(done, detail)
	})
}

// runDueCron runs the site's due WP-Cron events now; wp-cli's line for each
// goes to the task's log.
func (s *Server) runDueCron(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionCron, access.Maintain)
	if !ok {
		return err
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		step := say(i18n.RunningCron)
		tk.lineFor(step, step)

		res, err := s.deps.Ops.RunDueCron(ctx, t.env, t.site, tk.progress())
		if err != nil {
			return failed(i18n.FailedCron, err, "", "")
		}

		switch {
		case res.Busy:
			return maintained(say(i18n.CronBusy), fmt.Sprintf("%d due events, another run in progress: none ran", res.Due))
		case !res.Ran:
			return maintained(say(i18n.CronNothingDue), "no event due")
		}

		return maintained(say(i18n.CronRan), fmt.Sprintf("%d due events", res.Due))
	})
}

// refuseSwitch refuses a switch's form whose state the switch does not
// have, and audits it.
func (s *Server) refuseSwitch(c *echo.Context, t target, state string) error {
	s.auditTarget(c.Request().Context(), t, audit.ResultDenied, fmt.Sprintf("invalid state %q", state))

	return s.refuse(c, http.StatusBadRequest, s.lang(c).T(i18n.BadSwitch), ui.SitePath(t.env, t.site))
}
