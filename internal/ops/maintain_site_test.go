package ops_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// The calls the site-wide maintenance reads make, without --url.
const (
	callMaintStatus = "maintenance-mode status"
	callBlogPublic  = "option get blog_public"
	callCronList    = "cron event list --format=json --fields=hook,time,recurrence,interval"
	callClock       = "eval echo time();"
	callCronRun     = "cron event run --due-now --exec=define('WP_CRON_LOCK_TIMEOUT', 0);"
)

// The answers of wp maintenance-mode status.
const (
	modeOn  = "Maintenance mode is active."
	modeOff = "Maintenance mode is not active."
)

// siteClock is the site's time in these tests.
const siteClock = 1_800_000_000

// switchWP is a wp-cli that answers by every argument but --url, and turns
// maintenance mode and blog_public as it is told to.
type switchWP struct {
	mu      sync.Mutex
	answers map[string]string
	fail    string
	calls   []string
}

func newSwitchWP(answers map[string]string) *switchWP {
	answers[callClock] = "1800000000"

	return &switchWP{mu: sync.Mutex{}, answers: answers, fail: "", calls: nil}
}

func (w *switchWP) Output(_ context.Context, _ string, args ...string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	var key []string

	for _, a := range args {
		if !strings.HasPrefix(a, "--url=") {
			key = append(key, a)
		}
	}

	call := strings.Join(key, " ")
	w.calls = append(w.calls, call)

	if call == w.fail {
		return "", errMaintWP
	}

	return w.answers[call], nil
}

// changes are the calls that are not reads.
func (w *switchWP) changes() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	var out []string

	for _, c := range w.calls {
		switch c {
		case callMaintStatus, callBlogPublic, callCronList, callClock:
		default:
			out = append(out, c)
		}
	}

	return out
}

// withWP is opts with w as wp-cli.
func withWP(opts ops.MaintainOptions, w *switchWP) ops.MaintainOptions {
	opts.WP = w

	return opts
}

func TestMaintenanceMode(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")

	for answer, want := range map[string]bool{
		modeOn:  true,
		modeOff: false,
	} {
		w := newSwitchWP(map[string]string{callMaintStatus: answer})
		on, err := ops.MaintenanceMode(t.Context(), env, site, withWP(opts, w))
		testutil.NoError(t, err)
		testutil.Equal(t, answer, on, want)
	}

	w := newSwitchWP(map[string]string{callMaintStatus: "Warning: something\nWho knows."})
	_, err := ops.MaintenanceMode(t.Context(), env, site, withWP(opts, w))
	testutil.ErrorIs(t, err, ops.ErrBadMaintenanceMode)
}

func TestSetMaintenanceMode(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	w := newSwitchWP(map[string]string{callMaintStatus: modeOff})

	var log logs

	res, err := ops.SetMaintenanceMode(t.Context(), env, site, true, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "switch", res, ops.Switch{On: true, Changed: true})
	testutil.DeepEqual(t, "changes", w.changes(), []string{"maintenance-mode activate"})
	testutil.Contains(t, "log", log.String(), "$ wp maintenance-mode activate")

	// Already off: wp-cli would refuse to deactivate it, so nothing runs.
	w = newSwitchWP(map[string]string{callMaintStatus: modeOff})
	res, err = ops.SetMaintenanceMode(t.Context(), env, site, false, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "unchanged", res, ops.Switch{On: false, Changed: false})
	testutil.Equal(t, "nothing ran", len(w.changes()), 0)

	w = newSwitchWP(map[string]string{callMaintStatus: modeOn})
	w.fail = "maintenance-mode deactivate"
	_, err = ops.SetMaintenanceMode(t.Context(), env, site, false, withWP(opts, w), log.progress())
	testutil.ErrorIs(t, err, errMaintWP)
}

func TestSearchVisibility(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")

	for answer, want := range map[string]bool{"1": false, "0": true, "-1": true} {
		w := newSwitchWP(map[string]string{callBlogPublic: answer})
		hidden, err := ops.SearchHidden(t.Context(), env, site, withWP(opts, w))
		testutil.NoError(t, err)
		testutil.Equal(t, answer, hidden, want)
	}

	w := newSwitchWP(map[string]string{callBlogPublic: "public"})
	_, err := ops.SearchHidden(t.Context(), env, site, withWP(opts, w))
	testutil.ErrorIs(t, err, ops.ErrBadSearchVisibility)

	var log logs

	w = newSwitchWP(map[string]string{callBlogPublic: "1"})
	res, err := ops.SetSearchHidden(t.Context(), env, site, true, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "hidden", res, ops.Switch{On: true, Changed: true})
	testutil.DeepEqual(t, "changes", w.changes(), []string{"option update blog_public 0"})

	w = newSwitchWP(map[string]string{callBlogPublic: "0"})
	res, err = ops.SetSearchHidden(t.Context(), env, site, false, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "shown", w.changes(), []string{"option update blog_public 1"})
	testutil.True(t, "changed", res.Changed)

	w = newSwitchWP(map[string]string{callBlogPublic: "0"})
	res, err = ops.SetSearchHidden(t.Context(), env, site, true, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "already hidden", res.Changed, false)
	testutil.Equal(t, "nothing ran", len(w.changes()), 0)
}

// cronList is a schedule with one event overdue, one due a minute ago and
// one in an hour, out of order.
const cronList = `[{"hook":"wp_version_check","time":1800003600,"recurrence":"12 hours","interval":43200},` +
	`{"hook":"publish_future_post","time":1799990000,"recurrence":"Non-repeating","interval":null},` +
	`{"hook":"wp_scheduled_delete","time":1799999940,"recurrence":"1 day","interval":86400}]`

func TestListCronEvents(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	w := newSwitchWP(map[string]string{callCronList: cronList})

	schedule, err := ops.ListCronEvents(t.Context(), env, site, withWP(opts, w))
	testutil.NoError(t, err)
	testutil.Equal(t, "now", schedule.Now, time.Unix(siteClock, 0))
	testutil.DeepEqual(t, "events", schedule.Events, []ops.CronEvent{
		{
			Hook: "publish_future_post", Next: time.Unix(1799990000, 0), Recurrence: "Non-repeating", Interval: 0,
			Due: true, Overdue: true,
		},
		{
			Hook: "wp_scheduled_delete", Next: time.Unix(1799999940, 0), Recurrence: "1 day", Interval: 86400,
			Due: true, Overdue: false,
		},
		{
			Hook: "wp_version_check", Next: time.Unix(1800003600, 0), Recurrence: "12 hours", Interval: 43200,
			Due: false, Overdue: false,
		},
	})
	testutil.Equal(t, "due", schedule.Due(), 2)
	testutil.Equal(t, "overdue", schedule.Overdue(), 1)

	w = newSwitchWP(map[string]string{callCronList: "[]"})
	schedule, err = ops.ListCronEvents(t.Context(), env, site, withWP(opts, w))
	testutil.NoError(t, err)
	testutil.Equal(t, "no events", len(schedule.Events), 0)

	// WordPress keeps the interval a plugin's schedule gave: a float, a
	// numeric string, false, or something else, which reads as once.
	w = newSwitchWP(map[string]string{callCronList: `[` +
		`{"hook":"half_hour","time":1800003600,"recurrence":"30 minutes","interval":1800.0},` +
		`{"hook":"weekly","time":1800003600,"recurrence":"1 week","interval":"604800"},` +
		`{"hook":"once","time":1800003600,"recurrence":"Non-repeating","interval":false},` +
		`{"hook":"odd","time":1800003600,"recurrence":"Non-repeating","interval":"often"}]`})
	schedule, err = ops.ListCronEvents(t.Context(), env, site, withWP(opts, w))
	testutil.NoError(t, err)

	intervals := make([]int64, 0, len(schedule.Events))
	for _, e := range schedule.Events {
		intervals = append(intervals, e.Interval)
	}

	testutil.DeepEqual(t, "intervals", intervals, []int64{1800, 604800, 0, 0})

	// A PHP notice before the clock's answer does not hide it.
	w = newSwitchWP(map[string]string{callCronList: "[]"})
	w.answers[callClock] = "PHP Deprecated: something in wp-config.php\n1800000000"
	schedule, err = ops.ListCronEvents(t.Context(), env, site, withWP(opts, w))
	testutil.NoError(t, err)
	testutil.Equal(t, "clock after a notice", schedule.Now, time.Unix(siteClock, 0))

	w = newSwitchWP(map[string]string{callCronList: "Error: no"})
	_, err = ops.ListCronEvents(t.Context(), env, site, withWP(opts, w))
	testutil.True(t, "unreadable", err != nil)
}

func TestRunDueCron(t *testing.T) {
	t.Parallel()

	env, site, opts := maintEnv(t, "", "")
	w := newSwitchWP(map[string]string{
		callCronList: cronList,
		callCronRun: "Executed the cron event 'publish_future_post' in 0.01s.\n" +
			"Executed the cron event 'wp_scheduled_delete' in 0.02s.\nSuccess: Executed a total of 2 cron events.",
	})

	var log logs

	res, err := ops.RunDueCron(t.Context(), env, site, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "run", res, ops.CronRun{Due: 2, Ran: true, Busy: false})
	testutil.DeepEqual(t, "changes", w.changes(), []string{callCronRun})
	testutil.Contains(t, "log", log.String(),
		"$ wp cron event run --due-now --exec=define('WP_CRON_LOCK_TIMEOUT', 0);", "Executed the cron event")

	// Another run holds doing_cron: wp-cli warns on stderr, prints nothing
	// on stdout and exits 0.
	w = newSwitchWP(map[string]string{callCronList: cronList, callCronRun: ""})
	res, err = ops.RunDueCron(t.Context(), env, site, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "busy", res, ops.CronRun{Due: 2, Ran: false, Busy: true})
	testutil.Contains(t, "busy log", log.String(), "Another WP-Cron run is in progress")

	w = newSwitchWP(map[string]string{callCronList: cronList})
	w.fail = callCronRun
	_, err = ops.RunDueCron(t.Context(), env, site, withWP(opts, w), log.progress())
	testutil.ErrorIs(t, err, errMaintWP)

	w = newSwitchWP(map[string]string{callCronList: `[{"hook":"later","time":1800003600,"recurrence":"1 hour"}]`})
	res, err = ops.RunDueCron(t.Context(), env, site, withWP(opts, w), log.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "nothing due", res, ops.CronRun{Due: 0, Ran: false, Busy: false})
	testutil.Equal(t, "nothing ran", len(w.changes()), 0)
}
