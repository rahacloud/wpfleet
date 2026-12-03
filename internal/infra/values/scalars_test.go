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

	// The old file sets a value the current one leaves to the shared
	// settings: keeping today's would mean deleting the key.
	_, err := values.KeepScalars([]byte("site: blog\ndatabase:\n  password: p\n"), []byte("site: blog\n"),
		fleet.SecretPaths())
	testutil.ErrorIs(t, err, values.ErrKeptValueMismatch)

	// A key without a value cannot be written in place.
	_, err = values.KeepScalars([]byte("database:\n  password:\n  user: u\n"), []byte("database:\n  password: p\n"),
		fleet.SecretPaths())
	testutil.ErrorIs(t, err, values.ErrUnsupportedLayout)

	// Nor can a key under a flow mapping or a scalar be added.
	for _, old := range []string{"salts: {note: x}\n", "salts: none\n"} {
		_, err = values.KeepScalars([]byte(old), []byte("salts:\n  authKey: a\n"), fleet.SecretPaths())
		testutil.ErrorIs(t, err, values.ErrUnsupportedLayout)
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

func TestKeepScalarsAddsWhatTheOldFileLacks(t *testing.T) {
	t.Parallel()

	current := "site: blog\ndatabase:\n  host: mariadb-blog\n  password: p\nsalts:\n  authKey: a\n  nonceKey: nonce\n"

	for name, tc := range map[string]struct{ old, want string }{
		"no parent keys": {
			old: "site: blog\nreplicas: 1",
			want: "site: blog\nreplicas: 1\ndatabase:\n  host: mariadb-blog\n  password: p\n" +
				"salts:\n  authKey: a\n  nonceKey: nonce\n",
		},
		"an empty file": {
			old:  "",
			want: "database:\n  host: mariadb-blog\n  password: p\nsalts:\n  authKey: a\n  nonceKey: nonce\n",
		},
		"keys under existing parents, in the file's indentation": {
			old: "database:\n    password: old # the password then\nsalts:\n    nonceKey: old\nsite: blog\n",
			want: "database:\n    host: mariadb-blog\n    password: p # the password then\nsalts:\n    authKey: a\n" +
				"    nonceKey: nonce\nsite: blog\n",
		},
		"an empty parent on the last line": {
			old:  "site: blog\nsalts:\n  authKey: old\n  nonceKey: old\ndatabase:",
			want: "site: blog\nsalts:\n  authKey: a\n  nonceKey: nonce\ndatabase:\n  host: mariadb-blog\n  password: p\n",
		},
		"an empty parent on the last line and a parent to append": {
			old: "site: blog\ndatabase:",
			want: "site: blog\ndatabase:\n  host: mariadb-blog\n  password: p\n\n" +
				"salts:\n  authKey: a\n  nonceKey: nonce\n",
		},
		"an empty value is replaced": {
			old:  "database:\n  host: \"\"\n  password: ''\nsalts:\n  authKey: a\n  nonceKey: nonce\n",
			want: "database:\n  host: \"mariadb-blog\"\n  password: 'p'\nsalts:\n  authKey: a\n  nonceKey: nonce\n",
		},
	} {
		out, err := values.KeepScalars([]byte(tc.old), []byte(current), fleet.KeptPaths())
		testutil.NoError(t, err)
		testutil.Equal(t, name, string(out), tc.want)
	}
}

// A kept value with the same text but another type is not the same value:
// Helm reads a plain 0123 as a number and a quoted one as a string.
func TestKeepScalarsKeepsTheType(t *testing.T) {
	t.Parallel()

	const (
		quoted = "database:\n  password: '0123'\n"
		plain  = "database:\n  password: 0123\n"
	)

	for name, tc := range map[string]struct{ old, current, want string }{
		"a quoted value replaces a plain one": {
			old:     "database:\n  password: 0123 # then\n",
			current: "database:\n  password: \"0123\"\n",
			want:    "database:\n  password: \"0123\" # then\n",
		},
		"a plain number replaces a quoted one": {
			old:     quoted,
			current: plain,
			want:    plain,
		},
		"a plain number replaces another in a flow mapping": {
			old:     "database: {password: 0777, user: u}\n",
			current: plain,
			want:    "database: {password: 0123, user: u}\n",
		},
		"the same quoted value stays": {
			old:     quoted,
			current: "database:\n  password: \"0123\"\n",
			want:    quoted,
		},
	} {
		out, err := values.KeepScalars([]byte(tc.old), []byte(tc.current), fleet.SecretPaths())
		testutil.NoError(t, err)
		testutil.Equal(t, name, string(out), tc.want)
	}

	// A number cannot be added without changing its type, so it is refused
	// rather than written as a string.
	_, err := values.KeepScalars([]byte("site: blog\n"), []byte(plain), fleet.SecretPaths())
	testutil.ErrorIs(t, err, values.ErrUnsupportedLayout)

	// Nor can a value with a tag of its own be kept.
	_, err = values.KeepScalars([]byte("database:\n  password: x\n"), []byte("database:\n  password: !!int 12\n"),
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
