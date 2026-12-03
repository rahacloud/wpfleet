package ui

import (
	"net/url"

	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// ActivityPath is the activity page.
const ActivityPath = "/activity"

// ActivityTasksPath is the fragment of the actions on the activity page,
// which the page loads again every few seconds.
const ActivityTasksPath = ActivityPath + "/tasks"

// ActivityQuery is the query of the activity page and its fragment for a
// filter by environment and site; either may be empty.
func ActivityQuery(env, site string) string {
	q := url.Values{}
	if env != "" {
		q.Set("env", env)
	}

	if site != "" {
		q.Set("site", site)
	}

	if len(q) == 0 {
		return ""
	}

	return "?" + q.Encode()
}

// ActivityView is the activity page: who did what on the sites a person may
// see, as actions on the server and as commits in Git.
type ActivityView struct {
	// Env and Site are the filter; empty shows every one.
	Env, Site string
	// Envs are the environments to filter by, in the person's language.
	Envs []ActivityOption
	// Sites are the sites to filter by.
	Sites []string
	// Tasks are the actions the server holds.
	Tasks ActivityTasks
	// Commits are the newest commits the person may see.
	Commits []ActivityCommit
	// CommitsFailed says the history could not be read.
	CommitsFailed bool
	// CommitLimit is how many commits the page lists at most.
	CommitLimit int
}

// ActivityOption is one choice of the filter: its value and its label.
type ActivityOption struct {
	// Value is what the query carries; Label what the person reads.
	Value, Label string
}

// ActivityTasks are the actions the server holds in memory, with the
// address the page loads them again from.
type ActivityTasks struct {
	// URL is the fragment with the same filter.
	URL string
	// Rows are the actions, the running ones first.
	Rows []ActivityTask
	// Kept is how many finished actions the server keeps at most.
	Kept int
}

// TaskState is how far an action got.
type TaskState int

// The states of an action.
const (
	// TaskRunning is an action still running.
	TaskRunning TaskState = iota
	// TaskSucceeded is an action that ended well.
	TaskSucceeded
	// TaskFailed is an action that failed.
	TaskFailed
)

// text names the state in l.
func (s TaskState) text(l i18n.Lang) string {
	switch s {
	case TaskSucceeded:
		return l.T(i18n.ActivitySucceeded)
	case TaskFailed:
		return l.T(i18n.ActivityFailed)
	case TaskRunning:
	}

	return l.T(i18n.ActivityRunning)
}

// badge is the state's badge class; the state is in words as well.
func (s TaskState) badge() string {
	switch s {
	case TaskSucceeded:
		return badgeOK
	case TaskFailed:
		return badgeBad
	case TaskRunning:
	}

	return badgeWarn
}

// ActivityTask is one action, in the person's language.
type ActivityTask struct {
	// Person names who started it, and Email is their address.
	Person, Email string
	// Action names what it does.
	Action string
	// EnvLabel names the environment; Site is the site and SiteURL its page.
	EnvLabel, Site, SiteURL string
	// Started says when it started, and Duration how long it ran or has run.
	Started, Duration string
	// State is how far it got.
	State TaskState
	// URL is its progress page.
	URL string
}

// ActivityCommit is one commit, in the person's language.
type ActivityCommit struct {
	// When says when it was made.
	When string
	// Author names who made it, and Email is their address.
	Author, Email string
	// Subject is the first line of its message, empty when Withheld.
	Subject string
	// Withheld says it also changed sites the person cannot see, so its
	// subject, which may name them, is not shown.
	Withheld bool
	// SHA is the short commit, only for people with deploy on what it
	// touched; empty otherwise.
	SHA string
	// Touches are what it changed that the person may see.
	Touches []ActivityTouch
}

// ActivityTouch is one part of the fleet a commit changed: a site, which
// links its page, or the shared settings, which have none.
type ActivityTouch struct {
	// Text names it; URL is the site's page, empty for the rest.
	Text, URL string
}
