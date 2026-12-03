package ui

import (
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// The states of a site's database, as the maintenance section and a card
// show them.
const (
	// DatabaseUnknown is a database whose version could not be read.
	DatabaseUnknown DatabaseState = iota
	// DatabaseCurrent is a database at the version the code needs.
	DatabaseCurrent
	// DatabaseOutdated is a database older than the code, which WordPress's
	// database update brings up to date.
	DatabaseOutdated
)

// DatabaseState is whether a site's database needs WordPress's database
// update.
type DatabaseState int

// MaintenanceView is the maintenance section of a site's page, for people
// with maintain: the database's state with "Update database", "Clear cache
// and refresh permalinks", and the installed plugins to turn on or off.
type MaintenanceView struct {
	// Env and Site name the site.
	Env, Site string
	// CSRF is the session's token for the forms.
	CSRF string
	// Database is the database's state.
	Database DatabaseState
	// CanBackUp offers a backup before the database update: the fleet has a
	// bucket and the site's backups are on.
	CanBackUp bool
	// PluginsFailed says the plugins could not be listed.
	PluginsFailed bool
	// Plugins are the installed plugins, by name.
	Plugins []PluginRow
}

// PluginRow is one installed plugin.
type PluginRow struct {
	// Name is the plugin's name for wp-cli, which the forms send.
	Name string
	// Title is its name for people; empty shows Name.
	Title string
	// Version is the version in its header.
	Version string
	// Active says it runs on the site.
	Active bool
	// Network says it runs on every site of a multisite network.
	Network bool
	// Fixed says it cannot be turned on or off: a must-use plugin or a
	// drop-in.
	Fixed bool
}

// Label is how the plugin is named to people.
func (p PluginRow) Label() string {
	if p.Title != "" {
		return p.Title
	}

	return p.Name
}

// The states of a site-wide switch, as the WordPress section shows them.
const (
	// SwitchUnknown is a switch whose state could not be read.
	SwitchUnknown SwitchState = iota
	// SwitchOff is a switch that is off.
	SwitchOff
	// SwitchOn is a switch that is on.
	SwitchOn
)

// SwitchState is whether a site-wide switch is on: maintenance mode, or
// hiding the site from search engines.
type SwitchState int

// The lengths of time a recurrence is said in.
const (
	secondsPerMinute = 60
	secondsPerHour   = 60 * secondsPerMinute
	secondsPerDay    = 24 * secondsPerHour
)

// WordPressView is the section of a site's page on what visitors and search
// engines get and on the scheduled tasks, for everyone who may see the
// site; the switches and the button are for people with maintain.
type WordPressView struct {
	// Env and Site name the site.
	Env, Site string
	// CSRF is the session's token for the forms.
	CSRF string
	// Live says the environment is the one visitors see.
	Live bool
	// CanChange shows the switches and the button: the person has maintain.
	CanChange bool
	// Mode is WordPress's maintenance mode.
	Mode SwitchState
	// Hidden is whether the site asks search engines not to list it.
	Hidden SwitchState
	// CronFailed says the scheduled tasks could not be read.
	CronFailed bool
	// Now is the site's time when the tasks were read.
	Now time.Time
	// Cron are the scheduled tasks, soonest first.
	Cron []CronRow
	// Due and Overdue count the tasks whose time has come, and those more
	// than a quarter of an hour late.
	Due, Overdue int
}

// CronRow is one scheduled task.
type CronRow struct {
	// Hook is the task's name in WordPress.
	Hook string
	// Next is when it runs next.
	Next time.Time
	// Interval is the seconds between two runs; 0 runs once.
	Interval int64
	// Due says its time has come; Overdue that it is well past it.
	Due, Overdue bool
}

// every says how often a task runs, in l.
func every(l i18n.Lang, seconds int64) string {
	switch {
	case seconds <= 0:
		return l.T(i18n.CronOnce)
	case seconds%secondsPerDay == 0:
		return everyIn(l, seconds/secondsPerDay, i18n.EveryDay, i18n.EveryDays)
	case seconds%secondsPerHour == 0:
		return everyIn(l, seconds/secondsPerHour, i18n.EveryHour, i18n.EveryHours)
	case seconds%secondsPerMinute == 0:
		return everyIn(l, seconds/secondsPerMinute, i18n.EveryMinute, i18n.EveryMinutes)
	default:
		return l.T(i18n.EverySeconds, l.Int(seconds))
	}
}

// everyIn is "every" with one unit, or n of them.
func everyIn(l i18n.Lang, n int64, one, many i18n.Key) string {
	if n == 1 {
		return l.T(one)
	}

	return l.T(many, l.Int(n))
}
