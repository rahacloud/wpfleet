package values_test

import (
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// oldSite is a site file from an earlier commit: another image and other
// secrets than the current one.
const oldSite = `# blog in production.
site: blog
image:
  repository: registry.example.com/sites/blog
  tag: "20261101-090000"
database:
  password: oldpassword0000   # the password then
salts: {authKey: 'old-auth', secureAuthKey: "old-secure"}
`

// currentSite is the same site file now.
const currentSite = `site: blog
image:
  repository: registry.example.com/sites/blog
  tag: "20261126-101500"
database:
  password: newpassword1111
salts:
  authKey: "new-auth"
  secureAuthKey: new-secure
`

func TestKeepScalars(t *testing.T) {
	t.Parallel()

	out, err := values.KeepScalars([]byte(oldSite), []byte(currentSite), fleet.SecretPaths())
	testutil.NoError(t, err)

	// The old file comes back byte for byte, with only the secrets' values
	// replaced by the current ones in the old file's quoting.
	want := strings.NewReplacer(
		"oldpassword0000", "newpassword1111",
		"'old-auth'", "'new-auth'",
		`"old-secure"`, `"new-secure"`,
	).Replace(oldSite)
	testutil.Equal(t, "file", string(out), want)

	// Keeping secrets that are already the same changes nothing.
	same, err := values.KeepScalars(out, []byte(currentSite), fleet.SecretPaths())
	testutil.NoError(t, err)
	testutil.Equal(t, "unchanged", string(same), string(out))
}

func TestKeepScalarsRefusesAMismatch(t *testing.T) {
	t.Parallel()

	bareFile := "site: blog\nsalts:\n  authKey: a\n"
	fullFile := "site: blog\ndatabase:\n  password: p\nsalts:\n  authKey: b\n"

	for name, files := range map[string][2]string{
		"the old file has no password": {bareFile, fullFile},
		"the new file has no password": {fullFile, bareFile},
		"an empty password is unset":   {"database:\n  password: \"\"\n", "database:\n  password: p\n"},
	} {
		_, err := values.KeepScalars([]byte(files[0]), []byte(files[1]), fleet.SecretPaths())
		if err == nil {
			t.Fatalf("%s: no error", name)
		}

		testutil.ErrorIs(t, err, values.ErrSecretMismatch)
	}

	// Neither file setting a secret is fine.
	out, err := values.KeepScalars([]byte("site: blog\n"), []byte("site: blog\nimage: {}\n"), fleet.SecretPaths())
	testutil.NoError(t, err)
	testutil.Equal(t, "no secrets", string(out), "site: blog\n")

	// A secret that is not a scalar cannot be kept in place.
	_, err = values.KeepScalars([]byte("database:\n  password: [a]\n"), []byte("database:\n  password: p\n"),
		fleet.SecretPaths())
	testutil.ErrorIs(t, err, values.ErrUnsupportedLayout)
}

func TestRedactScalars(t *testing.T) {
	t.Parallel()

	out, err := values.RedactScalars([]byte(currentSite), fleet.SecretPaths(), "(secret)")
	testutil.NoError(t, err)

	got := string(out)
	for _, secret := range []string{"newpassword1111", "new-auth", "new-secure"} {
		testutil.NotContains(t, "redacted", got, secret)
	}

	testutil.Contains(t, "redacted", got, "password: (secret)", `authKey: "(secret)"`, `tag: "20261126-101500"`)
}

func TestPlanContent(t *testing.T) {
	t.Parallel()

	path := testutil.WriteFile(t, t.TempDir(), "blog.yaml", currentSite)

	edit, err := values.PlanContent(path, []byte(oldSite), fleet.SecretPaths())
	testutil.NoError(t, err)
	testutil.True(t, "changed", edit.Changed())
	testutil.Equal(t, "before", string(edit.Before), currentSite)
	testutil.Contains(t, "after", string(edit.After), `tag: "20261101-090000"`, "password: newpassword1111")
	testutil.Equal(t, "nothing written yet", testutil.ReadFile(t, path), currentSite)

	testutil.NoError(t, edit.Write())
	testutil.Equal(t, "written", testutil.ReadFile(t, path), string(edit.After))
}
