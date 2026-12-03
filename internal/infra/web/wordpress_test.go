package web_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Where the WordPress fragment and its forms are.
const (
	wordpressPath = "/sites/staging/blog/wordpress"
	modePath      = "/sites/staging/blog/maintenance-mode"
	searchPath    = "/sites/staging/blog/search-engines"
	cronPath      = "/sites/staging/blog/cron"
)

// fakeSwitches is what the fake operations answer about maintenance mode,
// search engines and WP-Cron.
type fakeSwitches struct {
	mode, hidden       bool
	modeErr, hiddenErr error
	cron               ops.CronSchedule
	cronErr            error
	setErr             error
	// cronBusy is another WP-Cron run holding the lock.
	cronBusy bool
}

// newFakeSwitches is a site out of maintenance mode, visible to search
// engines, with one overdue task, one due and one to come.
func newFakeSwitches() *fakeSwitches {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	return &fakeSwitches{
		mode: false, hidden: false, modeErr: nil, hiddenErr: nil, cronErr: nil, setErr: nil, cronBusy: false,
		cron: ops.CronSchedule{Now: now, Events: []ops.CronEvent{
			{
				Hook: "publish_future_post", Next: now.Add(-3 * time.Hour), Recurrence: "Non-repeating", Interval: 0,
				Due: true, Overdue: true,
			},
			{
				Hook: "wp_scheduled_delete", Next: now.Add(-time.Minute), Recurrence: "1 day", Interval: 86400,
				Due: true, Overdue: false,
			},
			{
				Hook: "wp_version_check", Next: now.Add(2 * time.Hour), Recurrence: "12 hours", Interval: 43200,
				Due: false, Overdue: false,
			},
		}},
	}
}

func (o *fakeOps) MaintenanceMode(_ context.Context, env, site string) (bool, error) {
	o.record("MaintenanceMode", env, site)

	return o.switches.mode, o.switches.modeErr
}

func (o *fakeOps) SetMaintenanceMode(
	_ context.Context, env, site string, on bool, progress ops.Progress,
) (ops.Switch, error) {
	o.record("SetMaintenanceMode", env, site, strconv.FormatBool(on))
	progress(ops.Event{
		Kind: ops.EventLog, Env: env, Site: site, Job: "", Namespace: "", Text: "Success: Activated Maintenance mode.\n",
	})

	return ops.Switch{On: on, Changed: o.switches.mode != on}, o.switches.setErr
}

func (o *fakeOps) SearchHidden(_ context.Context, env, site string) (bool, error) {
	o.record("SearchHidden", env, site)

	return o.switches.hidden, o.switches.hiddenErr
}

func (o *fakeOps) SetSearchHidden(
	_ context.Context, env, site string, hidden bool, _ ops.Progress,
) (ops.Switch, error) {
	o.record("SetSearchHidden", env, site, strconv.FormatBool(hidden))

	return ops.Switch{On: hidden, Changed: o.switches.hidden != hidden}, o.switches.setErr
}

func (o *fakeOps) ListCronEvents(_ context.Context, env, site string) (ops.CronSchedule, error) {
	o.record("ListCronEvents", env, site)

	return o.switches.cron, o.switches.cronErr
}

func (o *fakeOps) RunDueCron(_ context.Context, env, site string, progress ops.Progress) (ops.CronRun, error) {
	o.record("RunDueCron", env, site)

	due := o.switches.cron.Due()
	if o.switches.cronBusy {
		return ops.CronRun{Due: due, Ran: false, Busy: true}, o.switches.setErr
	}

	if due > 0 {
		progress(ops.Event{
			Kind: ops.EventLog, Env: env, Site: site, Job: "", Namespace: "",
			Text: "Executed the cron event 'publish_future_post' in 0.01s.\n",
		})
	}

	return ops.CronRun{Due: due, Ran: due > 0, Busy: false}, o.switches.setErr
}

func TestWordPressFragmentForViewers(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(editor(), "")

	page := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.Contains(t, "editor page", page, "Visitors and scheduled tasks", `hx-get="`+wordpressPath+`"`)

	fragment := h.request(http.MethodGet, wordpressPath, nil, cookie).Body.String()
	testutil.Contains(t, "state", fragment,
		"Off: visitors see the site", "Visible to search engines",
		"This is not the live site, and search engines may list it.", "usually hidden",
		"1 task is overdue.", "publish_future_post", "Overdue: due 3 hours ago", "Due now", "Every day",
		"Every 12 hours", "Once", "Today at 12:00 UTC")
	testutil.NotContains(t, "no switches for an editor", fragment, "<form")

	// Seeing is not changing.
	for _, path := range []string{modePath, searchPath, cronPath} {
		w := h.request(http.MethodPost, path, form(csrf, fieldState, "on"), cookie)
		testutil.Equal(t, path, w.Code, http.StatusForbidden)
	}

	testutil.Equal(t, "nothing ran", len(h.ops.called("SetMaintenanceMode"))+len(h.ops.called("RunDueCron")), 0)

	// Nobody may see production's fragment without view there.
	w := h.request(http.MethodGet, "/sites/production/blog/wordpress", nil, cookie)
	testutil.Equal(t, "production", w.Code, http.StatusForbidden)
}

func TestWordPressFragmentForMaintainers(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, _ := h.as(platform(), "")

	fragment := h.request(http.MethodGet, wordpressPath, nil, cookie).Body.String()
	testutil.Contains(t, "switches", fragment,
		`action="`+modePath+`"`, `name="state" value="on"`, "Turn on maintenance mode",
		"Briefly unavailable for scheduled maintenance", "10 minutes",
		`action="`+searchPath+`"`, `name="state" value="hide"`, "Hide from search engines",
		`action="`+cronPath+`"`, "Run due tasks now")

	h.ops.switches.mode, h.ops.switches.hidden = true, true
	fragment = h.request(http.MethodGet, wordpressPath, nil, cookie).Body.String()
	testutil.Contains(t, "on", fragment, "On: visitors see the maintenance page", "Turn off maintenance mode",
		"Hidden from search engines", "Show to search engines")
	testutil.NotContains(t, "hidden copy", fragment, "search engines may list it")

	fragment = h.request(http.MethodGet, "/sites/production/blog/wordpress", nil, cookie).Body.String()
	testutil.Contains(t, "live and hidden", fragment, "This is the live site, and it is hidden")

	h.ops.switches.modeErr, h.ops.switches.hiddenErr, h.ops.switches.cronErr = errFake, errFake, errFake
	fragment = h.request(http.MethodGet, wordpressPath, nil, cookie).Body.String()
	testutil.Contains(t, "unknown", fragment, "Could not be checked right now.",
		"The scheduled tasks could not be read right now.")
	testutil.NotContains(t, "no switch on an unknown state", fragment, "<form")

	fragment = h.request(http.MethodGet, wordpressPath, nil, h.sessions.signIn(platform(), "fa")).Body.String()
	testutil.Contains(t, "Persian", fragment, "حالت تعمیرات", "موتورهای جست\u200cوجو")
}

func TestSetMaintenanceMode(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, modePath, form(csrf, fieldState, "on"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	task := w.Header().Get("Location")
	testutil.Contains(t, "task page", h.request(http.MethodGet, task, nil, cookie).Body.String(),
		"Changing the maintenance mode of blog in staging")
	testutil.Contains(t, "events", h.events(task, cookie).Body.String(), "Turning on maintenance mode…",
		"Activated Maintenance mode", "Maintenance mode is on. Visitors see the maintenance page for up to 10 minutes.")

	h.wait()

	testutil.DeepEqual(t, "args", h.ops.called("SetMaintenanceMode")[0].args, []string{recordedTrue})

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "maintmode")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "detail", rec.Detail, "turn maintenance mode on")

	w = h.request(http.MethodPost, modePath, form(csrf, fieldState, "off"), cookie)
	testutil.Contains(t, "already", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"Maintenance mode was already off; nothing changed.")
}

func TestSetSearchHidden(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, searchPath, form(csrf, fieldState, "hide"), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"Hiding the site from search engines…", "The site is hidden from search engines.")

	w = h.request(http.MethodPost, searchPath, form(csrf, fieldState, "show"), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"The site was already visible to search engines; nothing changed.")

	h.wait()

	var details []string

	for _, r := range h.audit.all() {
		if r.Result != audit.ResultStarted {
			details = append(details, r.Action+" "+r.Result+" "+r.Detail)
		}
	}

	testutil.Contains(t, "details", strings.Join(details, "\n"),
		"search ok hide the site from search engines", "search ok show the site to search engines: already so")
}

func TestRunDueCron(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	w := h.request(http.MethodPost, cronPath, form(csrf), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"Running the due scheduled tasks…", "Executed the cron event &#39;publish_future_post&#39;",
		"The due scheduled tasks ran.")

	h.wait()

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "cron")
	testutil.Equal(t, "detail", rec.Detail, "2 due events")

	h2 := newMaintHarness(t)
	h2.ops.switches.cron.Events = h2.ops.switches.cron.Events[2:]
	cookie, csrf = h2.as(maintainer(), "")
	w = h2.request(http.MethodPost, cronPath, form(csrf), cookie)
	testutil.Contains(t, "nothing due", h2.events(w.Header().Get("Location"), cookie).Body.String(),
		"No scheduled task was due; nothing ran.")

	busy := newMaintHarness(t)
	busy.ops.switches.cronBusy = true
	cookie, csrf = busy.as(maintainer(), "")
	w = busy.request(http.MethodPost, cronPath, form(csrf), cookie)
	testutil.Contains(t, "busy", busy.events(w.Header().Get("Location"), cookie).Body.String(),
		"Another run of the scheduled tasks was in progress, so nothing ran this time.")
	busy.wait()
	testutil.Equal(t, "busy detail", busy.audit.finished(t).Detail,
		"2 due events, another run in progress: none ran")

	h3 := newMaintHarness(t)
	h3.ops.switches.setErr = errFake
	cookie, csrf = h3.as(maintainer(), "")
	w = h3.request(http.MethodPost, cronPath, form(csrf), cookie)
	testutil.Contains(t, "failure", h3.events(w.Header().Get("Location"), cookie).Body.String(),
		"Running the scheduled tasks failed.")
	h3.wait()
	testutil.Equal(t, "failed", h3.audit.finished(t).Result, audit.ResultFailed)
}

func TestSwitchesRefuseBadInput(t *testing.T) {
	t.Parallel()

	h := newMaintHarness(t)
	cookie, csrf := h.as(maintainer(), "")

	for path, state := range map[string]string{modePath: "hide", searchPath: "on"} {
		w := h.request(http.MethodPost, path, form(csrf, fieldState, state), cookie)
		testutil.Equal(t, path, w.Code, http.StatusBadRequest)
		testutil.Contains(t, path, w.Body.String(), "That is not a state this switch has.")
	}

	testutil.Equal(t, "nothing ran", len(h.ops.called("SetMaintenanceMode"))+len(h.ops.called("SetSearchHidden")), 0)

	for _, r := range h.audit.all() {
		testutil.Equal(t, "denied", r.Result, audit.ResultDenied)
	}

	// A switch waits for whatever holds the site.
	release, err := h.locks.TryLock(envStaging, siteBlog, "restore")
	testutil.NoError(t, err)

	defer release()

	w := h.request(http.MethodPost, modePath, form(csrf, fieldState, "on"), cookie)
	testutil.Equal(t, "busy", w.Code, http.StatusConflict)
}
