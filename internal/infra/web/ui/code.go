package ui

import (
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// CodeView is the section on a site's code: where it lives, its newest
// builds, whether the environment gets them by itself, and how the last
// automatic update went.
type CodeView struct {
	// Failed says the code could not be read; nothing else is known.
	Failed bool
	// NotFound says the code project does not exist, or the token may not
	// read it.
	NotFound bool
	// Project is the project's path and ProjectURL its page.
	Project, ProjectURL string
	// Branch is the branch whose builds count.
	Branch string
	// Last is the newest build of Branch, whatever its result; nil when
	// there is none.
	Last *BuildView
	// Good is the newest successful build when it is not Last; nil
	// otherwise.
	Good *BuildView
	// Engineering shows the commits, for people with deploy.
	Engineering bool
	// AutoDeploy says this environment gets every new build by itself.
	AutoDeploy bool
	// DeployLabel names the environment that gets them, when it is another
	// one; empty when none does.
	DeployLabel string
	// Waiting says, in the page's language, why the automatic updates of
	// the site wait here; empty when they do not.
	Waiting string
	// Result is the last automatic update of the site here; nil when there
	// was none since the server started.
	Result *AutoDeployView
	// Now is the time the section is written at.
	Now time.Time
}

// BuildView is one pipeline of a site's code.
type BuildView struct {
	// Status is the Git host's status, e.g. success or failed.
	Status string
	// Commit is the short commit it built.
	Commit string
	// At is when its status last changed.
	At time.Time
	// URL is its page on the Git host.
	URL string
}

// AutoDeployView is the last automatic update of a site.
type AutoDeployView struct {
	// OK says it succeeded.
	OK bool
	// Tag is the image tag it put on the site.
	Tag string
	// At is when it ended.
	At time.Time
	// TaskURL is its progress page, while the server still holds it; empty
	// after.
	TaskURL string
}

// buildText says a build's status in l, with the class of its badge.
func buildText(l i18n.Lang, status string) (string, string) {
	switch status {
	case "success":
		return l.T(i18n.BuildSucceeded), badgeOK
	case "failed":
		return l.T(i18n.BuildFailed), badgeBad
	case "running":
		return l.T(i18n.BuildRunning), badgeWarn
	case "created", "pending", "preparing", "waiting_for_resource", "scheduled", "manual":
		return l.T(i18n.BuildWaiting), badgePlain
	case "canceled", "canceling":
		return l.T(i18n.BuildCanceled), badgePlain
	case "skipped":
		return l.T(i18n.BuildSkipped), badgePlain
	default:
		return l.T(i18n.Unknown), badgePlain
	}
}

// buildBadge is the class of a build's badge.
func buildBadge(l i18n.Lang, status string) string {
	_, class := buildText(l, status)

	return class
}

// buildWords says a build's status in l.
func buildWords(l i18n.Lang, status string) string {
	text, _ := buildText(l, status)

	return text
}

// resultBadge is the class of an automatic update's badge.
func resultBadge(ok bool) string {
	if ok {
		return badgeOK
	}

	return badgeBad
}

// resultWords says how an automatic update ended in l.
func resultWords(l i18n.Lang, ok bool) string {
	if ok {
		return l.T(i18n.ActivitySucceeded)
	}

	return l.T(i18n.ActivityFailed)
}
