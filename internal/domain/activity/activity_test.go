package activity_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// The names the tests use.
const (
	development = "development"
	staging     = "staging"
	blog        = "blog"
	shop        = "shop"
	blogDevFile = "environments/development/blog.yaml"
)

// at is a touch of site in env; an empty site is env's shared values, and
// both empty the fleet.
func at(env, site string) activity.Touch {
	return activity.Touch{Env: env, Site: site}
}

// environment is an environment with only the fields a layout reads.
func environment(name, dir string) fleet.Environment {
	return fleet.Environment{Name: name, Namespace: "", Kubeconfig: "", Context: "", ValuesDir: dir, PromoteFrom: ""}
}

// sampleFleet has one environment in the default layout, one in another
// directory, and one whose values live outside the fleet.
func sampleFleet() fleet.Fleet {
	root := filepath.FromSlash("/srv/fleet")

	return fleet.Fleet{
		Root:     root,
		Registry: "",
		Environments: []fleet.Environment{
			environment(development, filepath.Join(root, "environments", development)),
			environment(staging, filepath.Join(root, "values", "stage")),
			environment("elsewhere", filepath.FromSlash("/srv/other/values")),
		},
	}
}

func TestLayoutOf(t *testing.T) {
	t.Parallel()

	testutil.DeepEqual(t, "layout", activity.LayoutOf(sampleFleet()), activity.Layout{
		"environments/development": development,
		"values/stage":             staging,
	})
}

func TestTouches(t *testing.T) {
	t.Parallel()

	l := activity.LayoutOf(sampleFleet())

	for _, tc := range []struct {
		name  string
		paths []string
		want  []activity.Touch
	}{
		{"site", []string{blogDevFile}, []activity.Touch{at(development, blog)}},
		{"other layout", []string{"values/stage/shop.yaml"}, []activity.Touch{at(staging, shop)}},
		{"shared", []string{"values/stage/_shared.yaml"}, []activity.Touch{at(staging, "")}},
		{"fleet", []string{"wpfleet.yaml", "brand/logo.svg"}, []activity.Touch{at("", "")}},
		{
			"each once, fleet last",
			[]string{
				"README.md", blogDevFile, "values/stage/blog.yaml",
				blogDevFile,
			},
			[]activity.Touch{at(development, blog), at(staging, blog), at("", "")},
		},
		{
			"not a site",
			[]string{"environments/development/Blog.yaml", "environments/development/notes.txt"},
			[]activity.Touch{at("", "")},
		},
		{"nested", []string{"environments/development/old/blog.yaml"}, []activity.Touch{at("", "")}},
		{"nothing", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testutil.DeepEqual(t, "touches", l.Touches(tc.paths), tc.want)
		})
	}
}

func TestFilterKeep(t *testing.T) {
	t.Parallel()

	const many = "Many things"

	blogDev, shopDev, blogStaging := at(development, blog), at(development, shop), at(staging, blog)
	sharedStaging, whole := at(staging, ""), at("", "")
	c := activity.Commit{
		SHA: "c1", Author: "Sara", Email: "sara@example.com", When: time.Time{}, Subject: many,
		Touches: []activity.Touch{blogDev, shopDev, blogStaging, sharedStaging, whole}, Withheld: false,
	}

	notShop := func(t activity.Touch) bool { return t.Site != shop }
	none := func(activity.Touch) bool { return false }

	for _, tc := range []struct {
		name    string
		filter  activity.Filter
		visible func(activity.Touch) bool
		want    []activity.Touch
		subject string
	}{
		{"everything", activity.Filter{Env: "", Site: ""}, nil, c.Touches, many},
		{
			"hidden site withholds the subject", activity.Filter{Env: "", Site: ""}, notShop,
			[]activity.Touch{blogDev, blogStaging, sharedStaging, whole}, "",
		},
		{
			"hidden site outside the filter withholds it too", activity.Filter{Env: staging, Site: ""}, notShop,
			[]activity.Touch{blogStaging, sharedStaging}, "",
		},
		{"env", activity.Filter{Env: staging, Site: ""}, nil, []activity.Touch{blogStaging, sharedStaging}, many},
		{
			"site keeps the shared values", activity.Filter{Env: "", Site: blog}, nil,
			[]activity.Touch{blogDev, blogStaging, sharedStaging}, many,
		},
		{"env and site", activity.Filter{Env: development, Site: blog}, nil, []activity.Touch{blogDev}, many},
		{"other site", activity.Filter{Env: development, Site: "news"}, nil, nil, ""},
		{"nothing visible", activity.Filter{Env: "", Site: ""}, none, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := tc.filter.Keep(c, tc.visible)
			testutil.Equal(t, "kept", ok, tc.want != nil)

			if ok {
				testutil.DeepEqual(t, "touches", got.Touches, tc.want)
				testutil.Equal(t, "sha", got.SHA, "c1")
				testutil.Equal(t, "subject", got.Subject, tc.subject)
				testutil.Equal(t, "withheld", got.Withheld, tc.subject == "")
			}
		})
	}

	testutil.Equal(t, "the original keeps its touches", len(c.Touches), 5)
}

func TestTouchKinds(t *testing.T) {
	t.Parallel()

	testutil.True(t, "shared", at(staging, "").Shared())
	testutil.True(t, "a site is not shared", !at(staging, blog).Shared())
	testutil.True(t, "fleet", at("", "").Fleet())
	testutil.True(t, "a site is not the fleet", !at(staging, blog).Fleet())
}
