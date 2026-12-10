package web_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/infra/gitlab"
	"github.com/rahacloud/wpfleet/internal/infra/web"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// The builds of the fake Git host.
const (
	devBlog   = "development/blog"
	buildSHA  = "1a2b3c4d5e6f708192a3b4c5d6e7f80912345678"
	buildTag  = "1a2b3c4d"
	buildURL  = "https://git.example.com/web/sites/blog/-/pipelines/1001"
	ownImage  = "registry.example.com/sites/blog"
	shopImage = "registry.example.com/sites/shop"
)

// fakeCode is a CodeReader whose sites run the image of their file and
// whose Git host has one successful build per site.
type fakeCode struct {
	mu       sync.Mutex
	settings web.CodeSettings
	off      error
	sites    map[string]code.Site
	builds   map[string]*code.Pipeline
	buildErr map[string]error
	siteErr  error
	writeErr error
	written  []string
	looks    map[string]int
}

func newFakeCode() *fakeCode {
	build := &code.Pipeline{
		ID: 1001, SHA: buildSHA, Ref: "main", Status: code.StatusSuccess, WebURL: buildURL,
		Created: testNow.Add(-time.Hour), Updated: testNow.Add(-30 * time.Minute),
	}

	return &fakeCode{
		mu: sync.Mutex{},
		settings: web.CodeSettings{
			Deploy: envDev, Interval: time.Minute, TagLength: code.DefaultTagLength, Registry: "registry.example.com/sites",
		},
		off: nil,
		sites: map[string]code.Site{
			siteBlog: {Name: siteBlog, Release: statusDeployed, Repository: ownImage, Tag: tagOld},
			siteShop: {Name: siteShop, Release: statusDeployed, Repository: shopImage, Tag: tagOld},
		},
		builds:   map[string]*code.Pipeline{siteBlog: build, siteShop: build},
		buildErr: map[string]error{},
		siteErr:  nil,
		writeErr: nil,
		written:  nil,
		looks:    map[string]int{},
	}
}

func (f *fakeCode) CodeSettings() (web.CodeSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.settings, f.off
}

func (f *fakeCode) SiteCode(_ context.Context, site string) (ops.SiteCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	sc := ops.SiteCode{
		Site: site, Project: "web/sites/" + site, URL: "https://git.example.com/web/sites/" + site,
		DefaultBranch: "main", Last: nil, Build: f.builds[site], Image: "", Deploy: f.settings.Deploy,
	}

	err := f.buildErr[site]
	if err != nil {
		return sc, err
	}

	if sc.Build != nil {
		failed := *sc.Build
		failed.ID, failed.Status, failed.SHA = 1002, "failed", "99999999aaaaaaaa"
		sc.Last = &failed
	}

	return sc, nil
}

func (f *fakeCode) LatestBuild(_ context.Context, site string) (*code.Pipeline, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.looks[site]++

	return f.builds[site], f.buildErr[site]
}

func (f *fakeCode) CodeSite(_, site string) (code.Site, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.sites[site], f.siteErr
}

func (f *fakeCode) SetImage(_, env, site, repository, tag string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.writeErr != nil {
		return nil, f.writeErr
	}

	s := f.sites[site]
	if s.Repository == repository && s.Tag == tag {
		return nil, nil
	}

	s.Repository, s.Tag = repository, tag
	f.sites[site] = s
	f.written = append(f.written, env+"/"+site+":"+tag)

	return []string{"environments/" + env + "/" + site + ".yaml"}, nil
}

// setSite replaces what the fake says of a site.
func (f *fakeCode) setSite(s code.Site) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.sites[s.Name] = s
}

// lookCount says how often the builds of a site were read.
func (f *fakeCode) lookCount(site string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.looks[site]
}

// codeHarness is a harness whose server reads code from fc.
func codeHarness(t *testing.T, fc *fakeCode) *harness {
	t.Helper()

	return newHarnessWith(t, func(d *web.Deps) { d.Code = fc })
}

// deploys lists the sites the fake deployed.
func (h *harness) deploys() []string {
	calls := h.ops.called("Deploy")
	sites := make([]string, 0, len(calls))

	for _, c := range calls {
		sites = append(sites, c.env+"/"+c.site)
	}

	return sites
}

func TestPollBuildsDeploysANewBuild(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.setSite(code.Site{Name: siteShop, Release: statusDeployed, Repository: shopImage, Tag: buildTag})

	h := codeHarness(t, fc)

	next := h.server.PollBuilds(context.Background())
	testutil.Equal(t, "next look", next, time.Minute)
	h.wait()

	testutil.DeepEqual(t, "written", fc.written, []string{"development/blog:" + buildTag})
	testutil.DeepEqual(t, "deployed", h.deploys(), []string{devBlog})

	testutil.Equal(t, "commits", len(h.repo.commits), 1)
	commit := h.repo.commits[0]
	testutil.Equal(t, "author", commit.author.Name, "wpfleet")
	testutil.Contains(t, "message", commit.msg, "Deploy build "+buildTag+" of blog to development", buildURL)
	testutil.Equal(t, "the commit is deployed", h.ops.called("Deploy")[0].args[0], h.repo.head)

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "autodeploy")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "actor", rec.Actor.Subject, web.AutoDeploySubject)
	testutil.Equal(t, "no email", rec.Actor.Email, "")
	testutil.Equal(t, "commit", rec.Commit, h.repo.head)
	testutil.Contains(t, "detail", rec.Detail, tagOld+" -> "+buildTag, buildURL)
}

func TestPollBuildsLeavesCurrentAndWaitingSites(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.setSite(code.Site{Name: siteBlog, Release: statusDeployed, Repository: ownImage, Tag: buildTag})
	fc.setSite(code.Site{Name: siteShop, Release: "", Repository: shopImage, Tag: tagOld})

	h := codeHarness(t, fc)

	h.server.PollBuilds(context.Background())
	h.wait()

	testutil.Equal(t, "nothing written", len(fc.written), 0)
	testutil.Equal(t, "nothing deployed", len(h.deploys()), 0)
	testutil.Equal(t, "nothing audited", len(h.audit.all()), 0)
	testutil.Equal(t, "the build of the current site was read", fc.lookCount(siteBlog), 1)
	testutil.Equal(t, "a site without a release costs the Git host nothing", fc.lookCount(siteShop), 0)

	cookie, _ := h.as(platform(), "en")

	w := h.request(http.MethodGet, "/sites/development/shop/code", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "says why", w.Body.String(), "not installed here yet")
}

func TestPollBuildsDoesNotRetryAFailedBuild(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.setSite(code.Site{Name: siteShop, Release: statusDeployed, Repository: shopImage, Tag: buildTag})

	h := codeHarness(t, fc)
	h.ops.deployErr = "the pods did not get ready"

	h.server.PollBuilds(context.Background())

	// The commit is in and the release failed, by the update's own hand:
	// the file names the build, so the next look leaves it.
	fc.setSite(code.Site{Name: siteBlog, Release: code.ReleaseFailed, Repository: ownImage, Tag: buildTag})

	h.server.PollBuilds(context.Background())

	testutil.DeepEqual(t, "one deploy", h.deploys(), []string{devBlog})

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Contains(t, "detail", rec.Detail, "the pods did not get ready")

	cookie, _ := h.as(platform(), "en")

	w := h.request(http.MethodGet, "/sites/development/blog/code", nil, cookie)
	testutil.Contains(t, "the result", w.Body.String(), "Last automatic update", "wf-badge-bad", buildTag, "/tasks/")

	h.wait()
}

func TestPollBuildsDoesNotRetryAFailedCommit(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.setSite(code.Site{Name: siteShop, Release: statusDeployed, Repository: shopImage, Tag: buildTag})
	fc.writeErr = errFake

	h := codeHarness(t, fc)

	h.server.PollBuilds(context.Background())
	h.server.PollBuilds(context.Background())

	testutil.Equal(t, "no deploy", len(h.deploys()), 0)
	testutil.Equal(t, "no commit", len(h.repo.commits), 0)
	testutil.Equal(t, "one attempt", h.audit.finished(t).Result, audit.ResultFailed)

	cookie, _ := h.as(platform(), "en")

	w := h.request(http.MethodGet, "/sites/development/blog/code", nil, cookie)
	testutil.Contains(t, "waits", w.Body.String(), "The newest build could not be put on the site")

	h.wait()
}

func TestPollBuildsGoesOnPastAFailedSite(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.buildErr[siteBlog] = gitlab.ErrUnauthorized
	fc.setSite(code.Site{Name: siteShop, Release: statusDeployed, Repository: "", Tag: ""})

	h := codeHarness(t, fc)

	h.server.PollBuilds(context.Background())
	h.wait()

	testutil.DeepEqual(t, "the other site is deployed", h.deploys(), []string{"development/shop"})
	testutil.DeepEqual(t, "with its own image", fc.written, []string{"development/shop:" + buildTag})

	// The failed site is backed off: the clock has not moved, so the next
	// look leaves it alone.
	h2 := codeHarness(t, fc)
	h2.server.PollBuilds(context.Background())
	h2.server.PollBuilds(context.Background())
	h2.wait()

	testutil.Equal(t, "looked at once by the second server", fc.lookCount(siteBlog), 2)
}

func TestPollBuildsIsOffWithoutCode(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.off = ops.ErrNoCodeToken

	h := codeHarness(t, fc)

	testutil.Equal(t, "next look", h.server.PollBuilds(context.Background()), time.Minute)
	h.wait()
	testutil.Equal(t, "no look", fc.lookCount(siteBlog), 0)

	cookie, _ := h.as(platform(), "en")

	w := h.request(http.MethodGet, "/sites/development/blog", nil, cookie)
	testutil.NotContains(t, "no code section", w.Body.String(), "/sites/development/blog/code")

	w = h.request(http.MethodGet, "/sites/development/blog/code", nil, cookie)
	testutil.Equal(t, "fragment", w.Code, http.StatusNotFound)

	// A server without Code has no section either.
	plain := newHarness(t)
	testutil.Equal(t, "next look", plain.server.PollBuilds(context.Background()), time.Minute)
}

func TestPollBuildsSkipsABusySite(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	fc.setSite(code.Site{Name: siteShop, Release: statusDeployed, Repository: shopImage, Tag: buildTag})

	h := codeHarness(t, fc)

	release, err := h.locks.TryLock(envDev, siteBlog, "backup")
	testutil.NoError(t, err)

	h.server.PollBuilds(context.Background())
	testutil.Equal(t, "not deployed while busy", len(h.deploys()), 0)

	release()
	h.server.PollBuilds(context.Background())
	h.wait()

	testutil.DeepEqual(t, "deployed once free", h.deploys(), []string{devBlog})
}

func TestCodeFragment(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	h := codeHarness(t, fc)

	cookie, _ := h.as(platform(), "en")

	w := h.request(http.MethodGet, "/sites/development/blog", nil, cookie)
	testutil.Contains(t, "the page loads the section", w.Body.String(), "/sites/development/blog/code")

	w = h.request(http.MethodGet, "/sites/development/blog/code", nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)

	body := w.Body.String()
	testutil.Contains(t, "code", body, "web/sites/blog", "Last build", "Failed", "Last successful build",
		"Succeeded", buildURL, "30 minutes ago", "every new successful build of", "replaced by the next build",
		"<code dir=\"ltr\">"+buildTag+"</code>")

	w = h.request(http.MethodGet, "/sites/staging/blog/code", nil, cookie)
	testutil.Contains(t, "another environment", w.Body.String(), "Off here: new builds go to development")

	// An editor without deploy sees no commit.
	editorCookie, _ := h.as(editor(), "fa")

	w = h.request(http.MethodGet, "/sites/staging/blog/code", nil, editorCookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.NotContains(t, "no commit", w.Body.String(), buildTag)
	testutil.Contains(t, "Persian", w.Body.String(), "آخرین ساخت")

	// A site the person may not see is refused.
	w = h.request(http.MethodGet, "/sites/development/blog/code", nil, editorCookie)
	testutil.Equal(t, "refused", w.Code, http.StatusForbidden)

	fc.buildErr[siteShop] = gitlab.ErrNotFound

	w = h.request(http.MethodGet, "/sites/development/shop/code", nil, cookie)
	testutil.Contains(t, "not found", w.Body.String(), "There is no code project web/sites/shop")
}

func TestAutoDeployInActivity(t *testing.T) {
	t.Parallel()

	fc := newFakeCode()
	h := codeHarness(t, fc)

	h.server.PollBuilds(context.Background())

	cookie, _ := h.as(platform(), "en")

	w := h.request(http.MethodGet, "/activity/tasks", nil, cookie)
	body := w.Body.String()
	testutil.Contains(t, "activity", body, "wpfleet, automatically", "Automatic update")
	testutil.True(t, "no person", !strings.Contains(body, "auto-deploy</span>"))
}
