package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
)

// The answers of wp maintenance-mode status.
const (
	maintenanceActive    = "Maintenance mode is active."
	maintenanceNotActive = "Maintenance mode is not active."
)

// MaintenanceModeLimit is how long WordPress keeps maintenance mode on: it
// ignores a .maintenance file older than this, so the site comes back by
// itself, as it does after an interrupted update.
const MaintenanceModeLimit = 10 * time.Minute

// CronOverdueAfter is how long past its time an event must be to count as
// overdue. WP-Cron runs due events on a visit, so an event a few minutes
// late is normal on a quiet site; one later than this did not run although
// it should have.
const CronOverdueAfter = 15 * time.Minute

// ErrBadMaintenanceMode is returned when wp-cli's answer about maintenance
// mode cannot be read.
var ErrBadMaintenanceMode = errors.New("unreadable maintenance mode state")

// ErrBadSearchVisibility is returned when the blog_public option holds a
// value wpfleet does not know.
var ErrBadSearchVisibility = errors.New("unreadable search engine visibility")

// Switch is what turning a site-wide switch on or off did: maintenance mode,
// or hiding the site from search engines.
type Switch struct {
	// On is the state asked for.
	On bool `json:"on"`
	// Changed says wp-cli was asked to change it; false when it already was
	// as asked.
	Changed bool `json:"changed"`
}

// CronEvent is one scheduled WP-Cron event of a site.
type CronEvent struct {
	// Hook is the action the event runs.
	Hook string `json:"hook"`
	// Next is when it runs next.
	Next time.Time `json:"next"`
	// Recurrence is how often it repeats, in wp-cli's words ("1 hour"), or
	// "Non-repeating".
	Recurrence string `json:"recurrence"`
	// Interval is the time between two runs in seconds, as WordPress keeps
	// it; 0 for an event that runs once.
	Interval int64 `json:"interval"`
	// Due says its time has come.
	Due bool `json:"due"`
	// Overdue says it is more than CronOverdueAfter late, so WP-Cron did not
	// run it when it should have.
	Overdue bool `json:"overdue"`
}

// CronSchedule is a site's scheduled events, by the site's clock.
type CronSchedule struct {
	// Now is the site's time when the events were read.
	Now time.Time `json:"now"`
	// Events are the events, soonest first.
	Events []CronEvent `json:"events"`
}

// Due counts the events whose time has come.
func (s CronSchedule) Due() int {
	n := 0

	for _, e := range s.Events {
		if e.Due {
			n++
		}
	}

	return n
}

// Overdue counts the events that are more than CronOverdueAfter late.
func (s CronSchedule) Overdue() int {
	n := 0

	for _, e := range s.Events {
		if e.Overdue {
			n++
		}
	}

	return n
}

// cronLockOverride is the wp-cli flag that makes RunDueCron ignore the
// doing_cron lock a spawned WP-Cron request left behind.
const cronLockOverride = "--exec=define('WP_CRON_LOCK_TIMEOUT', 0);"

// CronRun is what RunDueCron did.
type CronRun struct {
	// Due is how many events were due when it started.
	Due int `json:"due"`
	// Ran says wp-cli ran them; false when none was due or another run
	// held WP-Cron's lock.
	Ran bool `json:"ran"`
	// Busy says wp-cli still found WP-Cron's lock held and ran nothing;
	// trying again later runs them. RunDueCron sets the lock timeout to 0,
	// so this is a safeguard for a wp-cli that checks the lock otherwise.
	Busy bool `json:"busy"`
}

// MaintenanceMode reads whether WordPress's maintenance mode is on (wp
// maintenance-mode status), which shows visitors the "briefly unavailable
// for scheduled maintenance" page. It is one file in WordPress's directory,
// so on a multisite it covers the whole network.
func MaintenanceMode(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions) (bool, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return false, err
	}

	return c.maintenanceMode(ctx)
}

// SetMaintenanceMode turns maintenance mode on or off (wp maintenance-mode
// activate or deactivate). A mode already as asked is left alone, since
// wp-cli refuses to activate it twice. WordPress ends the mode by itself
// after MaintenanceModeLimit.
func SetMaintenanceMode(
	ctx context.Context, env *Env, site fleet.Site, on bool, opts MaintainOptions, progress Progress,
) (Switch, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return Switch{}, err
	}

	now, err := c.maintenanceMode(ctx)
	if err != nil {
		return Switch{}, err
	}

	res := Switch{On: on, Changed: false}

	if now == on {
		c.log(progress, "Maintenance mode is already "+onOff(on)+".\n")

		return res, nil
	}

	verb := "deactivate"
	if on {
		verb = "activate"
	}

	err = c.run(ctx, progress, "maintenance-mode", verb)
	if err != nil {
		return res, fmt.Errorf("site %s: maintenance-mode %s: %w", site.Name, verb, err)
	}

	res.Changed = true

	return res, nil
}

// SearchHidden reads whether the site asks search engines not to index it:
// the blog_public option, 0 for hidden and 1 for visible, which WordPress
// calls "Discourage search engines from indexing this site".
func SearchHidden(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions) (bool, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return false, err
	}

	return c.searchHidden(ctx)
}

// SetSearchHidden hides the site from search engines or shows it again (wp
// option update blog_public 0 or 1). A site already as asked is left alone.
func SetSearchHidden(
	ctx context.Context, env *Env, site fleet.Site, hidden bool, opts MaintainOptions, progress Progress,
) (Switch, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return Switch{}, err
	}

	now, err := c.searchHidden(ctx)
	if err != nil {
		return Switch{}, err
	}

	res := Switch{On: hidden, Changed: false}

	if now == hidden {
		c.log(progress, "The site is already "+hiddenWord(hidden)+" search engines.\n")

		return res, nil
	}

	value := "1"
	if hidden {
		value = "0"
	}

	err = c.run(ctx, progress, "option", "update", "blog_public", value)
	if err != nil {
		return res, fmt.Errorf("site %s: setting blog_public: %w", site.Name, err)
	}

	res.Changed = true

	return res, nil
}

// ListCronEvents lists the site's scheduled WP-Cron events (wp cron event
// list), soonest first, and marks the due and the overdue ones by the
// site's own clock, so a wrong local clock cannot mark them.
func ListCronEvents(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions) (CronSchedule, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return CronSchedule{}, err
	}

	return c.cronEvents(ctx)
}

// RunDueCron runs the site's due WP-Cron events now (wp cron event run
// --due-now), for a site whose cron has not run because nobody visited it
// or page-load cron is off. wp-cli's output, one line per event, goes to
// progress. With no event due it runs nothing.
func RunDueCron(
	ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions, progress Progress,
) (CronRun, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return CronRun{}, err
	}

	schedule, err := c.cronEvents(ctx)
	if err != nil {
		return CronRun{}, err
	}

	res := CronRun{Due: schedule.Due(), Ran: false, Busy: false}

	if res.Due == 0 {
		c.log(progress, "No scheduled event is due; nothing to run.\n")

		return res, nil
	}

	// Every request to a site, the kubelet's probes included, makes
	// WordPress spawn WP-Cron: it takes the doing_cron lock for
	// WP_CRON_LOCK_TIMEOUT (60 s) and calls its own public address. Where
	// that call cannot leave the pod, nothing runs and the next probe takes
	// the lock again, so the lock is always held and a plain --due-now
	// skips every time. A lock timeout of 0, for this process only, lets the
	// run go ahead; WordPress's constants are defined only when not yet
	// defined, and --exec runs before WordPress loads.
	args := []string{"cron", "event", "run", "--due-now", cronLockOverride}
	c.log(progress, "$ wp "+strings.Join(args, " ")+"\n")

	out, err := c.output(ctx, args...)
	if err != nil {
		c.log(progress, err.Error()+"\n")

		return res, fmt.Errorf("site %s: running the due cron events: %w", site.Name, err)
	}

	if out != "" {
		c.log(progress, out+"\n")
	}

	// wp-cli ends a run with a Success line on stdout. When another run
	// holds the doing_cron lock it only warns on stderr, which a run that
	// went well drops, and exits 0 with nothing on stdout.
	if !strings.HasPrefix(lastLine(out), "Success:") {
		c.log(progress, "Another WP-Cron run is in progress; nothing ran.\n")

		res.Busy = true

		return res, nil
	}

	res.Ran = true

	return res, nil
}

// maintenanceMode reads wp maintenance-mode status.
func (c wpSite) maintenanceMode(ctx context.Context) (bool, error) {
	out, err := c.output(ctx, "maintenance-mode", "status")
	if err != nil {
		return false, fmt.Errorf("site %s: reading maintenance mode: %w", c.site, err)
	}

	switch lastLine(out) {
	case maintenanceActive:
		return true, nil
	case maintenanceNotActive:
		return false, nil
	default:
		return false, fmt.Errorf("site %s: %w: %q", c.site, ErrBadMaintenanceMode, out)
	}
}

// searchHidden reads the blog_public option. Old privacy plugins stored -1
// or -2 there for "only logged-in users", which hides the site too.
func (c wpSite) searchHidden(ctx context.Context) (bool, error) {
	out, err := c.output(ctx, "option", "get", "blog_public")
	if err != nil {
		return false, fmt.Errorf("site %s: reading blog_public: %w", c.site, err)
	}

	switch lastLine(out) {
	case "1":
		return false, nil
	case "0", "-1", "-2":
		return true, nil
	default:
		return false, fmt.Errorf("site %s: %w: %q", c.site, ErrBadSearchVisibility, out)
	}
}

// cronEvent is one event as wp cron event list writes it in JSON.
type cronEvent struct {
	Hook       string       `json:"hook"`
	Time       int64        `json:"time"`
	Recurrence string       `json:"recurrence"`
	Interval   cronInterval `json:"interval"`
}

// cronInterval is an event's interval in seconds as WordPress stored it.
// WordPress keeps what the plugin's schedule said, so besides an integer
// it can be a float (0.5 * HOUR_IN_SECONDS), a numeric string, or null and
// false for an event that runs once. One odd plugin must not hide every
// event, so an interval that is none of these reads as 0.
type cronInterval int64

// UnmarshalJSON reads any of the forms WordPress stores.
func (i *cronInterval) UnmarshalJSON(data []byte) error {
	text := strings.Trim(string(data), `"`)

	f, err := strconv.ParseFloat(text, 64)
	if err != nil || f < 0 {
		*i = 0

		return nil //nolint:nilerr // an interval wpfleet cannot read is shown as running once
	}

	*i = cronInterval(f)

	return nil
}

// cronEvents reads the site's clock and its scheduled events.
func (c wpSite) cronEvents(ctx context.Context) (CronSchedule, error) {
	now, err := serverTime(ctx, c.wp, c.pod, "--url="+c.url)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("site %s: %w", c.site, err)
	}

	out, err := c.output(ctx, "cron", "event", "list", "--format=json", "--fields=hook,time,recurrence,interval")
	if err != nil {
		return CronSchedule{}, fmt.Errorf("site %s: listing cron events: %w", c.site, err)
	}

	var raw []cronEvent

	err = json.Unmarshal([]byte(lastLine(out)), &raw)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("site %s: reading the cron events: %w", c.site, err)
	}

	schedule := CronSchedule{Now: now, Events: make([]CronEvent, 0, len(raw))}

	for _, e := range raw {
		next := time.Unix(e.Time, 0)
		schedule.Events = append(schedule.Events, CronEvent{
			Hook: e.Hook, Next: next, Recurrence: e.Recurrence, Interval: int64(e.Interval),
			Due: !next.After(now), Overdue: now.Sub(next) > CronOverdueAfter,
		})
	}

	slices.SortStableFunc(schedule.Events, func(a, b CronEvent) int { return a.Next.Compare(b.Next) })

	return schedule, nil
}

// onOff is "on" or "off".
func onOff(on bool) string {
	if on {
		return "on"
	}

	return "off"
}

// hiddenWord is how a site stands to search engines, before "search
// engines".
func hiddenWord(hidden bool) string {
	if hidden {
		return "hidden from"
	}

	return "visible to"
}
