package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// FleetSites adds sites to the fleet and removes them. FleetOps implements
// it; the edits run in the clone that Repo.Commit hands them, so a new or
// deleted site file is always a commit.
type FleetSites interface {
	// NewSite writes the site file of a new site in env of the fleet at
	// dir, with its domains and image tag from opts and a fresh password
	// and salts, and returns it relative to dir; ops.ErrSiteExists when env
	// already has the site.
	NewSite(ctx context.Context, dir, env, site string, opts ops.NewSiteOptions) (string, error)
	// Uninstall removes the release of site in env; false when there was
	// none.
	Uninstall(ctx context.Context, env, site string) (bool, error)
	// DeleteSite deletes the site file of site in env of the fleet at dir
	// and returns it relative to dir; fleet.ErrUnknownSite when it is gone.
	DeleteSite(ctx context.Context, dir, env, site string) (string, error)
	// CheckNewSiteHosts refuses a new site in env whose addresses, domains
	// or the one derived from its name, a site of the fleet already serves
	// in any environment, with an *ops.HostTakenError.
	CheckNewSiteHosts(ctx context.Context, env, site string, domains []string) error
}

// homePath is the home page, where a task whose site is gone leads back to.
const homePath = "/"

// newSiteEnvironments are the environments the person in groups may add a
// site to, in order: never the live one, which gets its sites through Git.
func (s *Server) newSiteEnvironments(groups []string, order []Environment, l i18n.Lang) []ui.EnvLink {
	var out []ui.EnvLink

	for _, e := range order {
		if !e.Live && s.deps.Access.AllowsSomeSite(groups, e.Name, access.Create) {
			out = append(out, ui.EnvLink{Env: e.Name, Label: e.In(l), Live: false})
		}
	}

	return out
}

// newSiteEnvironment finds the environment a site is added to, for a person
// who may add one there. A person who may not is refused before the
// environment's existence is checked; the live environment is refused with
// a page that says why, and newSiteEnvironment then returns false.
func (s *Server) newSiteEnvironment(c *echo.Context, env string) (Environment, bool, error) {
	if !s.deps.Access.AllowsSomeSite(sessionOf(c).Identity.Groups, env, access.Create) {
		return Environment{}, false, echo.ErrForbidden
	}

	e, ok, err := s.environment(env)

	switch {
	case err != nil:
		return Environment{}, false, err
	case !ok:
		return Environment{}, false, echo.ErrNotFound
	case e.Live:
		l := s.lang(c)

		return Environment{}, false, s.refuse(c, http.StatusBadRequest, l.T(i18n.NotOnLive, e.In(l)), homePath)
	}

	return e, true, nil
}

// newSitePage asks for the name and the addresses of a new site.
func (s *Server) newSitePage(c *echo.Context) error {
	e, ok, err := s.newSiteEnvironment(c, c.Param("env"))
	if !ok {
		return err
	}

	l := s.lang(c)
	view := ui.NewSiteView{
		Env: e.Name, EnvLabel: e.In(l), CSRF: sessionOf(c).CSRF, Name: "", Domains: "", Tag: "",
		NameError: "", DomainsError: "", TagError: "",
	}

	return s.renderNewSite(c, http.StatusOK, view)
}

// renderNewSite writes the page that adds a site.
func (s *Server) renderNewSite(c *echo.Context, status int, view ui.NewSiteView) error {
	return render(c, status, ui.NewSitePage(s.page(c, s.lang(c).T(i18n.AddSite, view.EnvLabel)), view))
}

// newSite adds a site: it commits the new site file, authored by the
// person, and deploys that commit. It needs create on the site in the
// environment, which must not be the live one. A name, an address or an
// image tag that cannot be used brings the page back with status 400 and
// the error under its field.
func (s *Server) newSite(c *echo.Context) error {
	sess := sessionOf(c)
	name := strings.ToLower(strings.TrimSpace(c.FormValue("name")))
	t := target{sess: sess, env: c.Param("env"), site: name, action: ui.ActionCreate}

	e, ok, err := s.newSiteTarget(c, t)
	if !ok {
		return err
	}

	l := s.lang(c)
	view := ui.NewSiteView{
		Env: e.Name, EnvLabel: e.In(l), CSRF: sess.CSRF, Name: name, Domains: c.FormValue("domains"),
		Tag: strings.TrimSpace(c.FormValue("tag")), NameError: "", DomainsError: "", TagError: "",
	}
	opts := ops.NewSiteOptions{Domains: parseDomains(view.Domains), Tag: view.Tag, Random: nil}

	ok, err = s.checkNewSite(c, t, &view, opts)
	if !ok {
		return err
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		return s.addSite(ctx, tk, t, opts)
	})
}

// newSiteTarget checks that the person in t may add a site to its
// environment: the CSRF token, create on some site of the environment, and
// an environment that exists and is not the live one. A refusal is audited
// and rendered, and newSiteTarget returns false.
func (s *Server) newSiteTarget(c *echo.Context, t target) (Environment, bool, error) {
	l := s.lang(c)

	deny := func(status int, detail, text string) (Environment, bool, error) {
		s.auditTarget(c.Request().Context(), t, audit.ResultDenied, detail)

		return Environment{}, false, s.refuse(c, status, text, homePath)
	}

	if !s.deps.Sessions.CheckCSRF(c.Request(), t.sess) {
		return deny(http.StatusForbidden, "csrf token missing or wrong", l.T(i18n.ExpiredForm))
	}

	if !s.deps.Access.AllowsSomeSite(t.sess.Identity.Groups, t.env, access.Create) {
		return deny(http.StatusForbidden, "no create permission", l.T(i18n.Forbidden))
	}

	e, ok, err := s.environment(t.env)

	switch {
	case err != nil:
		s.auditTarget(c.Request().Context(), t, audit.ResultFailed, joinDetail("reading the fleet", err.Error()))

		return Environment{}, false, err
	case !ok:
		return deny(http.StatusNotFound, "unknown environment", l.T(i18n.NotFound))
	case e.Live:
		return deny(http.StatusBadRequest, "the environment is live", l.T(i18n.NotOnLive, e.In(l)))
	}

	return e, true, nil
}

// checkNewSite checks what was typed for a new site: a name that is a DNS
// label, that the rules let the person add and that the environment does
// not have yet, host names written once each, and an image tag a registry
// takes. A field that is wrong brings the page back with its error in
// view; any refusal is audited, and checkNewSite returns false.
func (s *Server) checkNewSite(c *echo.Context, t target, view *ui.NewSiteView, opts ops.NewSiteOptions) (bool, error) {
	l := s.lang(c)

	again := func(detail string) (bool, error) {
		s.auditTarget(c.Request().Context(), t, audit.ResultDenied, detail)

		return false, s.renderNewSite(c, http.StatusBadRequest, *view)
	}

	if fleet.ValidateNewSiteName(t.site) != nil {
		view.NameError = l.T(i18n.SiteNameInvalid)

		return again("the site name is not a DNS label of at most 29 characters")
	}

	// The name is checked against the rules before the fleet, so a person
	// only learns which names exist among those they may add.
	if !s.allows(t.sess, t.env, t.site, access.Create) {
		s.auditTarget(c.Request().Context(), t, audit.ResultDenied, "no create permission")

		return false, s.refuse(c, http.StatusForbidden, l.T(i18n.Forbidden), homePath)
	}

	exists, err := s.siteExists(t.env, t.site)
	if err != nil {
		s.auditTarget(c.Request().Context(), t, audit.ResultFailed, joinDetail("reading the fleet", err.Error()))

		return false, err
	}

	if exists {
		view.NameError = l.T(i18n.SiteNameTaken, t.site)

		return again("the environment already has the site")
	}

	// The image is checked on its own below: the tag is all the form has.
	noImage := fleet.ImageRef{Repository: "", Tag: "", Digest: ""}
	if (fleet.NewSite{Name: t.site, Domains: opts.Domains, Image: noImage}).Validate() != nil {
		view.DomainsError = l.T(i18n.DomainsInvalid)

		return again("an address is not a host name or is repeated")
	}

	if opts.Tag != "" && fleet.ValidateImageTag(opts.Tag) != nil {
		view.TagError = l.T(i18n.ImageTagInvalid)

		return again("the image tag is not a tag")
	}

	return s.checkNewSiteHosts(c, t, view, opts.Domains, again)
}

// checkNewSiteHosts refuses a new site whose address another site of the
// fleet serves, in any environment: environments often share one ingress
// controller, so a person with create in one environment could otherwise
// take the visitors of a site they have no permission on. The page names
// only the address, never the site that has it, which the person may not
// see. The task checks again on the synced clone before it commits.
func (s *Server) checkNewSiteHosts(
	c *echo.Context, t target, view *ui.NewSiteView, domains []string, again func(string) (bool, error),
) (bool, error) {
	err := s.deps.Ops.CheckNewSiteHosts(c.Request().Context(), t.env, t.site, domains)

	var taken *ops.HostTakenError

	switch {
	case errors.As(err, &taken):
		view.DomainsError = s.lang(c).T(i18n.DomainTaken, taken.Host)

		return again(fmt.Sprintf("%s is served by %s in %s", taken.Host, taken.Site, taken.Env))
	case err != nil:
		s.auditTarget(c.Request().Context(), t, audit.ResultFailed, joinDetail("reading the fleet", err.Error()))

		return false, err
	}

	return true, nil
}

// parseDomains reads the addresses of a new site, one per line or
// separated by spaces or commas, in lowercase.
func parseDomains(typed string) []string {
	fields := strings.FieldsFunc(strings.ToLower(typed), func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})

	return slices.Clip(fields)
}

// addSite commits the new site file and deploys the commit. It syncs first,
// so the file is added to the branch as it is now. The generated secrets
// stay in the file: neither the task nor the audit detail names them.
func (s *Server) addSite(ctx context.Context, tk *task, t target, opts ops.NewSiteOptions) outcome {
	detail := newSiteDetail(opts)

	tk.lineFor(say(i18n.ReadingSettings), say(i18n.Syncing))

	_, err := s.deps.Repo.Sync(ctx)
	if err != nil {
		return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", detail)
	}

	tk.lineFor(say(i18n.SavingNewSite), say(i18n.CommittingSiteFile))

	msg := fmt.Sprintf("Add %s to %s\n\nRequested in wpfleet by %s.\n", t.site, t.env, displayName(t.sess.Identity))
	author := gitrepo.Signature{Name: authorName(t.sess.Identity), Email: t.sess.Identity.Email}

	sha, err := s.deps.Repo.Commit(ctx, msg, author, func(dir string) ([]string, error) {
		file, err := s.deps.Ops.NewSite(ctx, dir, t.env, t.site, opts)
		if err != nil {
			return nil, err
		}

		return []string{file}, nil
	})
	if err != nil {
		return failed(i18n.FailedAdd, fmt.Errorf("committing the new site: %w", err), "", detail)
	}

	tk.lineFor(say(i18n.NewSiteSaved), say(i18n.SiteFileCommitted, names(ui.ShortSHA(sha))...))

	out := s.deployAt(ctx, tk, t, sha, detail)
	if out.err == nil {
		out.done = say(i18n.SiteAdded)
	}

	return out
}

// newSiteDetail is the audit detail of a new site: its domains and its
// image tag, when it has them.
func newSiteDetail(opts ops.NewSiteOptions) string {
	var parts []string

	if len(opts.Domains) > 0 {
		parts = append(parts, "domains "+strings.Join(opts.Domains, ", "))
	}

	if opts.Tag != "" {
		parts = append(parts, "tag "+opts.Tag)
	}

	return strings.Join(parts, "; ")
}

// taskBack is where the result of an action leads: home after a removal,
// whose site is gone, and after an add that failed, whose site may never
// have been committed; else the site.
func taskBack(t *task, e taskEvent) string {
	if t.action == ui.ActionRemove || (t.action == ui.ActionCreate && !e.ok) {
		return homePath
	}

	return ui.SitePath(t.env, t.site)
}

// removePage asks for the site's name before a removal, for people with
// remove, outside the live environment.
func (s *Server) removePage(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")
	if !s.allows(sessionOf(c), env, site, access.Remove) {
		return echo.ErrForbidden
	}

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	view, ok, err := s.removeView(c, env, site)
	if !ok {
		return err
	}

	return s.renderRemove(c, http.StatusOK, view)
}

// removeView is the removal page of site in env with nothing typed. The
// live environment is refused with a page that says why, and removeView
// then returns false.
func (s *Server) removeView(c *echo.Context, env, site string) (ui.RemoveView, bool, error) {
	e, ok, err := s.environment(env)

	switch {
	case err != nil:
		return ui.RemoveView{}, false, err
	case !ok:
		return ui.RemoveView{}, false, echo.ErrNotFound
	}

	l := s.lang(c)

	if e.Live {
		text := l.T(i18n.NotOnLive, e.In(l))

		return ui.RemoveView{}, false, s.refuse(c, http.StatusBadRequest, text, ui.SitePath(env, site))
	}

	return ui.RemoveView{Env: env, Site: site, EnvLabel: e.In(l), CSRF: sessionOf(c).CSRF, Typed: "", Error: ""}, true, nil
}

// renderRemove writes the removal page.
func (s *Server) renderRemove(c *echo.Context, status int, view ui.RemoveView) error {
	l := s.lang(c)

	return render(c, status, ui.RemovePage(s.page(c, l.T(i18n.RemoveTitle, view.Site, view.EnvLabel)), view))
}

// removeSite removes a site once its name was typed to confirm it: it
// uninstalls the release, then commits the deletion of the site file,
// authored by the person. In that order, a removal that fails halfway
// leaves the site file, so the site can still be named to try again.
func (s *Server) removeSite(c *echo.Context) error {
	t, ok, err := s.prepare(c, ui.ActionRemove, access.Remove)
	if !ok {
		return err
	}

	ctx := c.Request().Context()
	l := s.lang(c)

	e, _, err := s.environment(t.env)
	if err != nil {
		s.auditTarget(ctx, t, audit.ResultFailed, joinDetail("reading the fleet", err.Error()))

		return err
	}

	if e.Live {
		s.auditTarget(ctx, t, audit.ResultDenied, "the environment is live")

		return s.refuse(c, http.StatusBadRequest, l.T(i18n.NotOnLive, e.In(l)), ui.SitePath(t.env, t.site))
	}

	typed := c.FormValue("confirm")

	// Compared without case and surrounding spaces, as a restore's: the
	// name is there to make the person stop and read.
	if !strings.EqualFold(strings.TrimSpace(typed), t.site) {
		s.auditTarget(ctx, t, audit.ResultDenied, "the typed confirmation did not match the site's name")

		view := ui.RemoveView{
			Env: t.env, Site: t.site, EnvLabel: e.In(l), CSRF: t.sess.CSRF, Typed: typed, Error: l.T(i18n.RemoveMismatch),
		}

		return s.renderRemove(c, http.StatusBadRequest, view)
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		return s.dropSite(ctx, tk, t)
	})
}

// dropSite uninstalls the site's release and commits the deletion of its
// site file. A file someone else already deleted is no failure. When Helm
// purged the release but may have left resources, the file is kept and the
// task fails with a message that asks for them to be deleted first.
func (s *Server) dropSite(ctx context.Context, tk *task, t target) outcome {
	tk.lineFor(say(i18n.ReadingSettings), say(i18n.Syncing))

	_, err := s.deps.Repo.Sync(ctx)
	if err != nil {
		return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", "")
	}

	tk.lineFor(say(i18n.TakingOffline), say(i18n.Uninstalling, names(t.site)...))

	removed, err := s.deps.Ops.Uninstall(ctx, t.env, t.site)

	switch {
	case errors.Is(err, ops.ErrPartlyUninstalled):
		// The release is gone, so a second run would find nothing and
		// delete the file: the file stays until someone has looked at
		// what is left.
		return failed(i18n.FailedRemovePartly, err, "", "release uninstalled; resources may be left")
	case err != nil:
		return failed(i18n.FailedRemove, err, "", "")
	}

	detail := "release uninstalled"

	if !removed {
		detail = "no release"

		tk.lineFor(say(i18n.WasNotRunning), say(i18n.NoReleaseToRemove))
	}

	tk.lineFor(say(i18n.DeletingSettings), say(i18n.DeletingSiteFile))

	msg := fmt.Sprintf("Remove %s from %s\n\nRequested in wpfleet by %s.\n", t.site, t.env, displayName(t.sess.Identity))
	author := gitrepo.Signature{Name: authorName(t.sess.Identity), Email: t.sess.Identity.Email}

	sha, err := s.deps.Repo.Commit(ctx, msg, author, func(dir string) ([]string, error) {
		file, err := s.deps.Ops.DeleteSite(ctx, dir, t.env, t.site)
		if errors.Is(err, fleet.ErrUnknownSite) {
			return nil, nil // someone else deleted it first
		}

		if err != nil {
			return nil, err
		}

		return []string{file}, nil
	})

	switch {
	case errors.Is(err, gitrepo.ErrNothingToCommit):
		sha = ""
	case err != nil:
		return failed(i18n.FailedRemoveSettings, fmt.Errorf("committing the removal: %w", err), "", detail)
	default:
		tk.lineFor(say(i18n.SiteRemoved), say(i18n.SiteFileDeleted, names(ui.ShortSHA(sha))...))
	}

	return succeeded(say(i18n.SiteRemoved), sha, detail)
}
