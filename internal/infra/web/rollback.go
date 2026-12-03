package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// errRollbackMoved is the error of a rollback whose site file changed since
// the person saw its diff, or between its plan and its commit.
var errRollbackMoved = errors.New("the site file changed since the rollback was shown; review it again")

// rollbackURL is the page that asks before rolling site in env back to the
// commit sha.
func rollbackURL(env, site, sha string) string {
	return ui.ActionPath(env, site, "rollback") + "?to=" + url.QueryEscape(sha)
}

// rollbackPage asks before a rollback, for people with deploy: the version
// the site goes back to, the diff of its file with the secrets masked, and
// the one button that posts. The commit must be a full hash, as the history
// links it, so the page and the form name exactly one version.
func (s *Server) rollbackPage(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")
	sess := sessionOf(c)

	if !s.allows(sess, env, site, access.Deploy) {
		return echo.ErrForbidden
	}

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	to := c.QueryParam("to")
	if !plumbing.IsHash(to) {
		return echo.ErrBadRequest
	}

	envs, err := s.deps.Ops.Environments()
	if err != nil {
		return err
	}

	l := s.lang(c)
	order := chainOrder(envs)

	i := slices.IndexFunc(order, func(e Environment) bool { return e.Name == env })
	if i < 0 {
		return echo.ErrNotFound
	}

	view := ui.RollbackView{
		Env: env, Site: site, EnvLabel: order[i].In(l), Live: order[i].Live,
		To: to, Short: ui.ShortSHA(to), Author: "", When: time.Time{}, Subject: "",
		Changed: false, Diff: "", Digest: "", Error: "", Detail: "", CSRF: sess.CSRF,
	}
	status := http.StatusOK

	r, err := s.deps.Ops.PlanRollback(c.Request().Context(), env, site, to)
	if err != nil {
		s.log.WarnContext(c.Request().Context(), "planning a rollback", "env", env, "site", site, "to", to, "error", err)

		view.Error, view.Detail = l.T(i18n.RollbackUnavailable), err.Error()
		status = http.StatusUnprocessableEntity
	} else {
		view.Author, view.When, view.Subject = r.To.Author, r.To.When, r.To.Subject
		view.Changed, view.Diff, view.Digest = r.Changed, r.Diff, r.Digest
	}

	return render(c, status, ui.RollbackPage(s.page(c, l.T(i18n.RollbackTitle, site)), view))
}

// rollback puts the site's file back as the chosen commit held it, as a
// commit authored by the person, and deploys it. It needs deploy, and it
// refuses a rollback other than the one the person was shown: expect is
// the digest of that one.
func (s *Server) rollback(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionRollback, access.Deploy)
	if !ok {
		return err
	}

	to, expect := c.FormValue("to"), c.FormValue("expect")

	if !plumbing.IsHash(to) || expect == "" {
		s.auditTarget(c.Request().Context(), t, audit.ResultDenied, "no version was chosen")

		return s.refuse(c, http.StatusBadRequest, s.lang(c).T(i18n.RollbackNoRevision), ui.SitePath(t.env, t.site))
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		return s.rollBack(ctx, tk, t, to, expect)
	})
}

// rollBack syncs, plans the rollback on the branch as it is, commits it
// unless the file already is that way, and deploys the commit. A plan that
// changes something and whose digest is not the one shown fails without a
// commit.
func (s *Server) rollBack(ctx context.Context, tk *task, t target, to, expect string) outcome {
	detail := "to " + to

	tk.lineFor(say(i18n.ReadingSettings), say(i18n.Syncing))

	sha, err := s.deps.Repo.Sync(ctx)
	if err != nil {
		return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", detail)
	}

	plan, err := s.deps.Ops.PlanRollback(ctx, t.env, t.site, to)
	if err != nil {
		return failed(i18n.FailedRollback, err, "", detail)
	}

	// A plan that changes nothing never has the digest shown, since the
	// page offers no button for one: the file already is as the commit
	// left it, with today's secrets, because someone pushed the same
	// rollback after the page was shown. Deploying the branch gives the
	// person what they confirmed.
	if !plan.Changed {
		tk.lineFor(say(i18n.AlreadyRolledBack), say(i18n.AlreadyRolledBack))

		return s.deployAt(ctx, tk, t, sha, detail)
	}

	if plan.Digest != expect {
		return failed(i18n.RollbackChanged, errRollbackMoved, "", detail)
	}

	msg := fmt.Sprintf("Roll back %s in %s to %s\n\n%s goes back as commit %s left it (%s), "+
		"with its database settings and salts kept as they are.\n\nRequested in wpfleet by %s.\n",
		t.site, t.env, ui.ShortSHA(to), plan.File, to, plan.To.Subject, displayName(t.sess.Identity))
	author := gitrepo.Signature{Name: authorName(t.sess.Identity), Email: t.sess.Identity.Email}

	sha, err = s.deps.Repo.Commit(ctx, msg, author, s.rollbackEdit(ctx, t, to, plan))

	switch {
	case errors.Is(err, gitrepo.ErrNothingToCommit):
		tk.lineFor(say(i18n.AlreadyRolledBack), say(i18n.AlreadyRolledBack))

		sha, err = s.deps.Repo.Sync(ctx)
		if err != nil {
			return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", detail)
		}
	case errors.Is(err, errRollbackMoved):
		return failed(i18n.RollbackChanged, err, "", detail)
	case err != nil:
		return failed(i18n.FailedRollback, fmt.Errorf("committing the rollback: %w", err), "", detail)
	default:
		tk.lineFor(say(i18n.SettingsRolledBack), say(i18n.RolledBack, names(ui.ShortSHA(sha))...))
	}

	return s.deployAt(ctx, tk, t, sha, detail)
}

// rollbackEdit applies the rollback in the clone. It changes nothing when
// the file already is that way, and refuses a rollback other than the
// planned one, which is the one the commit message describes.
func (s *Server) rollbackEdit(ctx context.Context, t target, to string, plan ops.Rollback) gitrepo.Edit {
	return func(dir string) ([]string, error) {
		applied, files, err := s.deps.Ops.Rollback(ctx, dir, t.env, t.site, to)
		if err != nil || !applied.Changed {
			return nil, err // no files: someone else made the same change first
		}

		if applied.Digest != plan.Digest {
			return nil, errRollbackMoved
		}

		return files, nil
	}
}
