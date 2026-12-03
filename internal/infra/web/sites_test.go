package web_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/web"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Names the tests of adding a site use again and again.
const (
	siteNews     = "news"
	fieldName    = "name"
	fieldDomains = "domains"
	hostBlog     = "blog.example.com"
)

// fakeSiteOps is how the fake adds and removes sites: each error, when set,
// is what the operation fails with.
type fakeSiteOps struct {
	newErr       error
	uninstallErr error
	hostsErr     error
	notInstalled bool
}

func (o *fakeOps) NewSite(_ context.Context, dir, env, site string, opts ops.NewSiteOptions) (string, error) {
	o.record("NewSite", env, site, dir, strings.Join(opts.Domains, ","), opts.Tag)

	if o.siteOps.newErr != nil {
		return "", o.siteOps.newErr
	}

	return "environments/" + env + "/" + site + ".yaml", nil
}

func (o *fakeOps) Uninstall(_ context.Context, env, site string) (bool, error) {
	o.record("Uninstall", env, site)

	return !o.siteOps.notInstalled, o.siteOps.uninstallErr
}

func (o *fakeOps) DeleteSite(_ context.Context, dir, env, site string) (string, error) {
	o.record("DeleteSite", env, site, dir)

	return "environments/" + env + "/" + site + ".yaml", nil
}

func (o *fakeOps) CheckNewSiteHosts(_ context.Context, env, site string, domains []string) error {
	o.record("CheckNewSiteHosts", env, site, strings.Join(domains, ","))

	return o.siteOps.hostsErr
}

func (a fakeAccess) AllowsSomeSite(groups []string, env string, perm access.Permission) bool {
	return slices.Contains(a.Permissions(groups, env, ""), perm)
}

// creator may add and remove sites in every environment, and do nothing
// else but view them.
func creator() access.Identity {
	return access.Identity{
		Subject: "creator", Email: "creator@example.com", Name: "A Creator", Groups: []string{"creators"},
	}
}

// newSitesHarness is newHarness with the creators' rule beside the usual
// ones.
func newSitesHarness(t *testing.T) *harness {
	t.Helper()

	sites := []access.Permission{access.Create, access.Remove}

	return newHarnessWith(t, func(d *web.Deps) {
		rules, ok := d.Access.(fakeAccess)
		testutil.Equal(t, "fake access", ok, true)

		rules["creators"] = map[string][]access.Permission{envDev: sites, envStaging: sites, envProd: sites}
	})
}

func TestHomeOffersNewSiteOutsideLive(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)

	cookie, _ := h.as(creator(), "")
	body := h.request(http.MethodGet, "/", nil, cookie).Body.String()
	testutil.Contains(t, "home", body,
		`href="/envs/development/new"`, "Add a site to development", `href="/envs/staging/new"`)
	testutil.NotContains(t, "home", body, `href="/envs/production/new"`)

	cookie, _ = h.as(platform(), "")
	body = h.request(http.MethodGet, "/", nil, cookie).Body.String()
	testutil.NotContains(t, "home without create", body, "/new")
}

func TestNewSitePageNeedsCreateAndNotLive(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)

	cookie, _ := h.as(creator(), "")
	w := h.request(http.MethodGet, "/envs/staging/new", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "page", w.Body.String(), `name="name"`, `name="domains"`, `name="tag"`, "Image tag (optional)")

	w = h.request(http.MethodGet, "/envs/production/new", nil, cookie)
	testutil.Equal(t, "live", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "live", w.Body.String(), "visitors see it")

	w = h.request(http.MethodGet, "/envs/nowhere/new", nil, cookie)
	testutil.Equal(t, "unknown environment", w.Code, http.StatusForbidden)

	cookie, _ = h.as(platform(), "")
	w = h.request(http.MethodGet, "/envs/staging/new", nil, cookie)
	testutil.Equal(t, "without create", w.Code, http.StatusForbidden)
}

func TestNewSiteCommitsAsThePersonAndDeploys(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	cookie, csrf := h.as(creator(), "")

	f := form(csrf, fieldName, " News ", fieldDomains, "news.example.com\nwww.news.example.com", "tag", tagNew)
	w := h.request(http.MethodPost, "/envs/staging/new", f, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "The new site&#39;s settings are saved.", "The site is added and running.")

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 1)

	commit := h.repo.commits[0]
	testutil.DeepEqual(t, "author", commit.author, gitrepo.Signature{Name: creator().Name, Email: creator().Email})
	testutil.DeepEqual(t, "files", commit.files, []string{"environments/staging/news.yaml"})
	testutil.Contains(t, "message", commit.msg, "Add news to staging", "Requested in wpfleet by A Creator")

	added := h.ops.called("NewSite")
	testutil.Equal(t, "added once", len(added), 1)
	testutil.DeepEqual(t, "added", added[0].args,
		[]string{h.repo.dir, "news.example.com,www.news.example.com", tagNew})

	deploys := h.ops.called("Deploy")
	testutil.Equal(t, "deployed the new site", deploys[0].site, siteNews)
	testutil.DeepEqual(t, "deployed the new commit", deploys[0].args, []string{h.repo.head})

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "create")
	testutil.Equal(t, "site", rec.Site, siteNews)
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "commit", rec.Commit, h.repo.head)
	testutil.Equal(t, "detail", rec.Detail, "domains news.example.com, www.news.example.com; tag "+tagNew)
}

func TestNewSiteKeepsWhatWasTypedOnAnError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		pairs []string
		want  string
	}{
		{"name not a label", []string{fieldName, "my_site"}, "Use only lowercase letters, digits and hyphens"},
		{"name taken", []string{fieldName, siteBlog}, "already has a site called blog"},
		{"bad domain", []string{fieldName, siteNews, fieldDomains, "news"}, "Write each address once"},
		{
			"repeated domain", []string{fieldName, siteNews, fieldDomains, "a.example.com, a.example.com"},
			"Write each address once",
		},
		{"bad tag", []string{fieldName, siteNews, "tag", "-latest"}, "not starting with a dot or a hyphen"},
		{"name too long", []string{fieldName, strings.Repeat("a", 30)}, "at most 29"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newSitesHarness(t)
			cookie, csrf := h.as(creator(), "")

			w := h.request(http.MethodPost, "/envs/staging/new", form(csrf, tt.pairs...), cookie)
			testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
			testutil.Contains(t, "page", w.Body.String(), tt.want, `aria-invalid="true"`, `value="`+tt.pairs[1]+`"`)
			testutil.Equal(t, "nothing added", len(h.ops.called("NewSite")), 0)

			rec := h.audit.only(t)
			testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
			testutil.Equal(t, "allowed", rec.Allowed, false)
		})
	}
}

func TestNewSiteIsRefused(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		id     access.Identity
		env    string
		csrf   bool
		status int
		detail string
	}{
		{"on the live environment", creator(), envProd, true, http.StatusBadRequest, "the environment is live"},
		{"without create", platform(), envStaging, true, http.StatusForbidden, "no create permission"},
		{"without the form's token", creator(), envStaging, false, http.StatusForbidden, "csrf token missing or wrong"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newSitesHarness(t)
			cookie, csrf := h.as(tt.id, "")

			if !tt.csrf {
				csrf = "wrong"
			}

			w := h.request(http.MethodPost, "/envs/"+tt.env+"/new", form(csrf, fieldName, siteNews), cookie)
			testutil.Equal(t, "status", w.Code, tt.status)
			testutil.Equal(t, "nothing added", len(h.ops.called("NewSite")), 0)
			testutil.Equal(t, "nothing committed", len(h.repo.commits), 0)

			rec := h.audit.only(t)
			testutil.Equal(t, "action", rec.Action, "create")
			testutil.Equal(t, "detail", rec.Detail, tt.detail)
		})
	}
}

// An address another site serves, in any environment, is refused under the
// addresses with the address named and the other site not: the person may
// not see it.
func TestNewSiteRefusesAnAddressAnotherSiteServes(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	h.ops.siteOps.hostsErr = &ops.HostTakenError{Host: hostBlog, Site: siteBlog, Env: envProd}
	cookie, csrf := h.as(creator(), "")

	body := form(csrf, fieldName, siteNews, fieldDomains, hostBlog)
	w := h.request(http.MethodPost, "/envs/staging/new", body, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "Another site already uses the address blog.example.com.")
	testutil.NotContains(t, "page", w.Body.String(), envProd)
	checked := h.ops.called("CheckNewSiteHosts")
	testutil.Equal(t, "checked", len(checked), 1)
	testutil.DeepEqual(t, "addresses", checked[0].args, []string{hostBlog})
	testutil.Equal(t, "nothing added", len(h.ops.called("NewSite")), 0)

	rec := h.audit.only(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
	testutil.Equal(t, "detail", rec.Detail, "blog.example.com is served by blog in production")
}

func TestNewSiteThatCannotBeCommittedIsNotDeployed(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	h.ops.siteOps.newErr = ops.ErrSiteExists
	cookie, csrf := h.as(creator(), "")

	w := h.request(http.MethodPost, "/envs/staging/new", form(csrf, fieldName, siteNews), cookie)
	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "Adding the site failed.", `href="/"`)

	h.wait()

	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Contains(t, "detail", rec.Detail, ops.ErrSiteExists.Error())
}

func TestSitePageOffersRemoveOutsideLive(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)

	cookie, _ := h.as(creator(), "")
	body := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.Contains(t, "staging", body, `href="/sites/staging/blog/remove"`, "Remove this site")

	body = h.request(http.MethodGet, "/sites/production/blog", nil, cookie).Body.String()
	testutil.NotContains(t, "production", body, "/remove")

	cookie, _ = h.as(platform(), "")
	body = h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.NotContains(t, "without remove", body, "/remove")
}

func TestRemovePageSaysWhatIsKept(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)

	cookie, _ := h.as(creator(), "")
	w := h.request(http.MethodGet, "/sites/staging/blog/remove", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "page", w.Body.String(), "Remove blog from staging?", "uploaded files", `name="confirm"`)

	w = h.request(http.MethodGet, "/sites/production/blog/remove", nil, cookie)
	testutil.Equal(t, "live", w.Code, http.StatusBadRequest)

	cookie, _ = h.as(platform(), "")
	w = h.request(http.MethodGet, "/sites/staging/blog/remove", nil, cookie)
	testutil.Equal(t, "without remove", w.Code, http.StatusForbidden)
}

func TestRemoveNeedsTheSiteName(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	cookie, csrf := h.as(creator(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/remove", form(csrf, "confirm", siteShop), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "nothing was removed")
	testutil.Equal(t, "nothing uninstalled", len(h.ops.called("Uninstall")), 0)

	rec := h.audit.only(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
}

func TestRemoveUninstallsThenCommits(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	cookie, csrf := h.as(creator(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/remove", form(csrf, "confirm", " Blog "), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "Its uploaded files, its database and its backups are kept", `href="/"`)

	h.wait()

	testutil.Equal(t, "uninstalled", len(h.ops.called("Uninstall")), 1)

	deleted := h.ops.called("DeleteSite")
	testutil.DeepEqual(t, "deleted in the clone", deleted[0].args, []string{h.repo.dir})

	testutil.Equal(t, "commits", len(h.repo.commits), 1)

	commit := h.repo.commits[0]
	testutil.DeepEqual(t, "author", commit.author, gitrepo.Signature{Name: creator().Name, Email: creator().Email})
	testutil.DeepEqual(t, "files", commit.files, []string{stagingBlogFile})
	testutil.Contains(t, "message", commit.msg, "Remove blog from staging")

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "remove")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "detail", rec.Detail, "release uninstalled")
	testutil.Equal(t, "commit", rec.Commit, h.repo.head)
}

func TestRemoveWithoutReleaseStillDeletesTheFile(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	h.ops.siteOps.notInstalled = true
	cookie, csrf := h.as(creator(), "")

	h.request(http.MethodPost, "/sites/staging/blog/remove", form(csrf, "confirm", siteBlog), cookie)
	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 1)
	testutil.Equal(t, "detail", h.audit.finished(t).Detail, "no release")
}

func TestRemoveThatCannotUninstallKeepsTheFile(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	h.ops.siteOps.uninstallErr = errFake
	cookie, csrf := h.as(creator(), "")

	h.request(http.MethodPost, "/sites/staging/blog/remove", form(csrf, "confirm", siteBlog), cookie)
	h.wait()

	testutil.Equal(t, "nothing deleted", len(h.ops.called("DeleteSite")), 0)
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultFailed)
}

// A release Helm purged with resources left keeps the site file, so the
// site is still named in Git until someone has deleted what is left.
func TestRemoveThatLeavesResourcesKeepsTheFile(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	h.ops.siteOps.uninstallErr = ops.ErrPartlyUninstalled
	cookie, csrf := h.as(creator(), "")

	w := h.request(http.MethodPost, "/sites/staging/blog/remove", form(csrf, "confirm", siteBlog), cookie)
	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "some of its parts may not have been deleted")

	h.wait()

	testutil.Equal(t, "nothing deleted", len(h.ops.called("DeleteSite")), 0)
	testutil.Equal(t, "commits", len(h.repo.commits), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Contains(t, "detail", rec.Detail, "resources may be left")
}

func TestRemoveIsRefusedOnLive(t *testing.T) {
	t.Parallel()

	h := newSitesHarness(t)
	cookie, csrf := h.as(creator(), "")

	w := h.request(http.MethodPost, "/sites/production/blog/remove", form(csrf, "confirm", siteBlog), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Equal(t, "nothing uninstalled", len(h.ops.called("Uninstall")), 0)
	testutil.Equal(t, "detail", h.audit.only(t).Detail, "the environment is live")
}
