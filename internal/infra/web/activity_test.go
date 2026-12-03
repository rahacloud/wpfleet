package web_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// errHistory is the fake's failure to read the history.
var errHistory = errors.New("the clone has no history")

// fakeActivity is what the fake answers Activity with.
type fakeActivity struct {
	commits []activity.Commit
	err     error
}

// Activity keeps the fake's commits as ops.Activity does: the filter and
// visible decide, newest first, up to limit.
func (o *fakeOps) Activity(
	_ context.Context, filter activity.Filter, visible func(activity.Touch) bool, limit int,
) ([]activity.Commit, error) {
	o.record("Activity", filter.Env, filter.Site)

	if o.activity.err != nil {
		return nil, o.activity.err
	}

	var kept []activity.Commit

	for _, c := range o.activity.commits {
		if len(kept) == limit {
			break
		}

		if k, ok := filter.Keep(c, visible); ok {
			kept = append(kept, k)
		}
	}

	return kept, nil
}

// Commits of every kind the activity page tells apart.
const (
	devBlogSHA   = "1111111111111111111111111111111111111111"
	stagShopSHA  = "2222222222222222222222222222222222222222"
	sharedSHA    = "3333333333333333333333333333333333333333"
	platformSHA  = "4444444444444444444444444444444444444444"
	bothSHA      = "5555555555555555555555555555555555555555"
	commitAuthor = "Sara Editor"
)

// fleetCommit is a commit of Sara's that touched touches.
func fleetCommit(sha, subject string, touches ...activity.Touch) activity.Commit {
	return activity.Commit{
		SHA: sha, Author: commitAuthor, Email: "sara@example.com",
		When: time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC), Subject: subject, Touches: touches,
		Withheld: false,
	}
}

// withCommits gives the harness's fleet a commit of each kind, newest first.
func withCommits(h *harness) {
	h.ops.activity.commits = []activity.Commit{
		fleetCommit(bothSHA, "Raise the PHP memory of blog and shop",
			activity.Touch{Env: envDev, Site: siteBlog}, activity.Touch{Env: envStaging, Site: siteShop}),
		fleetCommit(platformSHA, "Change the brand", activity.Touch{Env: "", Site: ""}),
		fleetCommit(sharedSHA, "Share staging's PHP limits", activity.Touch{Env: envStaging, Site: ""}),
		fleetCommit(stagShopSHA, "Publish shop to staging", activity.Touch{Env: envStaging, Site: siteShop}),
		fleetCommit(devBlogSHA, "Change the settings of blog", activity.Touch{Env: envDev, Site: siteBlog}),
	}
}

// runDeploy deploys site in env as the platform team and follows it to its
// end, so the server holds a finished task.
func runDeploy(t *testing.T, h *harness, env, site string) string {
	t.Helper()

	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, "/sites/"+env+"/"+site+"/deploy", form(csrf), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	task := w.Header().Get("Location")
	h.events(task, cookie)

	return task
}

func TestActivityLinkInTheHeader(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	cookie, _ := h.as(editor(), "")

	page := h.request(http.MethodGet, "/", nil, cookie).Body.String()
	testutil.Contains(t, "header", page, `href="/activity"`, ">Activity</a>")

	page = h.request(http.MethodGet, "/auth/signin", nil, nil).Body.String()
	testutil.NotContains(t, "no link before sign-in", page, `href="/activity"`)
}

func TestActivityShowsOnlyWhatThePersonMayView(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	withCommits(h)

	devTask := runDeploy(t, h, envDev, siteBlog)
	stagingTask := runDeploy(t, h, envStaging, siteShop)

	// The editor may view staging only.
	cookie, _ := h.as(editor(), "")
	w := h.request(http.MethodGet, "/activity", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)

	page := w.Body.String()
	testutil.Contains(t, "editor's page", page,
		"Actions on this server", "the last 100 that ended", "A restart of the server forgets them",
		"Platform Person", "ops@example.com", `href="`+stagingTask+`"`, `href="/sites/staging/shop"`, "Done",
		"Changes saved in Git", "shop in staging", "Every site in staging", "Publish shop to staging", commitAuthor,
		`hx-get="/activity/tasks"`, `hx-trigger="every 5s"`)
	testutil.NotContains(t, "no development task", page, devTask)
	testutil.NotContains(t, "no development commit", page, "Change the settings of blog")
	testutil.NotContains(t, "no platform commit", page, "Change the brand")
	testutil.NotContains(t, "no commit hash for an editor", page, stagShopSHA[:8])
	testutil.Contains(t, "a commit with a hidden site", page, "It also changed sites you cannot see")
	testutil.NotContains(t, "its subject withheld", page, "Raise the PHP memory of blog and shop")
	testutil.NotContains(t, "no development choice", page, `<option value="development"`)

	// The platform team sees all of it, with the short commits.
	cookie, _ = h.as(platform(), "")
	page = h.request(http.MethodGet, "/activity", nil, cookie).Body.String()
	testutil.NotContains(t, "nothing withheld from the platform team", page, "It also changed sites you cannot see")
	testutil.Contains(t, "platform's page", page, devTask, stagingTask, "Platform settings",
		"Raise the PHP memory of blog and shop",
		"blog in development", platformSHA[:8], devBlogSHA[:8], `<option value="development"`)
}

func TestActivityFilters(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	withCommits(h)

	devTask := runDeploy(t, h, envDev, siteBlog)
	stagingTask := runDeploy(t, h, envStaging, siteShop)

	cookie, _ := h.as(platform(), "")
	page := h.request(http.MethodGet, "/activity?env=staging&site=shop", nil, cookie).Body.String()
	testutil.Contains(t, "filtered", page, stagingTask, "Publish shop to staging", "Every site in staging",
		`<option value="staging" selected>`, `<option value="shop" selected>`,
		`hx-get="/activity/tasks?env=staging&amp;site=shop"`)
	testutil.NotContains(t, "the other task", page, devTask)
	testutil.NotContains(t, "the other commit", page, "Change the settings of blog")
	testutil.NotContains(t, "the platform commit", page, "Change the brand")

	calls := h.ops.called("Activity")
	testutil.DeepEqual(t, "filter", calls[len(calls)-1].args, []string(nil))
	testutil.Equal(t, "env", calls[len(calls)-1].env, envStaging)
	testutil.Equal(t, "site", calls[len(calls)-1].site, siteShop)

	// A removed site's history can still be asked for; the shared values
	// reached it too.
	page = h.request(http.MethodGet, "/activity?site=news", nil, cookie).Body.String()
	testutil.Contains(t, "removed site", page, `<option value="news" selected>`, "Every site in staging",
		"No actions in the last hour.")
	testutil.NotContains(t, "another site's commit", page, "Publish shop to staging")

	for _, query := range []string{"env=nowhere", "site=Not_A_Site"} {
		w := h.request(http.MethodGet, "/activity?"+query, nil, cookie)
		testutil.Equal(t, query, w.Code, http.StatusBadRequest)
	}
}

func TestActivityTasksFragment(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	stagingTask := runDeploy(t, h, envStaging, siteShop)

	cookie, _ := h.as(editor(), "")
	w := h.request(http.MethodGet, "/activity/tasks?env=staging", nil, cookie, "Hx-Request", "true")
	testutil.Equal(t, "status", w.Code, http.StatusOK)

	fragment := w.Body.String()
	testutil.Contains(t, "fragment", fragment, stagingTask, `hx-get="/activity/tasks?env=staging"`,
		`hx-trigger="every 5s"`, `hx-swap="outerHTML"`)
	testutil.NotContains(t, "only the fragment", fragment, "<html")

	w = h.request(http.MethodGet, "/activity/tasks?env=development", nil, cookie, "Hx-Request", "true")
	testutil.Contains(t, "nothing the editor may view", w.Body.String(), "No actions in the last hour.")

	w = h.request(http.MethodGet, "/activity/tasks", nil, nil, "Hx-Request", "true")
	testutil.Equal(t, "no session", w.Code, http.StatusUnauthorized)
}

func TestActivityWhenTheHistoryFails(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.ops.activity.err = errHistory

	cookie, _ := h.as(editor(), "fa")
	w := h.request(http.MethodGet, "/activity", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "persian page", w.Body.String(), "فعالیت\u200cها", "کارهای این سرور",
		"در یک ساعت گذشته کاری انجام نشده است.")
	testutil.True(t, "says the history failed", strings.Contains(w.Body.String(), "wf-badge-bad"))
}
