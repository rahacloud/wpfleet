package ops_test

import (
	"errors"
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

// settingsFleet writes a fleet with shop in production, whose shared file
// turns backups on, and returns the fleet and the site.
func settingsFleet(t *testing.T) (*ops.Fleet, fleet.Site) {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml", "environments:\n  - name: production\n    namespace: wp-production\n")
	testutil.WriteFile(t, dir, "environments/production/_shared.yaml", "backup:\n  enabled: true\n")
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
	testutil.Equal(t, "hash", s.Hash, ops.FileHash([]byte(shopFile)))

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

	p, err := ops.PlanSettings(f, site, map[string]string{
		settings.PathPHPMemoryLimit: "512M",
		settings.PathBackupEnabled:  "true", // already on through _shared.yaml: no change
		settings.PathBackupHour:     "4",
		settings.PathDomains:        "shop.example.com\nwww.shop.example.com",
	}, ops.SettingsOptions{Hash: ops.FileHash([]byte(shopFile))})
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
		"wordpress.configExtra":      settings.ErrUnknownKey,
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

	f, site := settingsFleet(t)

	_, err := ops.PlanSettings(f, site, map[string]string{settings.PathDebug: debugOn},
		ops.SettingsOptions{Hash: ops.FileHash([]byte("site: shop\n"))})
	testutil.ErrorIs(t, err, ops.ErrSettingsChanged)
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
