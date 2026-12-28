package ops_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/domain/settings"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// debugOn turns debug mode on.
const debugOn = "true"

// shopFile is the site file of shop in the settings tests.
const shopFile = `site: shop
# the canonical host first
domains: [shop.example.com]
database:
  password: abcdefghijklmnop1234
php:
  memoryLimit: 256M   # tuned for the shop
`

// backupStorage is the storage under backup, which a backup turned on needs.
const backupStorage = "  s3:\n    endpoint: https://s3.example.com\n    bucket: backups\n"

// settingsFleet writes a fleet with shop in production, whose shared file
// turns backups on, and returns the fleet and the site.
func settingsFleet(t *testing.T) (*ops.Fleet, fleet.Site) {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", "environments:\n  - name: production\n    namespace: wp-production\n")
	testutil.WriteFile(t, dir, "environments/production/_shared.yaml", "backup:\n  enabled: true\n"+backupStorage)
	testutil.WriteFile(t, dir, "environments/production/shop.yaml", shopFile)

	f, err := ops.LoadFleet(dir)
	testutil.NoError(t, err)

	env, err := f.Fleet.Environment("production")
	testutil.NoError(t, err)

	sites, err := f.Sites(env)
	testutil.NoError(t, err)

	return f, sites[0]
}

// field finds a setting of s.
func field(t *testing.T, s ops.SiteSettings, path string) ops.SettingField {
	t.Helper()

	i := slices.IndexFunc(s.Fields, func(f ops.SettingField) bool { return f.Path == path })
	if i < 0 {
		t.Fatalf("no field %s", path)
	}

	return s.Fields[i]
}

func TestReadSettings(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	s, err := ops.ReadSettings(f, site)
	testutil.NoError(t, err)

	testutil.Equal(t, "fields", len(s.Fields), len(settings.Keys()))
	testutil.True(t, "hash", s.Hash != "")

	memory := field(t, s, settings.PathPHPMemoryLimit)
	testutil.Equal(t, "php.memoryLimit", memory.Value.String(), "256M")
	testutil.True(t, "php.memoryLimit is in the file", memory.InFile)

	backup := field(t, s, settings.PathBackupEnabled)
	testutil.True(t, "backup.enabled from _shared.yaml", backup.Value.Bool())
	testutil.True(t, "backup.enabled is not in the file", !backup.InFile)

	testutil.Equal(t, "replicas from the chart", field(t, s, settings.PathReplicas).Value.String(), "1")
	testutil.Equal(t, "domains", field(t, s, settings.PathDomains).Value.String(), "shop.example.com")

	for _, fl := range s.Fields {
		if strings.HasPrefix(fl.Path, "database") || strings.HasPrefix(fl.Path, "salts") {
			t.Errorf("secret %s is among the settings", fl.Path)
		}
	}
}

func TestPlanAndApplySettings(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	read, err := ops.ReadSettings(f, site)
	testutil.NoError(t, err)

	p, err := ops.PlanSettings(f, site, map[string]string{
		settings.PathPHPMemoryLimit: "512M",
		settings.PathBackupEnabled:  "true", // already on through _shared.yaml: no change
		settings.PathBackupHour:     "4",
		settings.PathDomains:        "shop.example.com\nwww.shop.example.com",
	}, ops.SettingsOptions{Hash: read.Hash})
	testutil.NoError(t, err)

	testutil.DeepEqual(t, "summary", p.Summary(), []string{
		"domains: shop.example.com -> shop.example.com,www.shop.example.com",
		"php.memoryLimit: 256M -> 512M",
		"backup.hour: 3 -> 4",
	})

	testutil.NoError(t, ops.ApplySettings(p))

	want := strings.NewReplacer(
		"domains: [shop.example.com]", "domains: [shop.example.com, www.shop.example.com]",
		"memoryLimit: 256M ", "memoryLimit: 512M ",
	).Replace(shopFile) + "backup:\n  hour: 4\n"
	testutil.Equal(t, "file", testutil.ReadFile(t, site.File()), want)

	again, err := ops.PlanSettings(f, site, p.Assignments(), ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)
	testutil.True(t, "a second save changes nothing", !again.Changed())
}

func TestPlanSettingsRefusals(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	_, err := ops.PlanSettings(f, site, map[string]string{
		"database.password":          "x",
		"wordpress.configExtra":      "<?php",
		settings.PathReplicas:        "2",
		settings.PathPHPMaxExecution: "forever",
	}, ops.SettingsOptions{Hash: ""})
	testutil.ErrorIs(t, err, ops.ErrInvalidSettings)

	got := map[string]error{}
	for _, fe := range settings.FieldErrors(err) {
		got[fe.Path] = fe.Err
	}

	want := map[string]error{
		"database.password":          settings.ErrSecret,
		"wordpress.configExtra":      settings.ErrPHPTag,
		settings.PathReplicas:        settings.ErrNeedsSharedStorage,
		settings.PathPHPMaxExecution: settings.ErrNotInt,
	}

	for path, w := range want {
		if !errors.Is(got[path], w) {
			t.Errorf("%s: %v, want %v", path, got[path], w)
		}
	}

	testutil.Equal(t, "the file is untouched", testutil.ReadFile(t, site.File()), shopFile)
}

func TestPlanSettingsRefusesAStaleHash(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(fleet.Site){
		"the site file": func(site fleet.Site) {
			testutil.WriteFile(t, site.Env.ValuesDir, "shop.yaml", shopFile+"# edited\n")
		},
		// An inherited value the form showed moved, so saving the form
		// would pin the old one in the site file.
		"the shared file": func(site fleet.Site) {
			testutil.WriteFile(t, site.Env.ValuesDir, "_shared.yaml", "backup:\n  enabled: false\n")
		},
	} {
		f, site := settingsFleet(t)

		read, err := ops.ReadSettings(f, site)
		testutil.NoError(t, err)

		change(site)

		_, err = ops.PlanSettings(f, site, map[string]string{settings.PathDebug: debugOn},
			ops.SettingsOptions{Hash: read.Hash})
		if !errors.Is(err, ops.ErrSettingsChanged) {
			t.Errorf("%s changed: err = %v, want %v", name, err, ops.ErrSettingsChanged)
		}
	}
}

func TestSettingsHashIgnoresTheDirectory(t *testing.T) {
	t.Parallel()

	f1, site1 := settingsFleet(t)
	f2, site2 := settingsFleet(t)

	a, err := ops.ReadSettings(f1, site1)
	testutil.NoError(t, err)

	b, err := ops.ReadSettings(f2, site2)
	testutil.NoError(t, err)

	testutil.Equal(t, "hash of two clones", a.Hash, b.Hash)
}

func TestPlanSettingsLeavesUntouchedValuesAlone(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	// A host the form would lowercase stays as the file has it while the
	// person leaves the field alone.
	mixed := strings.Replace(shopFile, "[shop.example.com]", "[Shop.example.com]", 1)
	testutil.WriteFile(t, site.Env.ValuesDir, "shop.yaml", mixed)

	p, err := ops.PlanSettings(f, site, map[string]string{
		settings.PathDomains: "Shop.example.com\n",
		settings.PathDebug:   debugOn,
	}, ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)

	testutil.DeepEqual(t, "summary", p.Summary(), []string{"wordpress.debug: false -> true"})
}

func TestPlanSettingsRefusesAChangeOfTheMainHost(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	for _, domains := range []string{"www.shop.example.com", "www.shop.example.com,shop.example.com"} {
		_, err := ops.PlanSettings(f, site, map[string]string{settings.PathDomains: domains}, ops.SettingsOptions{Hash: ""})
		testutil.ErrorIs(t, err, ops.ErrInvalidSettings)
		testutil.ErrorIs(t, err, settings.ErrHostChange)
	}

	p, err := ops.PlanSettings(f, site, map[string]string{settings.PathDomains: "shop.example.com,www.shop.example.com"},
		ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)
	testutil.True(t, "another domain is planned", p.Changed())
	testutil.Equal(t, "the file is untouched", testutil.ReadFile(t, site.File()), shopFile)
}

func TestPlanSettingsRefusesAnIgnoredSetting(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)
	testutil.WriteFile(t, site.Env.ValuesDir, "_shared.yaml",
		"backup:\n  enabled: true\n  schedule: \"0 2 * * *\"\n"+backupStorage)

	s, err := ops.ReadSettings(f, site)
	testutil.NoError(t, err)
	testutil.True(t, "backup.hour is ignored", field(t, s, settings.PathBackupHour).Ignored)

	_, err = ops.PlanSettings(f, site, map[string]string{settings.PathBackupHour: "3"}, ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)

	_, err = ops.PlanSettings(f, site, map[string]string{settings.PathBackupHour: "5"}, ops.SettingsOptions{Hash: ""})
	testutil.ErrorIs(t, err, settings.ErrScheduleSet)
}

func TestApplySettingsRefusesAFileChangedAfterThePlan(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	p, err := ops.PlanSettings(f, site, map[string]string{settings.PathDebug: debugOn}, ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)

	testutil.WriteFile(t, site.Env.ValuesDir, "shop.yaml", shopFile+"# edited\n")

	testutil.ErrorIs(t, ops.ApplySettings(p), values.ErrChangedOnDisk)
}

func TestSettingsSiteNeedsNoCluster(t *testing.T) {
	t.Parallel()

	f, shop := settingsFleet(t)

	site, err := ops.SettingsSite(f, "production", "shop")
	testutil.NoError(t, err)
	testutil.Equal(t, "file", site.File(), shop.File())

	_, err = ops.SettingsSite(f, "production", "blog")
	testutil.ErrorIs(t, err, fleet.ErrUnknownSite)

	_, err = ops.SettingsSite(f, "staging", "shop")
	testutil.ErrorIs(t, err, fleet.ErrUnknownEnvironment)
}

// importerIni is php.extraIni as the site file holds it after the free-text
// tests save it.
const importerIni = "  extraIni: |\n    max_input_vars = 5000\n    ; for the importer\n"

func TestPlanSettingsWritesAndRemovesFreeText(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)

	p, err := ops.PlanSettings(f, site, map[string]string{
		settings.PathPHPExtraIni: "max_input_vars = 5000\r\n; for the importer\r\n",
		settings.PathConfigExtra: "define('WP_CACHE', true);",
	}, ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)

	testutil.DeepEqual(t, "summary", p.Summary(), []string{
		"php.extraIni: changed (0 lines -> 2 lines)",
		"wordpress.configExtra: changed (0 lines -> 1 line)",
	})
	testutil.NoError(t, ops.ApplySettings(p))

	written := strings.Replace(shopFile, "php:\n", "php:\n"+importerIni, 1) +
		"wordpress:\n  configExtra: |\n    define('WP_CACHE', true);\n"
	testutil.Equal(t, "file", testutil.ReadFile(t, site.File()), written)

	again, err := ops.PlanSettings(f, site, map[string]string{
		settings.PathPHPExtraIni: "max_input_vars = 5000\n; for the importer",
		settings.PathConfigExtra: "",
	}, ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)
	testutil.Equal(t, "changes", len(again.Changes), 1)
	testutil.DeepEqual(t, "summary", again.Summary(), []string{"wordpress.configExtra: changed (1 line -> 0 lines)"})
	testutil.NoError(t, ops.ApplySettings(again))

	removed := strings.Replace(shopFile, "php:\n", "php:\n"+importerIni, 1)
	testutil.Equal(t, "file", testutil.ReadFile(t, site.File()), removed)
}

func TestPlanSettingsEmptiesInheritedText(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)
	testutil.WriteFile(t, filepath.Dir(site.File()), "_shared.yaml", "wordpress:\n  configExtra: |\n    define('A', 1);\n")

	p, err := ops.PlanSettings(f, site, map[string]string{settings.PathConfigExtra: ""}, ops.SettingsOptions{Hash: ""})
	testutil.NoError(t, err)
	testutil.NoError(t, ops.ApplySettings(p))
	testutil.Equal(t, "file", testutil.ReadFile(t, site.File()), shopFile+"wordpress:\n  configExtra: \"\"\n")
}

func TestPlanSettingsRefusesALayoutItCannotEditAsAField(t *testing.T) {
	t.Parallel()

	f, site := settingsFleet(t)
	anchored := shopFile + "wordpress:\n  configExtra: &extra |\n    define('A', 1);\n"
	testutil.WriteFile(t, filepath.Dir(site.File()), "shop.yaml", anchored)

	_, err := ops.PlanSettings(f, site, map[string]string{
		settings.PathConfigExtra: "define('B', 2);",
		settings.PathDebug:       "true",
	}, ops.SettingsOptions{Hash: ""})
	testutil.ErrorIs(t, err, ops.ErrInvalidSettings)
	testutil.ErrorIs(t, err, settings.ErrFileLayout)
	testutil.ErrorIs(t, err, values.ErrUnsupportedLayout)

	refused := settings.FieldErrors(err)
	testutil.Equal(t, "refused", len(refused), 1)
	testutil.Equal(t, "key", refused[0].Path, settings.PathConfigExtra)
	testutil.Equal(t, "file", testutil.ReadFile(t, site.File()), anchored)
}
