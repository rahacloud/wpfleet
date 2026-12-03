package web

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/session"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// home renders "Your sites": a card for each site the person may see, with
// its environments live first. A person who may see nothing in a fleet that
// has sites gets a page that says so and nothing else; ?q= filters the cards
// by name or address.
func (s *Server) home(c *echo.Context) error {
	sess := sessionOf(c)
	title := s.lang(c).T(i18n.HomeTitle)

	view, refused, err := s.homeView(c.Request().Context(), sess, s.lang(c), strings.TrimSpace(c.QueryParam("q")))
	if err != nil {
		return err
	}

	if refused {
		return s.message(c, http.StatusForbidden, i18n.NoAccessTitle, i18n.NoAccess, true, "", i18n.SignIn)
	}

	return render(c, http.StatusOK, ui.HomePage(s.page(c, title), view))
}

// homeView builds the home page for the person in sess, who reads l,
// searched by query. refused says the fleet has sites but the person may
// see none of them.
func (s *Server) homeView(
	ctx context.Context, sess session.Session, l i18n.Lang, query string,
) (ui.HomeView, bool, error) {
	view := ui.HomeView{Cards: nil, Total: 0, Query: query, CSRF: sess.CSRF, Support: s.support(), NewSite: nil}

	envs, err := s.deps.Ops.Environments()
	if err != nil {
		return view, false, err
	}

	view.NewSite = s.newSiteEnvironments(sess.Identity.Groups, chainOrder(envs), l)

	listed, anySite, err := s.visibleEnvironments(sess, envs)
	if err != nil {
		return view, false, err
	}

	if len(listed) == 0 {
		// A person who may add a site is not refused for having none yet.
		return view, anySite && len(view.NewSite) == 0, nil
	}

	rows, err := s.deps.Ops.ListSites(ctx, listed)
	if err != nil {
		return view, false, err
	}

	rows = slices.DeleteFunc(rows, func(r ops.SiteRow) bool { return !s.allows(sess, r.Env, r.Site, access.View) })
	cards := siteCards(chainOrder(envs), l, rows, func(env, site string) ui.Perms { return s.perms(sess, env, site) })

	for i := range cards {
		for j := range cards[i].Envs {
			e := &cards[i].Envs[j]
			if e.CanLogin {
				e.AdminBlockedBy = s.adminBlockedBy(e.Env, cards[i].Site)
			}
		}
	}

	view.Total = len(cards)
	view.Cards = filterCards(cards, query)

	return view, false, nil
}

// visibleEnvironments finds the environments with a site the person may
// see, and whether the fleet has any site at all.
func (s *Server) visibleEnvironments(sess session.Session, envs []Environment) ([]string, bool, error) {
	anySite := false

	var listed []string

	for _, env := range envs {
		sites, err := s.deps.Ops.Sites(env.Name)
		if err != nil {
			return nil, false, err
		}

		anySite = anySite || len(sites) > 0

		if slices.ContainsFunc(sites, func(site string) bool { return s.allows(sess, env.Name, site, access.View) }) {
			listed = append(listed, env.Name)
		}
	}

	return listed, anySite, nil
}

// chainOrder sorts the environments back along the promoteFrom chain: the
// further an environment is from the start of its chain, the earlier it
// comes, and environments as far apart keep the fleet's order. An
// environment is live only when the fleet says so: the end of the chain is
// often a staging environment whose production is not in the fleet yet, and
// marking it as the site visitors see would mislead.
func chainOrder(envs []Environment) []Environment {
	from := map[string]string{}
	for _, e := range envs {
		from[e.Name] = e.PromoteFrom
	}

	depth := func(name string) int {
		d := 0
		// A chain is never longer than the fleet; the bound stops a loop in
		// a fleet whose promoteFrom goes round in a circle.
		for next := from[name]; next != "" && d < len(envs); next = from[next] {
			d++
		}

		return d
	}

	depths := map[string]int{}
	for _, e := range envs {
		depths[e.Name] = depth(e.Name)
	}

	out := slices.Clone(envs)
	slices.SortStableFunc(out, func(a, b Environment) int { return cmp.Compare(depths[b.Name], depths[a.Name]) })

	return out
}

// siteCards builds a card for each site in rows, which hold only the
// environments the person may see: the environments in order, named in l,
// "Open admin" where the person may log in, and "Publish" for the
// environment closest to live whose promoteFrom runs another version, when
// the person may deploy there and see the source.
func siteCards(
	order []Environment, l i18n.Lang, rows []ops.SiteRow, perms func(env, site string) ui.Perms,
) []ui.SiteCard {
	type key struct{ env, site string }

	byKey := map[key]ops.SiteRow{}

	var names []string

	for _, r := range rows {
		byKey[key{r.Env, r.Site}] = r

		if !slices.Contains(names, r.Site) {
			names = append(names, r.Site)
		}
	}

	slices.Sort(names)

	cards := make([]ui.SiteCard, 0, len(names))

	for _, name := range names {
		card := ui.SiteCard{Site: name, Envs: nil, Publish: nil}

		for _, e := range order {
			r, ok := byKey[key{e.Name, name}]
			if !ok {
				continue
			}

			p := perms(e.Name, name)
			h := health(r.Ready)
			card.Envs = append(card.Envs, ui.CardEnv{
				Env: e.Name, Label: e.In(l), Live: e.Live, Health: h, Host: r.Host, URL: r.URL,
				CanLogin: p.Login, AdminBlockedBy: "", CanMaintain: asksDatabase(p.Maintain, h),
			})

			source, ok := byKey[key{e.PromoteFrom, name}]
			if card.Publish == nil && p.Deploy && ok && imageTag(source.Image) != imageTag(r.Image) {
				card.Publish = &ui.PublishOffer{
					From: e.PromoteFrom, To: e.Name, FromLabel: envIn(order, e.PromoteFrom, l), ToLabel: e.In(l),
				}
			}
		}

		cards = append(cards, card)
	}

	return cards
}

// health reads a readiness from ListSites, which says ops.ReadyUnknown when
// the cluster could not be read.
func health(ready string) ui.Health {
	if ready == ops.ReadyUnknown {
		return ui.HealthUnknown
	}

	return ui.HealthOf(ready)
}

// asksDatabase says a card loads the database badge: for people with
// maintain, when the site's health h says a pod is ready for wp-cli to run
// in. A site without one would only fail the read on every render.
func asksDatabase(maintain bool, h ui.Health) bool {
	return maintain && (h == ui.HealthOnline || h == ui.HealthStarting)
}

// filterCards keeps the cards whose site name or one of whose addresses
// contains query, ignoring case; an empty query keeps them all.
func filterCards(cards []ui.SiteCard, query string) []ui.SiteCard {
	if query == "" {
		return cards
	}

	q := strings.ToLower(query)

	return slices.DeleteFunc(cards, func(c ui.SiteCard) bool {
		if strings.Contains(strings.ToLower(c.Site), q) {
			return false
		}

		return !slices.ContainsFunc(c.Envs, func(e ui.CardEnv) bool { return strings.Contains(strings.ToLower(e.Host), q) })
	})
}

// imageTag is the tag of an image reference, empty when it has none.
func imageTag(image string) string {
	ref, err := fleet.ParseImageRef(image)
	if err != nil {
		return ""
	}

	return ref.Tag
}

// backupStatus is what a card loads after the page: the site's last backup,
// in words.
func (s *Server) backupStatus(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")
	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	status := ui.BackupStatus{Unknown: false, Enabled: false, Last: nil, Now: s.now()}

	detail, err := s.deps.Ops.ShowSite(ctx, env, site)
	if err == nil {
		status.Enabled, status.Last = detail.Backup.Enabled, detail.Backup.LastSuccess
	} else {
		s.log.WarnContext(ctx, "reading a site", "env", env, "site", site, "error", err)

		status.Unknown = true
	}

	return render(c, http.StatusOK, ui.BackupStatusFragment(s.lang(c), status))
}
