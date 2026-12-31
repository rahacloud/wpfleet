package ops_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Names the tests of a new site use again and again.
const (
	stagingEnv = "staging"
	newsSite   = "news"
)

// newSiteFleet writes a fleet with blog in staging and an empty
// development, which has no values directory yet.
func newSiteFleet(t *testing.T) *ops.Fleet {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", "environments:\n"+
		"  - name: development\n    namespace: wp-development\n"+
		"  - name: staging\n    namespace: wp-staging\n    promoteFrom: development\n")
	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", "site: blog\n")

	f, err := ops.LoadFleet(dir)
	testutil.NoError(t, err)

	return f
}

func TestNewSite(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)

	res, err := ops.NewSite(f, stagingEnv, newsSite, ops.NewSiteOptions{
		Domains: []string{"news.example.com"}, Tag: "", Random: nil,
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "file", res.File, filepath.Join(f.Dir, "environments", stagingEnv, "news.yaml"))

	v, err := values.Load(res.File)
	testutil.NoError(t, err)
	testutil.Equal(t, "site", v.String("site"), newsSite)
	testutil.DeepEqual(t, "domains", v.StringSlice("domains"), []string{"news.example.com"})
	testutil.Equal(t, "password length", len(v.String("database.password")), fleet.PasswordLength)

	for _, key := range fleet.SaltKeys() {
		testutil.Equal(t, key, len(v.String("salts."+key)), fleet.SaltLength)
	}

	info, err := os.Stat(res.File)
	testutil.NoError(t, err)
	testutil.Equal(t, "mode", info.Mode().Perm(), os.FileMode(0o600))

	sites, err := f.Sites(fleet.Environment{
		Name: stagingEnv, Namespace: "", Kubeconfig: "", Context: "",
		ValuesDir: filepath.Join(f.Dir, "environments", stagingEnv), PromoteFrom: "",
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "sites", len(sites), 2)
}

// Every site gets its own secrets.
func TestNewSiteSecretsDiffer(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)

	a, err := ops.NewSite(f, stagingEnv, newsSite, ops.NewSiteOptions{Domains: nil, Tag: "", Random: nil})
	testutil.NoError(t, err)

	b, err := ops.NewSite(f, stagingEnv, "shop", ops.NewSiteOptions{Domains: nil, Tag: "", Random: nil})
	testutil.NoError(t, err)

	va, err := values.Load(a.File)
	testutil.NoError(t, err)

	vb, err := values.Load(b.File)
	testutil.NoError(t, err)

	testutil.True(t, "passwords differ", va.String("database.password") != vb.String("database.password"))
	testutil.True(t, "salts differ", va.String("salts.authKey") != vb.String("salts.authKey"))
}

func TestNewSiteMakesTheValuesDirectory(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)

	res, err := ops.NewSite(f, "development", newsSite, ops.NewSiteOptions{Domains: nil, Tag: "", Random: nil})
	testutil.NoError(t, err)
	testutil.Contains(t, "file", testutil.ReadFile(t, res.File), "site: news\n", "domains: []\n")

	info, err := os.Stat(filepath.Dir(res.File))
	testutil.NoError(t, err)
	testutil.Equal(t, "mode", info.Mode().Perm(), os.FileMode(0o750))
}

func TestNewSiteRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     string
		site    string
		domains []string
		want    error
	}{
		{"an existing site", stagingEnv, "blog", nil, ops.ErrSiteExists},
		{"a name that is no DNS label", stagingEnv, "My_Site", nil, fleet.ErrInvalidSiteName},
		{"a domain that is no host name", stagingEnv, newsSite, []string{"http://news.example.com"}, fleet.ErrInvalidDomain},
		{"an unknown environment", "production", newsSite, nil, fleet.ErrUnknownEnvironment},
		{"a name too long for its database user", stagingEnv, strings.Repeat("a", 30), nil, fleet.ErrSiteNameTooLong},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newSiteFleet(t)

			_, err := ops.NewSite(f, tt.env, tt.site, ops.NewSiteOptions{Domains: tt.domains, Tag: "", Random: nil})
			testutil.ErrorIs(t, err, tt.want)
		})
	}
}

// The existing site file, which holds a running site's secrets, is never
// replaced.
func TestNewSiteKeepsAnExistingFile(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)
	path := filepath.Join(f.Dir, "environments", stagingEnv, "blog.yaml")

	_, err := ops.NewSite(f, stagingEnv, "blog", ops.NewSiteOptions{Domains: nil, Tag: "", Random: nil})
	testutil.ErrorIs(t, err, ops.ErrSiteExists)
	testutil.Equal(t, "untouched", testutil.ReadFile(t, path), "site: blog\n")
}

func TestNewSiteRandomFails(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)

	_, err := ops.NewSite(f, stagingEnv, newsSite, ops.NewSiteOptions{Domains: nil, Tag: "", Random: bytes.NewReader(nil)})
	testutil.ErrorIs(t, err, io.EOF)

	_, err = os.Stat(filepath.Join(f.Dir, "environments", stagingEnv, "news.yaml"))
	testutil.True(t, "no file", os.IsNotExist(err))
}

// A byte that would favour the first characters of the alphabet is drawn
// again, not folded onto them.
func TestRandomStringIsUniform(t *testing.T) {
	t.Parallel()

	// 62 characters: bytes from 248 up are drawn again.
	random := bytes.NewReader([]byte{255, 0, 61, 62, 247, 248, 1, 2})
	got, err := ops.RandomString(random, fleet.PasswordAlphabet, 4)
	testutil.NoError(t, err)
	testutil.Equal(t, "drawn", got, "A9A9")

	long, err := ops.RandomString(rand.Reader, fleet.SaltAlphabet, 512)
	testutil.NoError(t, err)
	testutil.Equal(t, "only the alphabet", strings.Trim(long, fleet.SaltAlphabet), "")
}

// fakeUninstaller records the releases it removes.
type fakeUninstaller struct {
	removed []string
	missing bool
}

func (u *fakeUninstaller) Uninstall(site, namespace string) (bool, error) {
	if u.missing {
		return false, nil
	}

	u.removed = append(u.removed, namespace+"/"+site)

	return true, nil
}

func TestUninstall(t *testing.T) {
	t.Parallel()

	env := openStaging(t, t.TempDir())

	site, err := env.Site("blog")
	testutil.NoError(t, err)

	u := &fakeUninstaller{removed: nil, missing: false}

	removed, err := ops.Uninstall(t.Context(), env, site, ops.UninstallOptions{Releases: u})
	testutil.NoError(t, err)
	testutil.True(t, "removed", removed)
	testutil.DeepEqual(t, "releases", u.removed, []string{"wp-staging/blog"})

	u.missing = true

	removed, err = ops.Uninstall(t.Context(), env, site, ops.UninstallOptions{Releases: u})
	testutil.NoError(t, err)
	testutil.True(t, "nothing to remove", !removed)
}

func TestDeleteSiteFile(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)

	path, err := ops.DeleteSiteFile(f, stagingEnv, "blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "path", path, filepath.Join(f.Dir, "environments", stagingEnv, "blog.yaml"))

	_, err = os.Stat(path)
	testutil.True(t, "deleted", os.IsNotExist(err))

	_, err = ops.DeleteSiteFile(f, stagingEnv, "blog")
	testutil.ErrorIs(t, err, fleet.ErrUnknownSite)
}

func TestNewSiteWithTag(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)
	f.Fleet.Registry = "registry.example.com/sites"

	res, err := ops.NewSite(f, stagingEnv, newsSite, ops.NewSiteOptions{Domains: nil, Tag: "20261126-101500", Random: nil})
	testutil.NoError(t, err)
	testutil.Equal(t, "image", res.Image, "registry.example.com/sites/news:20261126-101500")

	v, err := values.Load(res.File)
	testutil.NoError(t, err)
	testutil.Equal(t, "repository", v.String("image.repository"), "registry.example.com/sites/news")
	testutil.Equal(t, "tag", v.String("image.tag"), "20261126-101500")
}

func TestNewSiteTagWithoutRegistry(t *testing.T) {
	t.Parallel()

	f := newSiteFleet(t)

	_, err := ops.NewSite(f, stagingEnv, newsSite, ops.NewSiteOptions{Domains: nil, Tag: "1.0", Random: nil})
	testutil.ErrorIs(t, err, ops.ErrNoRegistry)
}

// freeDomain is a host no site of hostsFleet serves.
const freeDomain = "news.example.org"

// hostsFleet writes a fleet whose development derives <site>-dev.example.com,
// and whose staging has blog on blog.example.com and www.blog.example.com
// and agenda, by mistake, on news-dev.example.com.
func hostsFleet(t *testing.T) *ops.Fleet {
	t.Helper()

	f := newSiteFleet(t)
	testutil.WriteFile(t, f.Dir, "environments/development/_shared.yaml",
		"domainSuffix: example.com\nhostLabelSuffix: -dev\n")
	testutil.WriteFile(t, f.Dir, "environments/staging/blog.yaml",
		"site: blog\ndomains: [blog.example.com, www.blog.example.com]\n")
	testutil.WriteFile(t, f.Dir, "environments/staging/agenda.yaml",
		"site: agenda\ndomains: [news-dev.example.com]\n")

	return f
}

// A new site may not serve a host that a site of another environment
// serves, by its domains or by the host its environment derives: the
// environments may share one ingress controller.
func TestNewSiteRefusesAHostTaken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		domains []string
		host    string
		owner   string
	}{
		{"a domain of another site", []string{freeDomain, "www.blog.example.com"}, "www.blog.example.com", historySite},
		{"the derived host", nil, "news-dev.example.com", "agenda"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := hostsFleet(t)

			_, err := ops.NewSite(f, "development", newsSite, ops.NewSiteOptions{Domains: tt.domains, Tag: "", Random: nil})
			testutil.ErrorIs(t, err, ops.ErrHostTaken)

			var taken *ops.HostTakenError
			testutil.True(t, "names the host", errors.As(err, &taken))
			testutil.Equal(t, "host", taken.Host, tt.host)
			testutil.Equal(t, "site", taken.Site, tt.owner)
			testutil.Equal(t, "env", taken.Env, stagingEnv)

			_, err = os.Stat(filepath.Join(f.Dir, "environments", "development", newsSite+".yaml"))
			testutil.True(t, "no file", os.IsNotExist(err))
		})
	}
}

// Hosts nobody serves are free, and a fleet with an environment that has
// no values directory yet is read without error.
func TestCheckNewSiteHostsFree(t *testing.T) {
	t.Parallel()

	f := hostsFleet(t)

	testutil.NoError(t, ops.CheckNewSiteHosts(f, "development", "events", nil))
	testutil.NoError(t, ops.CheckNewSiteHosts(f, stagingEnv, newsSite, []string{freeDomain}))
	testutil.NoError(t, ops.CheckNewSiteHosts(newSiteFleet(t), stagingEnv, newsSite, []string{freeDomain}))
}
