package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// The values of the plugin form's state field.
const (
	pluginStateOn  = "on"
	pluginStateOff = "off"
)

// FleetMaintainer runs the maintenance actions with wp-cli in a site's pod,
// through the same wp-cli code as the one-time admin login.
type FleetMaintainer interface {
	// DatabaseStatus reads the site's database version against the one its
	// code needs.
	DatabaseStatus(ctx context.Context, env, site string) (ops.DatabaseStatus, error)
	// SafetyBackupAvailable says whether a backup can be taken before the
	// database update: the fleet has a bucket and the site's backups are on.
	SafetyBackupAvailable(env, site string) (bool, error)
	// SafetyBackup takes that backup and follows it; it fails when none can
	// be taken.
	SafetyBackup(ctx context.Context, env, site string, progress ops.Progress) (ops.BackupRun, error)
	// UpdateDatabase runs WordPress's database update when the database is
	// older than the code.
	UpdateDatabase(ctx context.Context, env, site string, progress ops.Progress) (ops.DatabaseUpdate, error)
	// Flush flushes the object cache and the rewrite rules.
	Flush(ctx context.Context, env, site string, progress ops.Progress) error
	// ListPlugins lists the installed plugins.
	ListPlugins(ctx context.Context, env, site string) ([]ops.Plugin, error)
	// SetPlugin turns an installed plugin on or off.
	SetPlugin(ctx context.Context, env, site, plugin string, active bool, progress ops.Progress) (ops.PluginChange, error)
}

// maintenanceRoutes registers the maintenance fragments and actions of a
// site.
func (s *Server) maintenanceRoutes(site *echo.Group) {
	site.GET("/maintenance", s.maintenanceFragment)
	site.GET("/database", s.databaseBadge)
	site.POST("/update-db", s.updateDatabase)
	site.POST("/flush", s.flush)
	site.POST("/plugin", s.setPlugin)
}

// maintainable checks that the person may maintain the site and that it
// exists, the refusal first, so it says nothing about which sites exist.
func (s *Server) maintainable(c *echo.Context, env, site string) error {
	if !s.allows(sessionOf(c), env, site, access.Maintain) {
		return echo.ErrForbidden
	}

	return s.viewable(c, env, site)
}

// maintenanceFragment is the maintenance section of a site's page, loaded
// after the page because it runs wp-cli in the site's pod. What cannot be
// read shows as unknown; the rest still renders.
func (s *Server) maintenanceFragment(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")

	err := s.maintainable(c, env, site)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	view := ui.MaintenanceView{
		Env: env, Site: site, CSRF: sessionOf(c).CSRF, Database: s.databaseState(ctx, env, site, true),
		CanBackUp: false, PluginsFailed: false, Plugins: nil,
	}

	view.CanBackUp, err = s.deps.Ops.SafetyBackupAvailable(env, site)
	if err != nil {
		s.log.WarnContext(ctx, "checking for a safety backup", "env", env, "site", site, "error", err)
	}

	plugins, err := s.deps.Ops.ListPlugins(ctx, env, site)
	if err != nil {
		s.log.WarnContext(ctx, "listing plugins", "env", env, "site", site, "error", err)

		view.PluginsFailed = true
	}

	for _, p := range plugins {
		view.Plugins = append(view.Plugins, ui.PluginRow{
			Name: p.Name, Title: p.Title, Version: p.Version, Active: p.Active(),
			Network: p.Status == ops.PluginActiveNetwork, Fixed: !p.Switchable(),
		})
	}

	return render(c, http.StatusOK, ui.MaintenanceFragment(s.lang(c), view))
}

// databaseBadge is what a card loads for people with maintain: a warning
// when the site's database needs an update. It reuses a state read in the
// last few minutes, since the home page asks for every card's on each
// render; the site's page always reads it again.
func (s *Server) databaseBadge(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")

	err := s.maintainable(c, env, site)
	if err != nil {
		return err
	}

	state := s.databaseState(c.Request().Context(), env, site, false)

	return render(c, http.StatusOK, ui.DatabaseBadge(s.lang(c), state))
}

// databaseState reads whether the site's database needs an update, through
// the cache unless fresh is set; a failure shows as unknown and is logged
// when it happens, not each time the cache gives it back.
func (s *Server) databaseState(ctx context.Context, env, site string, fresh bool) ui.DatabaseState {
	status, err := s.databases.status(ctx, env, site, fresh)

	switch {
	case errors.Is(err, errEarlierRead):
		return ui.DatabaseUnknown
	case err != nil:
		s.log.WarnContext(ctx, "reading a site's database version", "env", env, "site", site, "error", err)

		return ui.DatabaseUnknown
	case status.NeedsUpdate():
		return ui.DatabaseOutdated
	default:
		return ui.DatabaseCurrent
	}
}

// updateDatabase runs WordPress's database update, after a backup of the
// site when the form asks for one (the box is ticked by default whenever a
// backup can be taken). A backup that fails stops the update. A database
// that needs no update is left alone before any backup, so the action never
// runs a backup Job, which needs only maintain here, without an update to
// protect.
func (s *Server) updateDatabase(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionUpdateDB, access.Maintain)
	if !ok {
		return err
	}

	backup := c.FormValue("backup") == "1"

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		before, err := s.databases.status(ctx, t.env, t.site, true)
		if err != nil {
			return failed(i18n.FailedUpdateDB, err, "", "reading the database version")
		}

		if !before.NeedsUpdate() {
			return maintained(say(i18n.DatabaseAlreadyCurrent),
				fmt.Sprintf("database version %d: nothing to update, no safety backup", before.Lowest()))
		}

		detail := "without a safety backup"

		if backup {
			run, err := s.deps.Ops.SafetyBackup(ctx, t.env, t.site, tk.progress())
			if err != nil {
				return failed(i18n.FailedSafetyBackup, err, "", joinDetail("safety backup", run.Job))
			}

			detail = "after safety backup " + run.Job
		}

		step := say(i18n.UpdatingDatabase)
		tk.lineFor(step, step)

		res, err := s.deps.Ops.UpdateDatabase(ctx, t.env, t.site, tk.progress())
		if err != nil {
			return failed(i18n.FailedUpdateDB, err, "", detail)
		}

		detail = joinDetail(fmt.Sprintf("database version %d -> %d", res.From, res.To), detail)
		if res.Network {
			detail += ", whole network"
		}

		if !res.Updated {
			return maintained(say(i18n.DatabaseAlreadyCurrent), detail)
		}

		return maintained(say(i18n.DatabaseUpdated), detail)
	})
}

// flush flushes the site's object cache and rewrite rules.
func (s *Server) flush(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionFlush, access.Maintain)
	if !ok {
		return err
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		step := say(i18n.FlushingCache)
		tk.lineFor(step, step)

		err := s.deps.Ops.Flush(ctx, t.env, t.site, tk.progress())
		if err != nil {
			return failed(i18n.FailedFlush, err, "", "")
		}

		return maintained(say(i18n.CacheFlushed), "")
	})
}

// setPlugin turns an installed plugin on or off. The name is checked before
// anything runs, and against the site's installed plugins in the task; the
// plugin's code stays in the image.
func (s *Server) setPlugin(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionPlugin, access.Maintain)
	if !ok {
		return err
	}

	plugin, state := c.FormValue("plugin"), c.FormValue("state")

	if ops.ValidPluginName(plugin) != nil || (state != pluginStateOn && state != pluginStateOff) {
		detail := fmt.Sprintf("invalid plugin %q or state %q", plugin, state)
		s.auditTarget(c.Request().Context(), t, audit.ResultDenied, detail)

		return s.refuse(c, http.StatusBadRequest, s.lang(c).T(i18n.BadPlugin), ui.SitePath(t.env, t.site))
	}

	active := state == pluginStateOn
	detail := "turn " + state + " " + plugin

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		step, done, already := say(i18n.TurningPluginOff, names(plugin)...),
			say(i18n.PluginTurnedOff, names(plugin)...), say(i18n.PluginAlreadyOff, names(plugin)...)
		if active {
			step, done, already = say(i18n.TurningPluginOn, names(plugin)...),
				say(i18n.PluginTurnedOn, names(plugin)...), say(i18n.PluginAlreadyOn, names(plugin)...)
		}

		tk.lineFor(step, step)

		change, err := s.deps.Ops.SetPlugin(ctx, t.env, t.site, plugin, active, tk.progress())
		if err != nil {
			return failed(i18n.FailedPlugin, err, "", detail)
		}

		if change.Network {
			detail += " for the whole network"
		}

		if !change.Changed {
			return maintained(already, detail+": already "+change.Plugin.Status)
		}

		return maintained(done, detail)
	})
}

// maintained is a maintenance action that went well, said in plain words to
// everyone: it has no engineering words and no commit.
func maintained(done message, detail string) outcome {
	return outcome{err: nil, fail: i18n.TaskFailed, done: done, eng: nil, commit: "", detail: detail}
}
