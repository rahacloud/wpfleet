package access_test

import (
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/testutil"
)


// news is a site the rules do not name.
const news = "news"

// sitesPolicy grants adding and removing sites: creators may add any site
// to development and staging, the blog team only a site named blog, and
// removers may remove blog from staging.
func sitesPolicy() access.Policy {
	return access.Policy{Rules: []access.Rule{
		rule("creators", list(dev, staging), list("*"), access.Create),
		rule("blog-team", list(staging), list(blog), access.Create),
		rule("removers", list(staging), list(blog), access.Remove),
	}}
}

func TestCreateAndRemove(t *testing.T) {
	t.Parallel()

	policy := sitesPolicy()

	tests := []struct {
		name   string
		groups []string
		env    string
		site   string
		perm   access.Permission
		want   bool
	}{
		{"create allows create", list("creators"), dev, news, access.Create, true},
		{"create includes view", list("creators"), staging, shop, access.View, true},
		{"create does not allow remove", list("creators"), staging, blog, access.Remove, false},
		{"create does not allow deploy", list("creators"), staging, blog, access.Deploy, false},
		{"create stays in its environments", list("creators"), prod, news, access.Create, false},
		{"create of a named site", list("blog-team"), staging, blog, access.Create, true},
		{"create of another name", list("blog-team"), staging, news, access.Create, false},
		{"remove allows remove", list("removers"), staging, blog, access.Remove, true},
		{"remove includes view", list("removers"), staging, blog, access.View, true},
		{"remove does not allow create", list("removers"), staging, blog, access.Create, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			testutil.Equal(t, "Allows", policy.Allows(tt.groups, tt.env, tt.site, tt.perm), tt.want)
		})
	}
}

func TestAllowsSomeSite(t *testing.T) {
	t.Parallel()

	policy := sitesPolicy()

	tests := []struct {
		name   string
		groups []string
		env    string
		perm   access.Permission
		want   bool
	}{
		{"any site", list("creators"), dev, access.Create, true},
		{"one named site", list("blog-team"), staging, access.Create, true},
		{"another environment", list("blog-team"), dev, access.Create, false},
		{"another permission", list("removers"), staging, access.Create, false},
		{"view through any permission", list("removers"), staging, access.View, true},
		{"a person in no group", nil, staging, access.Create, false},
		{"empty environment", list("creators"), "", access.Create, false},
		{"a permission nobody knows", list("creators"), dev, "admin", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			testutil.Equal(t, "AllowsSomeSite", policy.AllowsSomeSite(tt.groups, tt.env, tt.perm), tt.want)
		})
	}
}
