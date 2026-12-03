package web_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/web"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Names the maintenance tests use again and again.
const (
	groupMaintainers = "maintainers"
	pluginHello      = "hello"
	fieldPlugin      = "plugin"
	fieldState       = "state"
)

// fakeMaint is what the fake operations answer about maintenance.
type fakeMaint struct {
	status     ops.DatabaseStatus
	statusErr  error
	canBackUp  bool
	backupErr  error
	updateErr  error
	flushErr   error
	plugins    []ops.Plugin
	pluginsErr error
	setErr     error
}

// newFakeMaint is a site whose database needs an update, whose backups can
// be taken, and which has one plugin of each kind.
func newFakeMaint() *fakeMaint {
	return &fakeMaint{
		status: ops.DatabaseStatus{Version: 57155, Required: 60421, Multisite: false, Network: 0}, statusErr: nil,
		canBackUp: true, backupErr: nil, updateErr: nil, flushErr: nil, pluginsErr: nil, setErr: nil,
		plugins: []ops.Plugin{
			{Name: "akismet", Status: ops.PluginActiveNetwork, Version: "5.3", Title: "Akismet Anti-spam"},
			{Name: pluginHello, Status: ops.PluginInactive, Version: "1.7.2", Title: "Hello Dolly"},
			{Name: "woocommerce", Status: ops.PluginActive, Version: "9.4.1", Title: "WooCommerce"},
			{Name: "wpfleet-login", Status: ops.PluginMustUse, Version: "", Title: ""},
		},
	}
}

func (o *fakeOps) DatabaseStatus(_ context.Context, env, site string) (ops.DatabaseStatus, error) {
	o.record("DatabaseStatus", env, site)

	return o.maint.status, o.maint.statusErr
}

func (o *fakeOps) SafetyBackupAvailable(_, _ string) (bool, error) {
	return o.maint.canBackUp, nil
}

func (o *fakeOps) SafetyBackup(_ context.Context, env, site string, progress ops.Progress) (ops.BackupRun, error) {
	o.record("SafetyBackup", env, site)

	job := site + "-backup-safety"
	progress(ops.Event{Kind: ops.EventJobStarted, Env: env, Site: site, Job: job, Namespace: "wp-" + env, Text: ""})

	return ops.BackupRun{Job: job, Namespace: "wp-" + env}, o.maint.backupErr
}

func (o *fakeOps) UpdateDatabase(
	_ context.Context, env, site string, progress ops.Progress,
) (ops.DatabaseUpdate, error) {
	o.record("UpdateDatabase", env, site)
	progress(ops.Event{Kind: ops.EventLog, Env: env, Site: site, Job: "", Namespace: "", Text: "$ wp core update-db\n"})

	if o.maint.updateErr != nil {
		return ops.DatabaseUpdate{}, o.maint.updateErr
	}

	s := o.maint.status

	return ops.DatabaseUpdate{From: s.Version, To: s.Required, Network: s.Multisite, Updated: s.NeedsUpdate()}, nil
}

func (o *fakeOps) Flush(_ context.Context, env, site string, progress ops.Progress) error {
	o.record("Flush", env, site)
	progress(ops.Event{Kind: ops.EventLog, Env: env, Site: site, Job: "", Namespace: "", Text: "Success: flushed\n"})

	return o.maint.flushErr
}

func (o *fakeOps) ListPlugins(_ context.Context, env, site string) ([]ops.Plugin, error) {
	o.record("ListPlugins", env, site)

	return o.maint.plugins, o.maint.pluginsErr
}

func (o *fakeOps) SetPlugin(
	_ context.Context, env, site, plugin string, active bool, _ ops.Progress,
) (ops.PluginChange, error) {
	o.record("SetPlugin", env, site, plugin, strconv.FormatBool(active))

	for _, p := range o.maint.plugins {
		if p.Name == plugin {
			change := ops.PluginChange{
				Plugin: p, Active: active, Network: !active && p.Status == ops.PluginActiveNetwork,
				Changed: p.Active() != active,
			}

			return change, o.maint.setErr
		}
	}

	return ops.PluginChange{}, ops.ErrUnknownPlugin
}

// pluginPath is where the plugin form posts to.
const pluginPath = "/sites/staging/blog/plugin"

// maintainer may only maintain staging.
func maintainer() access.Identity {
	return access.Identity{
		Subject: "maintainer", Email: "maintainer@example.com", Name: "A Maintainer", Groups: []string{groupMaintainers},
	}
}

// newMaintHarness is newHarness with rules that add maintain: everything
// for the platform team, maintain on staging for the maintainers.
func newMaintHarness(t *testing.T) *harness {
	t.Helper()

	return newHarnessWith(t, func(d *web.Deps) {
		all := access.All()
		d.Access = fakeAccess{
			editor().Groups[0]: {envStaging: {access.View, access.Login}},
			groupPlatform:      {envDev: all, envStaging: all, envProd: all},
			groupMaintainers:   {envStaging: {access.Maintain}},
		}
	})
}

func TestMaintenanceNeedsMaintain(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(editor(), "")

	page := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.NotContains(t, "editor page", page, "/maintenance")

	for _, path := range []string{"/maintenance", "/database"} {
		w := h.request(http.MethodGet, "/sites/staging/blog"+path, nil, cookie)
		testutil.Equal(t, path, w.Code, http.StatusForbidden)
	}

	w := h.request(http.MethodPost, "/sites/staging/blog/flush", form(csrf), cookie)
	testutil.Equal(t, "flush", w.Code, http.StatusForbidden)
	testutil.Equal(t, "flushes", len(h.ops.called("Flush")), 0)

	rec := h.audit.only(t)
	testutil.Equal(t, "action", rec.Action, "flush")
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
	testutil.Equal(t, "detail", rec.Detail, "no maintain permission")

	// Maintain on staging is not maintain on production.
	cookie, csrf = h.as(maintainer(), "")
	w = h.request(http.MethodPost, "/sites/production/blog/flush", form(csrf), cookie)
	testutil.Equal(t, "production", w.Code, http.StatusForbidden)

	page = h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.Contains(t, "maintainer page", page, "Maintenance", `hx-get="/sites/staging/blog/maintenance"`)
	testutil.NotContains(t, "no deploy", page, `data-action="deploy"`)
}

func TestMaintenanceFragment(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, _ := h.as(maintainer(), "")

	page := h.request(http.MethodGet, "/sites/staging/blog/maintenance", nil, cookie).Body.String()
	testutil.Contains(t, "fragment", page,
		"Database update needed", `action="/sites/staging/blog/update-db"`,
		`name="backup" value="1" checked`, "Back up the site first",
		`action="/sites/staging/blog/flush"`, "Clear cache and refresh permalinks",
		"Akismet Anti-spam", "On for the whole network", "Hello Dolly", `aria-label="Turn on Hello Dolly"`,
		`aria-label="Turn off WooCommerce"`, "Always on", "wpfleet-login")
	testutil.Equal(t, "the must-use plugin has no button", strings.Count(page, `name="plugin"`), 3)

	h.ops.maint.status = ops.DatabaseStatus{Version: 60421, Required: 60421, Multisite: false, Network: 0}
	h.ops.maint.canBackUp = false
	h.ops.maint.pluginsErr = errFake

	page = h.request(http.MethodGet, "/sites/staging/blog/maintenance", nil, cookie).Body.String()
	testutil.Contains(t, "up to date", page, "The database is up to date.", "The plugins could not be listed right now.")
	testutil.NotContains(t, "no backup box", page, `name="backup"`)

	h.ops.maint.statusErr = errFake
	page = h.request(http.MethodGet, "/sites/staging/blog/maintenance", nil, cookie).Body.String()
	testutil.Contains(t, "unknown", page, "The database could not be checked right now.")

	page = h.request(http.MethodGet, "/sites/staging/blog/maintenance", nil, h.sessions.signIn(maintainer(), "fa")).
		Body.String()
	testutil.Contains(t, "Persian", page, "افزونه\u200cها", "پاک\u200cکردن حافظهٔ موقت و تازه\u200cسازی پیوندهای یکتا")
}

func TestDatabaseBadgeOnTheHomePage(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, _ := h.as(maintainer(), "")

	home := h.request(http.MethodGet, "/", nil, cookie).Body.String()
	testutil.Contains(t, "home", home, `hx-get="/sites/staging/blog/database"`)

	badge := h.request(http.MethodGet, "/sites/staging/blog/database", nil, cookie).Body.String()
	testutil.Contains(t, "outdated", badge, "Database update needed")

	// The home page asks again on every render: the state read a moment
	// ago is reused, and wp-cli does not run again.
	h.ops.maint.status.Version = h.ops.maint.status.Required
	badge = h.request(http.MethodGet, "/sites/staging/blog/database", nil, cookie).Body.String()
	testutil.Contains(t, "cached", badge, "Database update needed")
	testutil.Equal(t, "one read", len(h.ops.called("DatabaseStatus")), 1)

	// The site's page reads it again, and the badge follows.
	page := h.request(http.MethodGet, "/sites/staging/blog/maintenance", nil, cookie).Body.String()
	testutil.Contains(t, "fresh", page, "The database is up to date.")
	badge = h.request(http.MethodGet, "/sites/staging/blog/database", nil, cookie).Body.String()
	testutil.NotContains(t, "current", badge, "Database update needed")
	testutil.Equal(t, "two reads", len(h.ops.called("DatabaseStatus")), 2)

	h2 := newMaintHarness(t)
	h2.ops.maint.statusErr = errFake
	cookie2, _ := h2.as(maintainer(), "")

	for range 2 {
		badge = h2.request(http.MethodGet, "/sites/staging/blog/database", nil, cookie2).Body.String()
		testutil.NotContains(t, "unknown", badge, "Database update needed")
	}

	testutil.Equal(t, "a failure is kept briefly", len(h2.ops.called("DatabaseStatus")), 1)

	// A site with no ready pod has nobody to ask.
	h3 := newMaintHarness(t)
	h3.ops.ready = "0/1"
	cookie3, _ := h3.as(maintainer(), "")
	home = h3.request(http.MethodGet, "/", nil, cookie3).Body.String()
	testutil.NotContains(t, "down", home, "/database")

	cookie, _ = h.as(editor(), "")
	home = h.request(http.MethodGet, "/", nil, cookie).Body.String()
	testutil.NotContains(t, "editor home", home, "/database")
}

func TestUpdateDatabaseBacksUpFirst(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf, "backup", "1"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	task := w.Header().Get("Location")
	page := h.request(http.MethodGet, task, nil, cookie).Body.String()
	testutil.Contains(t, "task page", page, "Updating the database of blog in staging")

	events := h.events(task, cookie).Body.String()
	testutil.Contains(t, "events", events, "Saving a copy of the content…", "Updating the database…",
		"$ wp core update-db", "The database is updated.")
	testutil.True(t, "the backup comes first",
		strings.Index(events, "Saving a copy") < strings.Index(events, "Updating the database…"))

	h.wait()

	testutil.Equal(t, "backups", len(h.ops.called("SafetyBackup")), 1)
	testutil.Equal(t, "updates", len(h.ops.called("UpdateDatabase")), 1)

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "updatedb")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "detail", rec.Detail, "database version 57155 -> 60421: after safety backup blog-backup-safety")
}

func TestUpdateDatabaseStopsWhenTheBackupFails(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	h.ops.maint.backupErr = errFake
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf, "backup", "1"), cookie)
	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "The backup before the update failed, so the database was not touched.")

	h.wait()

	testutil.Equal(t, "no update", len(h.ops.called("UpdateDatabase")), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Contains(t, "detail", rec.Detail, "safety backup", errFake.Error())
}

func TestUpdateDatabaseWithoutBackup(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf), cookie)
	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "The database is updated.")

	h.wait()

	testutil.Equal(t, "no backup", len(h.ops.called("SafetyBackup")), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "detail", rec.Detail, "database version 57155 -> 60421: without a safety backup")

	h2 := newMaintHarness(t)
	h2.ops.maint.updateErr = errFake
	cookie, csrf = h2.as(maintainer(), "")

	w = h2.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf), cookie)
	events = h2.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "failure", events, "The database update failed.")
	h2.wait()
	testutil.Equal(t, "failed", h2.audit.finished(t).Result, audit.ResultFailed)
}

func TestUpdateDatabaseLeavesACurrentDatabaseAlone(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	h.ops.maint.status.Version = h.ops.maint.status.Required
	cookie, csrf := h.as(maintainer(), "")

	// The box is ticked, but a database that needs no update gets no
	// backup.
	w := h.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf, "backup", "1"), cookie)
	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "The database was already up to date; nothing changed.")

	h.wait()

	testutil.Equal(t, "no backup", len(h.ops.called("SafetyBackup")), 0)
	testutil.Equal(t, "no update", len(h.ops.called("UpdateDatabase")), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "detail", rec.Detail, "database version 60421: nothing to update, no safety backup")

	h2 := newMaintHarness(t)
	h2.ops.maint.statusErr = errFake
	cookie, csrf = h2.as(maintainer(), "")

	w = h2.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf, "backup", "1"), cookie)
	events = h2.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "unreadable", events, "The database update failed.")
	h2.wait()
	testutil.Equal(t, "no backup of an unreadable site", len(h2.ops.called("SafetyBackup")), 0)
	testutil.Equal(t, "failed", h2.audit.finished(t).Result, audit.ResultFailed)
}

func TestFlush(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/flush", form(csrf), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "Clearing the cache and refreshing the permalinks…", "Success: flushed",
		"The cache is cleared and the permalinks are refreshed.")

	h.wait()

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "flush")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
}

func TestSetPlugin(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, pluginPath, form(csrf, fieldPlugin, pluginHello, fieldState, "on"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "Turning on hello…", "hello is on.")

	h.wait()

	calls := h.ops.called("SetPlugin")
	testutil.Equal(t, "calls", len(calls), 1)
	testutil.DeepEqual(t, "args", calls[0].args, []string{"hello", recordedTrue})

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "plugin")
	testutil.Equal(t, "detail", rec.Detail, "turn on hello")
}

func TestSetPluginNetworkAndAlready(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, pluginPath, form(csrf, fieldPlugin, "akismet", fieldState, "off"), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(), "akismet is off.")

	w = h.request(http.MethodPost, pluginPath,
		form(csrf, fieldPlugin, "woocommerce", fieldState, "on"), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"woocommerce was already on.")

	w = h.request(http.MethodPost, pluginPath, form(csrf, fieldPlugin, "missing", fieldState, "on"), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"Changing the plugin failed.")

	h.wait()

	var details []string

	for _, r := range h.audit.all() {
		if r.Result != audit.ResultStarted {
			details = append(details, r.Result+" "+r.Detail)
		}
	}

	testutil.Contains(t, "details", strings.Join(details, "\n"),
		"ok turn off akismet for the whole network", "ok turn on woocommerce: already active",
		"failed turn on missing: "+ops.ErrUnknownPlugin.Error())
}

func TestSetPluginRefusesBadInput(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	for _, f := range [][]string{
		{fieldPlugin, "--all", fieldState, "off"},
		{fieldPlugin, "../hello", fieldState, "on"},
		{fieldPlugin, pluginHello, fieldState, "delete"},
		{fieldState, "on"},
	} {
		w := h.request(http.MethodPost, pluginPath, form(csrf, f...), cookie)
		testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
		testutil.Contains(t, "page", w.Body.String(), "That is not a plugin of this site.")
	}

	testutil.Equal(t, "nothing ran", len(h.ops.called("SetPlugin")), 0)

	for _, r := range h.audit.all() {
		testutil.Equal(t, "denied", r.Result, audit.ResultDenied)
	}
}

func TestMaintenanceWaitsForARestore(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	release, err := h.locks.TryLock(envStaging, siteBlog, "restore")
	testutil.NoError(t, err)

	defer release()

	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/update-db", form(csrf, "backup", "1"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusConflict)
	testutil.Equal(t, "no update", len(h.ops.called("UpdateDatabase")), 0)
	testutil.Equal(t, "busy", h.audit.only(t).Result, audit.ResultBusy)
}
