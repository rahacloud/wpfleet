package values_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/settings"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// settingsFile is a site file with the shapes settings meet: a block list,
// a quoted number, a nested mapping, a key-line comment and a secret.
const settingsFile = `# shop in production.
site: shop

domains:   # canonical first
  - shop.example.com
  - www.shop.example.com

database:
  password: abcdefghijklmnop1234

php:
  # PHP's limits
  memoryLimit: 256M   # enough for the shop

backup:
  enabled: false
  hour: "3"
`

// plan plans the settings on a file with src and returns what it becomes.
func plan(t *testing.T, src string, settings ...values.Setting) (string, error) {
	t.Helper()

	path := testutil.WriteFile(t, t.TempDir(), "shop.yaml", src)

	e, err := values.PlanSettings(path, settings)
	if err != nil {
		return "", err
	}

	testutil.NoError(t, e.Write())

	return testutil.ReadFile(t, path), nil
}

func TestPlanSettingsChangesOnlyTheValues(t *testing.T) {
	t.Parallel()

	got, err := plan(t, settingsFile,
		values.Setting{Path: settings.PathPHPMemoryLimit, Value: values.Text("512M")},
		values.Setting{Path: settings.PathBackupEnabled, Value: values.Flag(true)},
		values.Setting{Path: "backup.hour", Value: values.Number(4)},
		values.Setting{Path: settings.PathDomains, Value: values.List([]string{"shop.example.com"})},
	)
	testutil.NoError(t, err)

	want := strings.NewReplacer(
		"memoryLimit: 256M ", "memoryLimit: 512M ",
		"enabled: false", "enabled: true",
		`hour: "3"`, "hour: 4",
		"domains:   # canonical first\n  - shop.example.com\n  - www.shop.example.com\n",
		"domains: [shop.example.com]   # canonical first\n",
	).Replace(settingsFile)

	testutil.Equal(t, "file", got, want)
}

func TestPlanSettingsAddsMissingKeys(t *testing.T) {
	t.Parallel()

	got, err := plan(t, settingsFile,
		values.Setting{Path: "php.uploadMaxFilesize", Value: values.Text("128M")},
		values.Setting{Path: "resources.limits.memory", Value: values.Text("1Gi")},
		values.Setting{Path: "wordpress.accessibleHosts", Value: values.List([]string{"*.example.com"})},
	)
	testutil.NoError(t, err)

	want := strings.Replace(settingsFile, "php:\n", "php:\n  uploadMaxFilesize: 128M\n", 1) +
		"resources:\n  limits:\n    memory: 1Gi\n" +
		"wordpress:\n  accessibleHosts: ['*.example.com']\n"

	testutil.Equal(t, "file", got, want)
}

func TestPlanSettingsFillsAnEmptyKey(t *testing.T) {
	t.Parallel()

	got, err := plan(t, "site: shop\nphp:\ndomains:\n",
		values.Setting{Path: settings.PathPHPMemoryLimit, Value: values.Text("-1")},
		values.Setting{Path: settings.PathDomains, Value: values.List(nil)},
	)
	testutil.NoError(t, err)
	testutil.Equal(t, "file", got, "site: shop\nphp:\n  memoryLimit: \"-1\"\ndomains: []\n")
}

func TestPlanSettingsReplacesAFlowList(t *testing.T) {
	t.Parallel()

	got, err := plan(t, "domains: [a.example.com] # main\nsite: shop\n",
		values.Setting{Path: settings.PathDomains, Value: values.List([]string{"b.example.com", "c.example.com"})},
	)
	testutil.NoError(t, err)
	testutil.Equal(t, "file", got, "domains: [b.example.com, c.example.com] # main\nsite: shop\n")
}

func TestPlanSettingsOnAnEmptyFile(t *testing.T) {
	t.Parallel()

	got, err := plan(t, "", values.Setting{Path: settings.PathBackupEnabled, Value: values.Flag(true)})
	testutil.NoError(t, err)
	testutil.Equal(t, "file", got, "backup:\n  enabled: true\n")
}

func TestPlanSettingsRefusesLayoutsItCannotEdit(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		src     string
		setting values.Setting
	}{
		"flow mapping without the key": {
			src:     "resources: {}\n",
			setting: values.Setting{Path: "resources.limits.memory", Value: values.Text("1Gi")},
		},
		"comment between list items": {
			src:     "domains:\n  - a.example.com\n  # old\n  - b.example.com\n",
			setting: values.Setting{Path: settings.PathDomains, Value: values.List([]string{"a.example.com"})},
		},
		"block scalar": {
			src:     "php:\n  memoryLimit: |\n    256M\n",
			setting: values.Setting{Path: settings.PathPHPMemoryLimit, Value: values.Text("512M")},
		},
		"scalar on the path": {
			src:     "php: off\n",
			setting: values.Setting{Path: settings.PathPHPMemoryLimit, Value: values.Text("512M")},
		},
		"list over a scalar": {
			src:     "domains: shop.example.com\n",
			setting: values.Setting{Path: settings.PathDomains, Value: values.List([]string{"a.example.com"})},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := plan(t, tt.src, tt.setting)
			if !errors.Is(err, values.ErrUnsupportedLayout) {
				t.Fatalf("err = %v, want ErrUnsupportedLayout", err)
			}
		})
	}
}

func TestSettingsEditRefusesAChangedFile(t *testing.T) {
	t.Parallel()

	path := testutil.WriteFile(t, t.TempDir(), "shop.yaml", settingsFile)

	e, err := values.PlanSettings(path, []values.Setting{{Path: settings.PathBackupEnabled, Value: values.Flag(true)}})
	testutil.NoError(t, err)

	testutil.NoError(t, os.WriteFile(path, []byte(settingsFile+"# edited\n"), 0o600))

	err = e.Write()
	if !errors.Is(err, values.ErrChangedOnDisk) {
		t.Fatalf("err = %v, want ErrChangedOnDisk", err)
	}
}
