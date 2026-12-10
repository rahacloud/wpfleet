package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// tagOrUnknown is a tag, or "unknown" in l for an empty one.
func tagOrUnknown(l i18n.Lang, tag string) string {
	if tag == "" {
		return l.T(i18n.Unknown)
	}

	return tag
}

// readyOrUnknown is a readiness ("1/1") in the digits of l, or "unknown" in
// l for an empty one.
func readyOrUnknown(l i18n.Lang, ready string) string {
	if ready == "" {
		return l.T(i18n.Unknown)
	}

	up, all, ok := strings.Cut(ready, "/")
	a, errA := strconv.Atoi(up)
	b, errB := strconv.Atoi(all)

	if !ok || errA != nil || errB != nil {
		return ready
	}

	return l.Int(a) + "/" + l.Int(b)
}

// backupText says in words when a backup last succeeded, that none did yet,
// that backups are off, or, when unknown, that their state could not be
// read: a cluster that cannot be read must never read as "Backups are off".
func backupText(l i18n.Lang, unknown, enabled bool, last *time.Time, now time.Time) string {
	switch {
	case unknown:
		return l.T(i18n.BackupsUnknown)
	case !enabled:
		return l.T(i18n.BackupsOff)
	case last == nil:
		return l.T(i18n.NotBackedUpYet)
	default:
		return l.T(i18n.BackedUpAgo, l.Ago(*last, now))
	}
}

// The badge classes: a state that is well, one that needs a look, one that
// is wrong, and one that is none of these, such as an unknown state. The text
// always says the state as well.
const (
	badgeOK    = "wf-badge wf-badge-ok"
	badgeWarn  = "wf-badge wf-badge-warn"
	badgeBad   = "wf-badge wf-badge-bad"
	badgePlain = "wf-badge"
)

// backupBadge is the badge class of a site's backup state: a site never
// backed up while backups are on is a warning.
func backupBadge(unknown, enabled bool, last *time.Time) string {
	if !unknown && enabled && last == nil {
		return badgeWarn
	}

	return badgePlain
}

// healthText names a health in l.
func healthText(l i18n.Lang, h Health) string {
	switch h {
	case HealthOnline:
		return l.T(i18n.StatusOnline)
	case HealthStarting:
		return l.T(i18n.StatusStarting)
	case HealthDown:
		return l.T(i18n.StatusDown)
	case HealthUnknown:
	}

	return l.T(i18n.StatusUnknown)
}

// healthBadge is the badge class of a health. The text always says the
// state as well, so the color is never the only sign.
func healthBadge(h Health) string {
	switch h {
	case HealthOnline:
		return badgeOK
	case HealthStarting:
		return badgeWarn
	case HealthDown:
		return badgeBad
	case HealthUnknown:
	}

	return "wf-badge"
}

// healthMark is a sign in front of a health's text, so the states differ in
// shape too, for people who do not see the colors.
func healthMark(h Health) string {
	switch h {
	case HealthOnline:
		return "●"
	case HealthStarting:
		return "◐"
	case HealthDown:
		return "○"
	case HealthUnknown:
	}

	return "?"
}

// yesNo is yes or no in l.
func yesNo(l i18n.Lang, b bool) string {
	if b {
		return l.T(i18n.Yes)
	}

	return l.T(i18n.No)
}

// siteCount counts sites in l.
func siteCount(l i18n.Lang, n int) string {
	return l.Count(n, i18n.SiteCountOne, i18n.SiteCountMany)
}

// newTab is a link's accessible name that says it opens a new tab.
func newTab(l i18n.Lang, text string) string {
	return l.T(i18n.OpensInNewTab, text)
}

// taskHeading heads the progress page of an action in plain words. An
// action without a heading of its own, such as a login, gets the generic
// title.
func taskHeading(l i18n.Lang, t TaskView) string {
	key, ok := map[Action]i18n.Key{
		ActionDeploy:          i18n.TaskHeadingDeploy,
		ActionPromote:         i18n.TaskHeadingPromote,
		ActionBackup:          i18n.TaskHeadingBackup,
		ActionRestore:         i18n.TaskHeadingRestore,
		ActionRollback:        i18n.TaskHeadingRollback,
		ActionConfigure:       i18n.TaskHeadingConfigure,
		ActionUpdateDB:        i18n.TaskHeadingUpdateDB,
		ActionFlush:           i18n.TaskHeadingFlush,
		ActionPlugin:          i18n.TaskHeadingPlugin,
		ActionMaintenanceMode: i18n.TaskHeadingMaintenanceMode,
		ActionSearch:          i18n.TaskHeadingSearch,
		ActionCron:            i18n.TaskHeadingCron,
		ActionCreate:          i18n.TaskHeadingCreate,
		ActionRemove:          i18n.TaskHeadingRemove,
		ActionRestart:         i18n.TaskHeadingRestart,
		ActionAutoDeploy:      i18n.TaskHeadingAutoDeploy,
	}[t.Action]
	if !ok {
		return l.T(i18n.TaskTitle, t.Action.Label(l), t.Site, t.EnvLabel)
	}

	return l.T(key, t.Site, t.EnvLabel)
}

// stampID is the id of a backup's radio button.
func stampID(stamp string) string {
	return "backup-" + stamp
}

// messageRole is the ARIA role of a message: an alert for a refusal or an
// error, a status otherwise.
func messageRole(bad bool) string {
	if bad {
		return "alert"
	}

	return "status"
}
