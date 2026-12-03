package fleet_test

import (
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Names the tests of a new site use again and again.
const (
	news         = "news"
	newsRegistry = "registry.example.com/sites/news"
	wwwExample   = "www.example.com"
)

// noImage is a new site without an image.
func noImage() fleet.ImageRef {
	return fleet.ImageRef{Repository: "", Tag: "", Digest: ""}
}

// plainSite is a new site with no image.
func plainSite(name string, domains ...string) fleet.NewSite {
	return fleet.NewSite{Name: name, Domains: domains, Image: noImage()}
}

// testSecrets are valid secrets that are plainly not real ones.
func testSecrets() fleet.SiteSecrets {
	salts := make([]string, len(fleet.SaltKeys()))
	for i := range salts {
		salts[i] = "not-a-real-salt-" + fleet.SaltKeys()[i] + "-#%&*"
	}

	return fleet.SiteSecrets{Password: "NotARealPassword0123456789", Salts: salts}
}

func TestSiteFileWithoutDomains(t *testing.T) {
	t.Parallel()

	got, err := fleet.SiteFile(fleet.NewSite{Name: news, Domains: nil, Image: noImage()}, testSecrets())
	testutil.NoError(t, err)

	text := string(got)
	testutil.Contains(t, "file", text,
		"site: news\n", "domains: []\n", "password: NotARealPassword0123456789\n",
		`  authKey: "not-a-real-salt-authKey-#%&*"`, `  nonceSalt: "not-a-real-salt-nonceSalt-#%&*"`,
		"never regenerate")
}

func TestSiteFileWithDomains(t *testing.T) {
	t.Parallel()

	n := fleet.NewSite{Name: news, Domains: []string{"news.example.com", "www.news.example.com"}, Image: noImage()}

	got, err := fleet.SiteFile(n, testSecrets())
	testutil.NoError(t, err)
	testutil.Contains(t, "file", string(got), "domains:\n  - news.example.com\n  - www.news.example.com\n")
}

func TestSiteFileWithImage(t *testing.T) {
	t.Parallel()

	n := fleet.NewSite{
		Name: news, Domains: nil,
		Image: fleet.ImageRef{Repository: newsRegistry, Tag: "1.10", Digest: ""},
	}

	got, err := fleet.SiteFile(n, testSecrets())
	testutil.NoError(t, err)

	text := string(got)
	testutil.Contains(t, "file", text, "image:\n  repository: registry.example.com/sites/news\n  tag: \"1.10\"\n")
	testutil.True(t, "the image comes after the salts", strings.Index(text, "image:") > strings.Index(text, "salts:"))
}

func TestValidateImageTag(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"1", "1.10", "20261126-101500", "v2_rc.1", strings.Repeat("a", 128)} {
		testutil.NoError(t, fleet.ValidateImageTag(ok))
	}

	for _, bad := range []string{"", "-1", ".1", "a b", "a:b", "a\"b", strings.Repeat("a", 129)} {
		testutil.ErrorIs(t, fleet.ValidateImageTag(bad), fleet.ErrInvalidImageTag)
	}
}

func TestSiteFileRefuses(t *testing.T) {
	t.Parallel()

	short := testSecrets()
	short.Password = "short1"

	symbols := testSecrets()
	symbols.Password = "NotARealPassword0123456789$"

	quoted := testSecrets()
	quoted.Salts[3] = `a"b`

	dollar := testSecrets()
	dollar.Salts[0] = "a$b"

	few := testSecrets()
	few.Salts = few.Salts[:7]

	tests := []struct {
		name    string
		site    fleet.NewSite
		secrets fleet.SiteSecrets
		want    error
	}{
		{"name", fleet.NewSite{Name: "News", Domains: nil, Image: noImage()}, testSecrets(), fleet.ErrInvalidSiteName},
		{"domain", plainSite(news, "localhost"), testSecrets(), fleet.ErrInvalidDomain},
		{"repeated domain", plainSite(news, "a.example.com", "a.example.com"), testSecrets(), fleet.ErrInvalidDomain},
		{"short password", fleet.NewSite{Name: news, Domains: nil, Image: noImage()}, short, fleet.ErrInvalidSecrets},
		{"password symbols", fleet.NewSite{Name: news, Domains: nil, Image: noImage()}, symbols, fleet.ErrInvalidSecrets},
		{"quote in a salt", fleet.NewSite{Name: news, Domains: nil, Image: noImage()}, quoted, fleet.ErrInvalidSecrets},
		{"dollar in a salt", fleet.NewSite{Name: news, Domains: nil, Image: noImage()}, dollar, fleet.ErrInvalidSecrets},
		{
			"bad tag", fleet.NewSite{
				Name: news, Domains: nil,
				Image: fleet.ImageRef{Repository: newsRegistry, Tag: "-x", Digest: ""},
			},
			testSecrets(), fleet.ErrInvalidImageTag,
		},
		{
			"digest", fleet.NewSite{
				Name: news, Domains: nil,
				Image: fleet.ImageRef{Repository: newsRegistry, Tag: "1", Digest: "sha256:00"},
			},
			testSecrets(), fleet.ErrInvalidImage,
		},
		{"seven salts", fleet.NewSite{Name: news, Domains: nil, Image: noImage()}, few, fleet.ErrInvalidSecrets},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := fleet.SiteFile(tt.site, tt.secrets)
			testutil.ErrorIs(t, err, tt.want)
		})
	}
}

func TestValidateDomain(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"example.com", wwwExample, "a-b.example.com", "1.example.com"} {
		testutil.NoError(t, fleet.ValidateDomain(ok))
	}

	long := strings.Repeat("a", 64) + ".example.com"

	for _, bad := range []string{
		"", "example", "Example.com", "-a.example.com", "a-.example.com", "a..example.com",
		".example.com", "example.com.", "https://example.com", "a b.example.com", "*.example.com", long,
	} {
		testutil.ErrorIs(t, fleet.ValidateDomain(bad), fleet.ErrInvalidDomain)
	}
}

func TestSaltAlphabetNeedsNoEscape(t *testing.T) {
	t.Parallel()

	for _, c := range "\"'`\\$ " {
		testutil.True(t, "no "+string(c), !strings.ContainsRune(fleet.SaltAlphabet, c))
	}
}

func TestSiteFilePath(t *testing.T) {
	t.Parallel()

	env := fleet.Environment{
		Name: staging, Namespace: "wp-staging", Kubeconfig: "", Context: "",
		ValuesDir: "/fleet/environments/staging", PromoteFrom: "",
	}
	testutil.Equal(t, "path", fleet.SiteFilePath(env, "news"), "/fleet/environments/staging/news.yaml")
}

// A new site's name must leave room for wp_ in its database user.
func TestValidateNewSiteName(t *testing.T) {
	t.Parallel()

	testutil.NoError(t, fleet.ValidateNewSiteName(strings.Repeat("a", fleet.MaxNewSiteName)))
	testutil.ErrorIs(t, fleet.ValidateNewSiteName(strings.Repeat("a", fleet.MaxNewSiteName+1)), fleet.ErrSiteNameTooLong)
	testutil.ErrorIs(t, fleet.ValidateNewSiteName("My_Site"), fleet.ErrInvalidSiteName)

	_, err := fleet.SiteFile(plainSite(strings.Repeat("a", fleet.MaxNewSiteName+1)), testSecrets())
	testutil.ErrorIs(t, err, fleet.ErrSiteNameTooLong)
}

// Hosts gives every domain, else the one derived host.
func TestHosts(t *testing.T) {
	t.Parallel()

	v := vals(fleet.ValueSite, news, fleet.ValueDomainSuffix, "example.com", fleet.ValueHostLabelSuffix, "-dev")

	got, err := fleet.Hosts(v)
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "derived", got, []string{"news-dev.example.com"})

	v.lists[fleet.ValueDomains] = []string{"news.example.net", wwwExample}

	got, err = fleet.Hosts(v)
	testutil.NoError(t, err)
	testutil.DeepEqual(t, "domains", got, []string{"news.example.net", wwwExample})

	_, err = fleet.Hosts(vals(fleet.ValueSite, news))
	testutil.ErrorIs(t, err, fleet.ErrNoHost)
}
