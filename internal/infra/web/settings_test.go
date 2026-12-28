package web_test

import (
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/web"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// blogSettingsFile is blog's site file in staging in the settings tests.
const blogSettingsFile = `site: blog
# canonical first
domains: [blog.example.com]
database:
  password: abcdefghijklmnop1234
php:
  memoryLimit: 256M   # tuned
`

// groupShop is the editor's group.
const groupShop = "shop-team"

// groupConfigurers may configure staging, and nothing else.
const groupConfigurers = "configurers"

// configurer may change settings in staging but not deploy.
func configurer() access.Identity {
	return access.Identity{
		Subject: "configurer", Email: "configurer@example.com", Name: "Configurer", Groups: []string{groupConfigurers},
	}
}

// settingsPath is the settings page of blog in staging.
const settingsPath = "/sites/staging/blog/settings"

// settingsHarness is a harness whose settings editor is the real FleetOps
// on a fleet in a temporary directory, which is the fake clone too, and
// whose platform team may also configure.
func settingsHarness(t *testing.T) (*harness, string) {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", "environments:\n  - name: staging\n    namespace: wp-staging\n")
	testutil.WriteFile(t, dir, stagingBlogFile, blogSettingsFile)

	everything := []access.Permission{
		access.View, access.Deploy, access.Login, access.Backup, access.Restore, access.Configure,
	}

	h := newHarnessWith(t, func(d *web.Deps) {
		d.Access = fakeAccess{
			groupShop:        {envStaging: {access.View, access.Login}},
			groupPlatform:    {envDev: everything, envStaging: everything, envProd: everything},
			groupConfigurers: {envStaging: {access.Configure}},
		}
		d.Settings = web.FleetOps{
			Dir: func() string { return dir }, Getenv: nil, Authors: nil, Revisions: nil, Commits: nil, Code: nil,
		}
	})
	h.repo.dir = dir

	return h, dir
}

// settingsHash is the hash of blog's values in the fleet at dir as the
// settings page puts it in the form.
func settingsHash(t *testing.T, dir string) string {
	t.Helper()

	fleetOps := web.FleetOps{
		Dir: func() string { return dir }, Getenv: nil, Authors: nil, Revisions: nil, Commits: nil, Code: nil,
	}
	s, err := fleetOps.ReadSettings(envStaging, siteBlog)
	testutil.NoError(t, err)

	return s.Hash
}

// settingsForm is a save of blog's settings as the page would send it, filled
// from values with hash, with the given pairs over the page's own values.
func settingsForm(csrf, hash string, pairs ...string) url.Values {
	base := slices.Concat([]string{
		"hash", hash,
		fieldDomains, hostBlog,
		"php.memoryLimit", "256M",
		"replicas", "1",
		"backup.enabled", "false",
	}, pairs)

	return form(csrf, base...)
}

func TestSettingsPageShowsTheSettings(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, _ := h.as(platform(), "")

	w := h.request(http.MethodGet, settingsPath, nil, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)

	body := w.Body.String()
	testutil.Contains(t, "page", body,
		"Settings of blog", `name="php.memoryLimit"`, `value="256M"`, hostBlog,
		`name="hash" value="`+settingsHash(t, dir)+`"`,
		"Nightly backup", "Debug mode", "From the environment&#39;s shared settings or the default")
	testutil.NotContains(t, "no secret", body, "abcdefghijklmnop1234")
	testutil.NotContains(t, "no secret key", body, "database")

	site := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.Contains(t, "site page", site, `href="/sites/staging/blog/settings"`, "Change settings")
}

func TestSettingsPageInPersian(t *testing.T) {
	t.Parallel()

	h, _ := settingsHarness(t)
	cookie, _ := h.as(platform(), "fa")

	body := h.request(http.MethodGet, settingsPath, nil, cookie).Body.String()
	testutil.Contains(t, "page", body, "تنظیمات blog", "پشتیبان\u200cگیری شبانه", "ذخیره و به\u200cروزرسانی سایت")
}

func TestSettingsNeedConfigure(t *testing.T) {
	t.Parallel()

	h, _ := settingsHarness(t)
	cookie, csrf := h.as(editor(), "")

	testutil.Equal(t, "page", h.request(http.MethodGet, settingsPath, nil, cookie).Code, http.StatusForbidden)

	w := h.request(http.MethodPost, settingsPath, form(csrf, "debug", "true"), cookie)
	testutil.Equal(t, "save", w.Code, http.StatusForbidden)

	site := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.NotContains(t, "site page", site, "Change settings")

	rec := h.audit.only(t)
	testutil.Equal(t, "action", rec.Action, "configure")
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
}

func TestSettingsOffWithoutAnEditor(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	cookie, csrf := h.as(platform(), "")

	testutil.Equal(t, "page", h.request(http.MethodGet, settingsPath, nil, cookie).Code, http.StatusNotFound)
	testutil.Equal(t, "save", h.request(http.MethodPost, settingsPath, form(csrf), cookie).Code, http.StatusNotFound)

	site := h.request(http.MethodGet, "/sites/staging/blog", nil, cookie).Body.String()
	testutil.NotContains(t, "site page", site, "Change settings")
}

func TestSaveSettingsRefusesABackupWithoutStorage(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath,
		settingsForm(csrf, settingsHash(t, dir), "backup.enabled", "true"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "this environment has no backup storage")

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), blogSettingsFile)
}

func TestSaveSettingsCommitsAsThePersonAndDeploys(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	testutil.WriteFile(t, dir, "environments/staging/_shared.yaml",
		"backup:\n  s3:\n    endpoint: https://s3.example.com\n    bucket: backups\n")

	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"php.memoryLimit", "512M",
		"backup.enabled", "true",
		"database.password", "stolenstolenstolen1234",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie)
	testutil.Contains(t, "events", events.Body.String(), "Committed the settings as c0ffee10.", "Deployed revision 4")

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 1)

	commit := h.repo.commits[0]
	testutil.DeepEqual(t, "author", commit.author, gitrepo.Signature{Name: platform().Name, Email: platform().Email})
	testutil.DeepEqual(t, "files", commit.files, []string{stagingBlogFile})
	testutil.Contains(t, "message", commit.msg,
		"Change the settings of blog in staging", "php.memoryLimit: 256M -> 512M", "backup.enabled: false -> true",
		"Requested in wpfleet by Platform Person.")

	want := strings.Replace(blogSettingsFile, "memoryLimit: 256M ", "memoryLimit: 512M ", 1) + "backup:\n  enabled: true\n"
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), want)

	deploys := h.ops.called("Deploy")
	testutil.DeepEqual(t, "deployed the new commit", deploys[0].args, []string{h.repo.head})

	rec := h.audit.finished(t)
	testutil.Equal(t, "action", rec.Action, "configure")
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "commit", rec.Commit, h.repo.head)
	testutil.Contains(t, "detail", rec.Detail, "php.memoryLimit: 256M -> 512M")
}

func TestSaveSettingsRefusesInvalidValues(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"php.memoryLimit", "lots",
		"replicas", "3",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)

	body := w.Body.String()
	testutil.Contains(t, "page", body,
		"Some values cannot be used, so nothing was saved.",
		`value="lots"`, "Write a size such as 64M or 1G.",
		"More than one copy needs shared storage", `aria-invalid="true"`,
		`id="setting-php-memoryLimit-error"`)

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), blogSettingsFile)

	rec := h.audit.only(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
	testutil.Contains(t, "detail", rec.Detail, "replicas", "php.memoryLimit")
}

func TestSaveSettingsRefusesAChangedFile(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	hash := settingsHash(t, dir)
	testutil.WriteFile(t, dir, stagingBlogFile, blogSettingsFile+"# edited in Git\n")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, hash, "wordpress.debug", "true"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusConflict)
	testutil.Contains(t, "page", w.Body.String(),
		"Someone changed this site", `name="hash" value="`+settingsHash(t, dir)+`"`)

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "result", h.audit.only(t).Result, audit.ResultDenied)
}

// The file changed after the form was checked, between the sync and the
// commit: the save fails without a commit or a deploy.
func TestSaveSettingsRefusesAFileChangedWhileSaving(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	h.repo.onSync = func() { testutil.WriteFile(t, dir, stagingBlogFile, blogSettingsFile+"# pushed meanwhile\n") }
	cookie, csrf := h.as(platform(), "")

	h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir), "wordpress.debug", "true"), cookie)
	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)

	rec := h.audit.finished(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultFailed)
	testutil.Contains(t, "detail", rec.Detail, "changed since its settings were read")
}

func TestSaveSettingsWithoutChange(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir)), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "page", w.Body.String(), "Nothing was changed, so nothing was saved.")

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)

	rec := h.audit.only(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultOK)
	testutil.Equal(t, "detail", rec.Detail, "nothing changed")
}

func TestSaveSettingsIsRefusedWhileBusy(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	release, err := h.locks.TryLock(envStaging, siteBlog, "restore")
	testutil.NoError(t, err)

	defer release()

	save := settingsForm(csrf, settingsHash(t, dir), "wordpress.debug", "true")
	w := h.request(http.MethodPost, settingsPath, save, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusConflict)
	testutil.Equal(t, "result", h.audit.only(t).Result, audit.ResultBusy)
}

func TestSaveSettingsRefusesAFormWithoutHash(t *testing.T) {
	t.Parallel()

	h, _ := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, "", "wordpress.debug", "true"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "The form did not say which settings it was opened with")

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "result", h.audit.only(t).Result, audit.ResultDenied)
}

func TestSaveSettingsRefusesTooLittleMemory(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	save := settingsForm(csrf, settingsHash(t, dir), "php.memoryLimit", "16M")
	w := h.request(http.MethodPost, settingsPath, save, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "Write at least 32M.", "At least 32M.")
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
}

func TestSettingsPageShowsAnIgnoredHourReadOnly(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	testutil.WriteFile(t, dir, "environments/staging/_shared.yaml", "backup:\n  schedule: \"0 2 * * *\"\n")
	cookie, csrf := h.as(platform(), "")

	body := h.request(http.MethodGet, settingsPath, nil, cookie).Body.String()
	testutil.Contains(t, "page", body, "this hour has no effect")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir), "backup.hour", "5"), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "the hour cannot be changed")
}

func TestSaveSettingsRefusesAChangeOfTheMainHost(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	save := settingsForm(csrf, settingsHash(t, dir), fieldDomains, "www.example.com\nblog.example.com")
	w := h.request(http.MethodPost, settingsPath, save, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(), "The first address is the site&#39;s main address.")

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)
	testutil.Contains(t, "detail", h.audit.only(t).Detail, "domains")
}

// A push the remote took but answered with an error is retried on a clone
// that already holds the settings: the save deploys the branch without a
// second commit.
func TestSaveSettingsDeploysABranchThatAlreadyHoldsThem(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	held := strings.Replace(blogSettingsFile, "memoryLimit: 256M ", "memoryLimit: 512M ", 1)
	h.repo.onSync = func() { testutil.WriteFile(t, dir, stagingBlogFile, held) }
	cookie, csrf := h.as(platform(), "")

	save := settingsForm(csrf, settingsHash(t, dir), "php.memoryLimit", "512M")
	w := h.request(http.MethodPost, settingsPath, save, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "events", events, "The site already has these settings")

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), held)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 1)
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultOK)
}

// configure without deploy may save, and the save deploys, but the person
// sees only the plain steps: no key paths and no errors behind a failure.
func TestSaveSettingsWithConfigureOnly(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	who := configurer()
	cookie, csrf := h.as(who, "")

	keyPath := `dir="ltr">php.memoryLimit</code>`
	platformCookie, _ := h.as(platform(), "")
	deployer := h.request(http.MethodGet, settingsPath, nil, platformCookie).Body.String()
	testutil.Contains(t, "key paths for deploy", deployer, keyPath)

	page := h.request(http.MethodGet, settingsPath, nil, cookie)
	testutil.Equal(t, "page", page.Code, http.StatusOK)
	testutil.NotContains(t, "no key paths", page.Body.String(), keyPath)

	save := settingsForm(csrf, settingsHash(t, dir), "wordpress.debug", "true")
	w := h.request(http.MethodPost, settingsPath, save, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "plain steps", events, "The new settings are saved.")
	for _, engineering := range []string{"c0ffee10", "Committing the settings to Git", "Deployed revision"} {
		testutil.NotContains(t, "no engineering steps", events, engineering)
	}

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 1)
	testutil.Equal(t, "author", h.repo.commits[0].author.Email, who.Email)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 1)
	testutil.Equal(t, "result", h.audit.finished(t).Result, audit.ResultOK)
}

func TestSaveSettingsNeedsTheCSRFToken(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, _ := h.as(platform(), "")

	for _, token := range []string{"", "wrong-token"} {
		save := settingsForm(token, settingsHash(t, dir), "wordpress.debug", "true")
		w := h.request(http.MethodPost, settingsPath, save, cookie)
		testutil.Equal(t, "status", w.Code, http.StatusForbidden)
	}

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "deploys", len(h.ops.called("Deploy")), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), blogSettingsFile)
}

// A failed save shows a person with configure only what failed, not the
// error behind it.
func TestFailedSaveHidesTheErrorWithoutDeploy(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	h.repo.onSync = func() { testutil.WriteFile(t, dir, stagingBlogFile, blogSettingsFile+"# pushed meanwhile\n") }
	who := configurer()
	cookie, csrf := h.as(who, "")

	save := settingsForm(csrf, settingsHash(t, dir), "wordpress.debug", "true")
	w := h.request(http.MethodPost, settingsPath, save, cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	events := h.events(w.Header().Get("Location"), cookie).Body.String()
	testutil.Contains(t, "what failed", events, "The settings changed while saving")
	testutil.NotContains(t, "no error behind it", events, "changed since its settings were read")

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Contains(t, "audit", h.audit.finished(t).Detail, "changed since its settings were read")
}

// importerIni is php.extraIni as a site file holds it after the free-text
// tests save it.
const importerIni = "  extraIni: |\n    max_input_vars = 5000\n    ; for the importer\n"

func TestSaveSettingsWritesFreeText(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	page := h.request(http.MethodGet, settingsPath, nil, cookie).Body.String()
	testutil.Contains(t, "page", page, `name="php.extraIni"`, `name="wordpress.configExtra"`, "Extra php.ini lines")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"php.extraIni", "max_input_vars = 5000\r\n; for the importer\r\n",
		"wordpress.configExtra", "define('WP_CACHE', true);",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 1)
	testutil.Contains(t, "message", h.repo.commits[0].msg,
		"php.extraIni: changed (0 lines -> 2 lines)", "wordpress.configExtra: changed (0 lines -> 1 line)")
	testutil.NotContains(t, "no text in the message", h.repo.commits[0].msg, "max_input_vars")

	want := strings.Replace(blogSettingsFile, "php:\n", "php:\n"+importerIni, 1) +
		"wordpress:\n  configExtra: |\n    define('WP_CACHE', true);\n"
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), want)

	detail := h.audit.finished(t).Detail
	testutil.Contains(t, "detail", detail, "php.extraIni: changed (0 lines -> 2 lines)")
	testutil.NotContains(t, "no text in the audit", detail, "WP_CACHE")

	shown := h.request(http.MethodGet, settingsPath, nil, cookie).Body.String()
	testutil.Contains(t, "current value", shown, "max_input_vars = 5000\n; for the importer\n</textarea>")
}

func TestSaveSettingsRefusesBadFreeText(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"php.extraIni", "max_input_vars = 5000\nextension = /tmp/x.so",
		"wordpress.configExtra", "<?php define('A', 1);",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)

	testutil.Contains(t, "page", w.Body.String(),
		"extension on line 2 can run code and cannot be set here.",
		"Leave out &lt;?php, &lt;? and ?&gt;; the file already starts as PHP.",
		`id="setting-php-extraIni-error"`, `id="setting-wordpress-configExtra-error"`)
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), blogSettingsFile)
}

func TestFreeTextNeedsDeploy(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(configurer(), "")

	page := h.request(http.MethodGet, settingsPath, nil, cookie).Body.String()
	testutil.NotContains(t, "no php.ini field", page, `name="php.extraIni"`)
	testutil.NotContains(t, "no wp-config field", page, `name="wordpress.configExtra"`)

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"wordpress.configExtra", "define('A', 1);",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "nothing changed", w.Body.String(), "role=\"status\"")
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
}

func TestSaveSettingsWritesCodeThatStartsWithATab(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"wordpress.configExtra", "\tdefine('A', 1);\r\ndefine('B', 2);\r\n",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusSeeOther)

	h.wait()

	testutil.Equal(t, "commits", len(h.repo.commits), 1)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)),
		blogSettingsFile+"wordpress:\n  configExtra: |2\n    \tdefine('A', 1);\n    define('B', 2);\n")

	shown := h.request(http.MethodGet, settingsPath, nil, cookie).Body.String()
	testutil.Contains(t, "read back", shown, ">\tdefine(&#39;A&#39;, 1);\ndefine(&#39;B&#39;, 2);\n</textarea>")
}

func TestSaveSettingsRefusesALineSeparator(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"wordpress.configExtra", "define('A', 1);\u2028define('B', 2);",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(),
		"Remove the hidden character", `id="setting-wordpress-configExtra-error"`)
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), blogSettingsFile)
}

func TestSaveSettingsTakesALineBreakAloneAsEmpty(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"php.extraIni", "\r\n", "wordpress.configExtra", "\r\n\r\n",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusOK)
	testutil.Contains(t, "nothing changed", w.Body.String(), "role=\"status\"")
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), blogSettingsFile)
}

func TestSaveSettingsRefusesAnAnchoredValueAsAField(t *testing.T) {
	t.Parallel()

	h, dir := settingsHarness(t)
	anchored := blogSettingsFile + "wordpress:\n  configExtra: &extra |\n    define('A', 1);\n"
	testutil.WriteFile(t, dir, stagingBlogFile, anchored)

	cookie, csrf := h.as(platform(), "")

	w := h.request(http.MethodPost, settingsPath, settingsForm(csrf, settingsHash(t, dir),
		"wordpress.configExtra", "define('B', 2);",
	), cookie)
	testutil.Equal(t, "status", w.Code, http.StatusBadRequest)
	testutil.Contains(t, "page", w.Body.String(),
		"Change the site file in Git first", `id="setting-wordpress-configExtra-error"`)
	testutil.Equal(t, "commits", len(h.repo.commits), 0)
	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, stagingBlogFile)), anchored)

	rec := h.audit.only(t)
	testutil.Equal(t, "result", rec.Result, audit.ResultDenied)
	testutil.Contains(t, "detail", rec.Detail, "wordpress.configExtra")
}
