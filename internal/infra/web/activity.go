package web

import (
	"net/http"
	"slices"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/session"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// activityCommits is how many commits the activity page lists at most.
const activityCommits = 50

// activityRoutes registers the activity page and the fragment of its
// actions, for every signed-in person.
func (s *Server) activityRoutes(g *echo.Group) {
	g.GET(ui.ActivityPath, s.activityPage)
	g.GET(ui.ActivityTasksPath, s.activityTasks)
}

// activityFilter reads the page's filter from the query: an environment of
// the fleet and a site name, either empty. Anything else is a bad request;
// a site need not exist, since a removed site keeps its history.
func (s *Server) activityFilter(c *echo.Context, envs []Environment) (activity.Filter, error) {
	f := activity.Filter{Env: c.QueryParam("env"), Site: c.QueryParam("site")}

	if f.Env != "" && !slices.ContainsFunc(envs, func(e Environment) bool { return e.Name == f.Env }) {
		return f, echo.ErrBadRequest
	}

	if f.Site != "" && fleet.ValidateSiteName(f.Site) != nil {
		return f, echo.ErrBadRequest
	}

	return f, nil
}

// activityPage shows the actions the server holds and the newest commits,
// both only for the sites the person may view, filtered by the query.
func (s *Server) activityPage(c *echo.Context) error {
	sess, l := sessionOf(c), s.lang(c)

	envs, err := s.deps.Ops.Environments()
	if err != nil {
		return err
	}

	filter, err := s.activityFilter(c, envs)
	if err != nil {
		return err
	}

	view := ui.ActivityView{
		Env: filter.Env, Site: filter.Site, Envs: nil, Sites: nil,
		Tasks: s.activityTaskRows(sess, l, filter), Commits: nil, CommitsFailed: false, CommitLimit: activityCommits,
	}

	view.Envs, view.Sites, err = s.activityChoices(sess, l, envs, filter.Site)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	commits, err := s.deps.Ops.Activity(ctx, filter, s.touchVisible(sess, envs), activityCommits)
	if err != nil {
		s.log.WarnContext(ctx, "reading the fleet's activity", "error", err)

		view.CommitsFailed = true
	}

	view.Commits = s.activityCommitRows(sess, l, envs, commits)

	return render(c, http.StatusOK, ui.ActivityPage(s.page(c, l.T(i18n.ActivityTitle)), view))
}

// activityTasks is the fragment of the actions, which the page loads again
// every few seconds.
func (s *Server) activityTasks(c *echo.Context) error {
	envs, err := s.deps.Ops.Environments()
	if err != nil {
		return err
	}

	filter, err := s.activityFilter(c, envs)
	if err != nil {
		return err
	}

	l := s.lang(c)

	return render(c, http.StatusOK, ui.ActivityTasksFragment(l, s.activityTaskRows(sessionOf(c), l, filter)))
}

// activityChoices are the environments and sites the filter offers: those
// with a site the person may view, and the sites they may view in any
// environment, sorted. A site asked for that is not among them, such as a
// removed one, is added so the form shows the filter in use.
func (s *Server) activityChoices(
	sess session.Session, l i18n.Lang, envs []Environment, asked string,
) ([]ui.ActivityOption, []string, error) {
	var (
		options []ui.ActivityOption
		sites   []string
	)

	for _, e := range envs {
		names, err := s.deps.Ops.Sites(e.Name)
		if err != nil {
			return nil, nil, err
		}

		visible := false

		for _, site := range names {
			if s.allows(sess, e.Name, site, access.View) {
				visible = true

				if !slices.Contains(sites, site) {
					sites = append(sites, site)
				}
			}
		}

		if visible {
			options = append(options, ui.ActivityOption{Value: e.Name, Label: e.In(l)})
		}
	}

	if asked != "" && !slices.Contains(sites, asked) {
		sites = append(sites, asked)
	}

	slices.Sort(sites)

	return options, sites, nil
}

// activityTaskRows are the actions the server holds on sites the person
// may view that the filter keeps, in their language.
func (s *Server) activityTaskRows(sess session.Session, l i18n.Lang, filter activity.Filter) ui.ActivityTasks {
	labels := s.envLabels(l)
	now := s.now()
	rows := []ui.ActivityTask{}

	for _, t := range s.tasks.list() {
		if (filter.Env != "" && t.env != filter.Env) || (filter.Site != "" && t.site != filter.Site) ||
			!s.allows(sess, t.env, t.site, access.View) {
			continue
		}

		row := ui.ActivityTask{
			Person: t.who, Email: t.email, Action: t.action.Label(l),
			EnvLabel: labels.of(t.env), Site: t.site, SiteURL: ui.SitePath(t.env, t.site),
			Started: l.Day(t.started, now), Duration: l.Duration(now.Sub(t.started)),
			State: ui.TaskRunning, URL: "/tasks/" + t.id,
		}

		if t.system {
			row.Person = l.T(i18n.AutoDeployActor)
		}

		if t.done {
			row.Duration = l.Duration(t.finished.Sub(t.started))
			row.State = ui.TaskFailed

			if t.ok {
				row.State = ui.TaskSucceeded
			}
		}

		rows = append(rows, row)
	}

	return ui.ActivityTasks{
		URL: ui.ActivityTasksPath + ui.ActivityQuery(filter.Env, filter.Site), Rows: rows, Kept: taskHistory,
	}
}

// touchVisible says which parts of the fleet the person may see a change
// of: a site they may view, the shared values of an environment where they
// may view some site, since those values reach the sites, and a change
// outside every environment's values (wpfleet.yaml, the brand) only with
// deploy somewhere, since it can say anything about any site.
func (s *Server) touchVisible(sess session.Session, envs []Environment) func(activity.Touch) bool {
	groups := sess.Identity.Groups

	return func(t activity.Touch) bool {
		switch {
		case t.Fleet():
			return slices.ContainsFunc(envs, func(e Environment) bool {
				return s.deps.Access.AllowsSomeSite(groups, e.Name, access.Deploy)
			})
		case t.Shared():
			return s.deps.Access.AllowsSomeSite(groups, t.Env, access.View)
		default:
			return s.allows(sess, t.Env, t.Site, access.View)
		}
	}
}

// activityCommitRows are the commits in the person's language; the short
// commit shows only to people with deploy on what it changed, since the
// engineering words stay with them.
func (s *Server) activityCommitRows(
	sess session.Session, l i18n.Lang, envs []Environment, commits []activity.Commit,
) []ui.ActivityCommit {
	now := s.now()
	rows := make([]ui.ActivityCommit, 0, len(commits))
	groups := sess.Identity.Groups

	for _, c := range commits {
		row := ui.ActivityCommit{
			When: l.Day(c.When, now), Author: c.Author, Email: c.Email, Subject: c.Subject, Withheld: c.Withheld,
			SHA: "",
			Touches: make([]ui.ActivityTouch, 0, len(c.Touches)),
		}
		engineering := false

		for _, t := range c.Touches {
			switch {
			case t.Fleet():
				row.Touches = append(row.Touches, ui.ActivityTouch{Text: l.T(i18n.ActivityPlatform), URL: ""})
				engineering = true // only people with deploy see it
			case t.Shared():
				row.Touches = append(row.Touches, ui.ActivityTouch{
					Text: l.T(i18n.ActivityEverySite, envIn(envs, t.Env, l)), URL: "",
				})
				engineering = engineering || s.deps.Access.AllowsSomeSite(groups, t.Env, access.Deploy)
			default:
				row.Touches = append(row.Touches, ui.ActivityTouch{
					Text: l.T(i18n.ActivitySiteIn, t.Site, envIn(envs, t.Env, l)), URL: ui.SitePath(t.Env, t.Site),
				})
				engineering = engineering || s.allows(sess, t.Env, t.Site, access.Deploy)
			}
		}

		if engineering {
			row.SHA = ui.ShortSHA(c.SHA)
		}

		rows = append(rows, row)
	}

	return rows
}
