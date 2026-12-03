package web_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// rollbackPath is the page that asks before rolling blog in staging back.
const rollbackPath = "/sites/staging/blog/rollback"

// The history offers a rollback on every version but the newest, which is
// the file as it is now.
func TestHistoryOffersRollback(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.repo.log = []gitrepo.LogEntry{
		{
			SHA: newCommit, Author: editorName, Email: editorEmail,
			When: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC), Subject: "Use the new theme",
		},
		{
			SHA: oldCommit, Author: editorName, Email: editorEmail,
			When: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), Subject: "Use the old theme",
		},
	}
	cookie, _ := h.as(platform(), "")

	page := h.request(http.MethodGet, "/sites/staging/blog/history", nil, cookie).Body.String()
	testutil.Contains(t, "history", page, "Roll back to this version", `href="`+rollbackPath+"?to="+oldCommit+`"`)
	testutil.NotContains(t, "the newest is not offered", page, "?to=0123456789abcdef")

	cookie, _ = h.as(platform(), "fa")
	page = h.request(http.MethodGet, "/sites/staging/blog/history", nil, cookie).Body.String()
	testutil.Contains(t, "Persian history", page, i18n.Persian.T(i18n.RollbackToThis))
}

// The link leads to a page that shows what changes, secrets kept, and asks;
// only its button rolls back.
func TestRollbackAsksFirst(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	cookie, _ := h.as(platform(), "")

	w := h.request(http.MethodGet, rollbackPath+"?to="+oldCommit, nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)

	page := w.Body.String()
	testutil.Contains(t, "confirmation", page, "Roll blog back to an earlier version?", "Use the old theme",
		"fedcba98", "+theme: old",
		"The database settings (its server, name, user and password) and the WordPress keys stay as they are now",
		`action="`+rollbackPath+`"`, `name="to" value="`+oldCommit+`"`, `name="expect" value="`+planDigest+`"`,
		`data-action="rollback"`, "Roll back now", `href="/sites/staging/blog">Cancel`)
	testutil.NotContains(t, "staging is not live", page, "is the live site")
	testutil.DeepEqual(t, "planned", h.ops.called("PlanRollback")[0].args, []string{oldCommit})
	testutil.Equal(t, "nothing rolled back yet", len(h.ops.called("Rollback")), 0)
	testutil.Equal(t, "nothing deployed yet", len(h.ops.called("Deploy")), 0)

	cookie, _ = h.as(platform(), "fa")
	page = h.request(http.MethodGet, rollbackPath+"?to="+oldCommit, nil, cookie).Body.String()
	testutil.Contains(t, "Persian", page, i18n.Persian.T(i18n.RollbackNow), i18n.Persian.T(i18n.RollbackSecretsKept))
}

// Production is the live site, so its page says visitors see it at once.
func TestRollbackOnTheLiveSiteWarns(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	cookie, _ := h.as(platform(), "")

	page := h.request(http.MethodGet, "/sites/production/blog/rollback?to="+oldCommit, nil, cookie).Body.String()
	testutil.Contains(t, "live", page, "production is the live site: visitors see the earlier version")
}

// The page refuses people without deploy and a version that is not a full
// commit hash, and has no button when there is nothing to change or the
// version cannot be used.
func TestRollbackPageRefusals(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	editorCookie, _ := h.as(editor(), "")
	w := h.request(http.MethodGet, rollbackPath+"?to="+oldCommit, nil, editorCookie)
	testutil.Equal(t, "editor", w.Code, http.StatusForbidden)

	cookie, _ := h.as(platform(), "")

	w = h.request(http.MethodGet, rollbackPath+"?to=HEAD~1", nil, cookie)
	testutil.Equal(t, "not a hash", w.Code, http.StatusBadRequest)

	w = h.request(http.MethodGet, "/sites/staging/nothing/rollback?to="+oldCommit, nil, cookie)
	testutil.Equal(t, "unknown site", w.Code, http.StatusNotFound)

	testutil.Equal(t, "no plans", len(h.ops.called("PlanRollback")), 0)

	h.ops.rollback.plan.Changed, h.ops.rollback.plan.Diff = false, ""
	page := h.request(http.MethodGet, rollbackPath+"?to="+oldCommit, nil, cookie).Body.String()
	testutil.Contains(t, "nothing", page, "blog in staging already has the settings of this version")
	testutil.NotContains(t, "nothing", page, `data-action="rollback"`)

	h.ops.rollback.planErr = gitrepo.ErrNoFile
	w = h.request(http.MethodGet, rollbackPath+"?to="+oldCommit, nil, cookie)
	testutil.Equal(t, "unusable", w.Code, http.StatusUnprocessableEntity)
	testutil.Contains(t, "unusable", w.Body.String(), "The site cannot be rolled back to this version.",
		"the commit does not have the file")
	testutil.NotContains(t, "unusable", w.Body.String(), `data-action="rollback"`)

	// The commit could not be read, so the page shows only its hash and no
	// time, author or change that would misdate it.
	testutil.Contains(t, "unusable", w.Body.String(), "fedcba98")
	testutil.NotContains(t, "no time", w.Body.String(), "<dt>"+i18n.English.T(i18n.WhenLabel)+"</dt>")
	testutil.NotContains(t, "no author", w.Body.String(), "<dt>"+i18n.English.T(i18n.AuthorLabel)+"</dt>")
}

func TestRollbackCommitsAsThePersonAndDeploys(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit, "expect", planDigest), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie)
	testutil.Contains(t, "events", events.Body.String(), "Rolled back as commit c0ffee10.", "Deployed revision 4")

	h.wait()

	testutil.Equal(t, "synced before planning", h.repo.syncCount(), 1)
	testutil.Equal(t, "commits", len(h.repo.commits), 1)

	commit := h.repo.commits[0]
	testutil.DeepEqual(t, "author", commit.author, gitrepo.Signature{Name: platform().Name, Email: platform().Email})
	testutil.DeepEqual(t, "files", commit.files, []string{stagingBlogFile})
	testutil.Contains(t, "message", commit.msg, "Roll back blog in staging to fedcba98",
		stagingBlogFile+" goes back as commit "+oldCommit+" left it (Use the old theme)",
		"database settings and salts kept", "Requested in wpfleet by Platform Person")

	rollbacks := h.ops.called("Rollback")
	testutil.DeepEqual(t, "rolled back in the clone", rollbacks[0].args, []string{oldCommit, h.repo.dir})

	deploys := h.ops.called("Deploy")
	testutil.DeepEqual(t, "deployed the new commit", deploys[0].args, []string{h.repo.head})

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "rollback")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "commit", rec.Commit, h.repo.head)
	testutil.Equal(t, "detail", rec.Detail, "to "+oldCommit)
}

// Someone pushed the same rollback after the page was shown, which only
// the sync showed: the plan changes nothing, so its digest is not the one
// the person confirmed, as ops.PlanRollback computes it. Nothing is
// committed and the commit the branch holds is deployed.
func TestRollbackWithoutChangeOnlyDeploys(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.ops.rollback.plan.Changed, h.ops.rollback.plan.Digest = false, movedDigest
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit, "expect", planDigest), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"The site already has these settings")

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 1)
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultOK)
}

// The site file changed after the person saw the diff: the rollback they
// confirmed is not the one the branch would get, so nothing happens.
func TestRollbackRefusesAnotherDiff(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.ops.rollback.plan.Digest = movedDigest
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit, "expect", planDigest), cookie)
	testutil.Contains(t, "events", h.events(w.Header().Get("Location"), cookie).Body.String(),
		"changed since you looked at them")

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "rollbacks", len(h.ops.called("Rollback")), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Contains(t, "detail", rec.Detail, "to "+oldCommit, "changed since the rollback was shown")
}

// The branch moved between the plan and the commit: nothing is committed
// under a message that describes the older plan.
func TestRollbackRefusesAMovedBranch(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	moved := h.ops.rollback.plan
	moved.Digest = movedDigest
	h.ops.rollback.applied = &moved
	cookie, csrf := h.as(platform(), "")

	h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit, "expect", planDigest), cookie)
	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultFailed)
}

// Someone else made the same change between the plan and the commit: the
// edit finds nothing to change, and the rollback deploys their commit.
func TestRollbackAlreadyDoneByOthersDeploys(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	done := h.ops.rollback.plan
	done.Changed = false
	h.ops.rollback.applied = &done
	cookie, csrf := h.as(platform(), "")

	h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit, "expect", planDigest), cookie)
	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 1)
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultOK)
}

// A rollback needs deploy, a chosen version and the digest of what was
// shown; each refusal is audited and starts nothing.
func TestRollbackRefusals(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	editorCookie, editorCSRF := h.as(editor(), "")
	w := h.request(http.MethodPost, rollbackPath, form(editorCSRF, "to", oldCommit, "expect", planDigest), editorCookie)
	testutil.Equal(t, "editor", w.Code, http.StatusForbidden)

	cookie, csrf := h.as(platform(), "")

	w = h.request(http.MethodPost, rollbackPath, form(csrf, "expect", planDigest), cookie)
	testutil.Equal(t, "no version", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "no version", w.Body.String(), "Choose a version to roll back to")

	w = h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit), cookie)
	testutil.Equal(t, "no digest", w.Code, http.StatusBadRequest)

	records := h.audit.all()
	testutil.Equal(t, "audit records", len(records), 3)

	for _, rec := range records {
		testutil.Equal(t, "action", rec.Action, "rollback")
		testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
	}

	testutil.Equal(t, "syncs", h.repo.syncCount(), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)
}

// A rollback takes the site's lock like any other action.
func TestRollbackWaitsForTheSite(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	release, err := h.locks.TryLock(envStaging, siteBlog, "deploy")
	testutil.NoError(t, err)

	defer release()

	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, rollbackPath, form(csrf, "to", oldCommit, "expect", planDigest), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusConflict)
	testutil.Equal(t, "result", h.audit.only(t).Result, audit.ResultBusy)
	testutil.Equal(t, "syncs", h.repo.syncCount(), 0)
}
