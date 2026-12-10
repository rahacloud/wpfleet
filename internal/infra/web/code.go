package web

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/infra/gitlab"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// codeOn says whether the site page shows the section on the sites' code:
// the server reads code, the fleet names where it lives and the token is
// there.
func (s *Server) codeOn() bool {
	_, err := s.codeSettings()

	return err == nil
}

// codeSettings reads the fleet's code section; ops.ErrNoCode when the
// server reads no code.
func (s *Server) codeSettings() (CodeSettings, error) {
	if s.deps.Code == nil {
		return CodeSettings{Deploy: "", Interval: 0, TagLength: 0, Registry: ""}, ops.ErrNoCode
	}

	return s.deps.Code.CodeSettings()
}

// codeFragment is the section on a site's code, which the site page loads
// after it: the project, its last build and last successful one, whether
// the environment gets new builds by itself and, there, why it waits and how
// the last automatic update went. It is 404 while the section is off.
func (s *Server) codeFragment(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	l := s.lang(c)

	settings, err := s.codeSettings()
	if err != nil {
		return s.codeOff(c, l, err)
	}

	view := ui.CodeView{
		Failed: false, NotFound: false, Project: "", ProjectURL: "", Branch: "", Last: nil, Good: nil,
		Engineering: s.allows(sessionOf(c), env, site, access.Deploy),
		AutoDeploy:  settings.Deploy == env, DeployLabel: "", Waiting: "", Result: nil, Now: s.now(),
	}

	if settings.Deploy != "" && settings.Deploy != env {
		view.DeployLabel = s.envLabels(l).of(settings.Deploy)
	}

	sc, err := s.deps.Code.SiteCode(ctx, site)
	view.Project = sc.Project

	switch {
	case errors.Is(err, gitlab.ErrNotFound):
		view.NotFound = true
	case err != nil:
		s.log.WarnContext(ctx, "reading a site's code", "site", site, "error", err)

		view.Failed = true
	default:
		view.ProjectURL, view.Branch = sc.URL, sc.DefaultBranch
		view.Last, view.Good = buildViews(sc)
	}

	if view.AutoDeploy {
		s.fillAutoDeploy(&view, l, siteKey{env: env, site: site})
	}

	return render(c, http.StatusOK, ui.CodeFragment(l, view))
}

// codeOff answers for the section when the fleet's code section could not
// be read: 404 when it is off, and a section that says it failed otherwise.
func (s *Server) codeOff(c *echo.Context, l i18n.Lang, err error) error {
	if errors.Is(err, ops.ErrNoCode) || errors.Is(err, ops.ErrNoCodeToken) {
		return echo.ErrNotFound
	}

	s.log.WarnContext(c.Request().Context(), "reading the fleet's code section", "error", err)

	//nolint:exhaustruct_v5 // a failed read shows nothing else
	return render(c, http.StatusOK, ui.CodeFragment(l, ui.CodeView{Failed: true, Now: s.now()}))
}

// buildViews are a site's last build and, when it is another one, its last
// successful build.
func buildViews(sc ops.SiteCode) (*ui.BuildView, *ui.BuildView) {
	view := func(p *code.Pipeline) *ui.BuildView {
		if p == nil {
			return nil
		}

		return &ui.BuildView{Status: p.Status, Commit: ui.ShortSHA(p.SHA), At: p.Updated, URL: p.WebURL}
	}

	last := view(sc.Last)

	if sc.Build == nil || (sc.Last != nil && sc.Last.ID == sc.Build.ID) {
		return last, nil
	}

	return last, view(sc.Build)
}

// fillAutoDeploy adds why the automatic updates of a site wait and how the
// last one went, as the last look left them.
func (s *Server) fillAutoDeploy(view *ui.CodeView, l i18n.Lang, key siteKey) {
	st := s.builds.get(key)

	if key, ok := waitingText(st); ok {
		view.Waiting = l.T(key)
	}

	if st.last == nil {
		return
	}

	r := &ui.AutoDeployView{OK: st.last.ok, Tag: st.last.tag, At: st.last.at, TaskURL: ""}
	if _, ok := s.tasks.get(st.last.task); ok {
		r.TaskURL = "/tasks/" + st.last.task
	}

	view.Result = r
}

// waitingText is the message that says why a site's automatic updates
// wait; false when they do not.
func waitingText(st buildState) (i18n.Key, bool) {
	if st.unchecked {
		return i18n.AutoDeployUnchecked, true
	}

	key, ok := map[code.Reason]i18n.Key{
		code.NotInstalled:       i18n.AutoDeployNotInstalled,
		code.ReleaseNotDeployed: i18n.AutoDeployReleaseNotDeployed,
		code.NoBuild:            i18n.AutoDeployNoBuild,
		code.BadCommit:          i18n.AutoDeployBadCommit,
		code.OtherImage:         i18n.AutoDeployOtherImage,
		code.Tried:              i18n.AutoDeployTried,
	}[st.reason]

	return key, ok
}
