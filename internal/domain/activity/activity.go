// Package activity reads who changed what in a fleet from its Git history:
// which environments and sites each commit touched, derived from the paths
// it changed, and which commits a filter and a person's access keep. The CLI
// and the server share it, so `wpfleet activity` and the server's activity
// page say the same thing about the same commit. The package is pure.
package activity

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
)

// Touch is one part of the fleet a commit changed: a site's own file (Env
// and Site), an environment's shared values (Env alone; they reach every
// site there), or anything else of the fleet, such as wpfleet.yaml or the
// brand's files (neither).
type Touch struct {
	// Env is the environment, empty for a change outside every
	// environment's values.
	Env string `json:"env,omitempty"`
	// Site is the site, empty for the environment's shared values or a
	// change outside them.
	Site string `json:"site,omitempty"`
}

// Shared says the touch is an environment's shared values.
func (t Touch) Shared() bool {
	return t.Env != "" && t.Site == ""
}

// Fleet says the touch is outside every environment's values.
func (t Touch) Fleet() bool {
	return t.Env == ""
}

// Commit is one commit of the fleet with what it touched.
type Commit struct {
	// SHA is the commit's full hash.
	SHA string `json:"sha"`
	// Author and Email name the commit's author: for a change made in the
	// server, the person who made it.
	Author string `json:"author"`
	Email  string `json:"email"`
	// When is the author's time.
	When time.Time `json:"time"`
	// Subject is the first line of the message, empty when Withheld.
	Subject string `json:"subject"`
	// Touches are what the commit changed, in the order Layout.Touches
	// gives them.
	Touches []Touch `json:"touches"`
	// Withheld says the commit also changed parts of the fleet the person
	// may not see, so its subject, which may name them, is not shown.
	Withheld bool `json:"withheld,omitempty"`
}

// Layout maps the values directory of each environment, relative to the
// fleet's root in slash form, to the environment's name.
type Layout map[string]string

// LayoutOf is the layout of f. An environment whose values directory is
// outside the fleet's root is left out, since no path of the fleet's
// repository can be one of its files.
func LayoutOf(f fleet.Fleet) Layout {
	l := make(Layout, len(f.Environments))

	for _, e := range f.Environments {
		rel, err := filepath.Rel(f.Root, e.ValuesDir)
		if err != nil {
			continue
		}

		rel = filepath.ToSlash(rel)
		if rel == ".." || strings.HasPrefix(rel, "../") {
			continue
		}

		l[rel] = e.Name
	}

	return l
}

// Touches turns the paths a commit changed, relative to the fleet's root in
// slash form, into what it touched: a site for a site's own file
// (<values dir>/<site>.yaml, the site a DNS label), the environment for
// its _shared.yaml, and one fleet touch for every other path. Each touch
// appears once, sites and environments in the order of their first path,
// the fleet touch last.
func (l Layout) Touches(paths []string) []Touch {
	var (
		touches []Touch
		other   bool
	)

	for _, p := range paths {
		t, ok := l.touch(p)
		if !ok {
			other = true

			continue
		}

		if !slices.Contains(touches, t) {
			touches = append(touches, t)
		}
	}

	if other {
		touches = append(touches, Touch{Env: "", Site: ""})
	}

	return touches
}

// touch is what one path touched, false when it is not a values file of an
// environment.
func (l Layout) touch(p string) (Touch, bool) {
	dir, file := path.Split(p)

	env, ok := l[strings.TrimSuffix(dir, "/")]
	if !ok {
		return Touch{Env: "", Site: ""}, false
	}

	if file == fleet.SharedValuesFile {
		return Touch{Env: env, Site: ""}, true
	}

	site, ok := strings.CutSuffix(file, ".yaml")
	if !ok || fleet.ValidateSiteName(site) != nil {
		return Touch{Env: "", Site: ""}, false
	}

	return Touch{Env: env, Site: site}, true
}

// Filter keeps the commits of one environment, one site, or both; the zero
// value keeps every commit.
type Filter struct {
	// Env keeps what touched this environment, when set.
	Env string
	// Site keeps what touched this site, or the shared values of its
	// environment, which reach it, when set.
	Site string
}

// Keep returns c with only the touches the filter keeps and visible allows,
// and false when none is left: the commit then says nothing the person may
// see, or nothing about what they asked for. A kept commit that also
// touched what visible does not allow is Withheld, its subject emptied,
// since a hand-written subject can name a site the person may not see. A
// nil visible allows every touch.
func (f Filter) Keep(c Commit, visible func(Touch) bool) (Commit, bool) {
	kept := make([]Touch, 0, len(c.Touches))
	withheld := false

	for _, t := range c.Touches {
		if visible != nil && !visible(t) {
			withheld = true

			continue
		}

		if f.keeps(t) {
			kept = append(kept, t)
		}
	}

	if len(kept) == 0 {
		return Commit{
			SHA: "", Author: "", Email: "", When: time.Time{}, Subject: "", Touches: nil, Withheld: false,
		}, false
	}

	c.Touches = kept

	if withheld {
		c.Subject, c.Withheld = "", true
	}

	return c, true
}

// keeps reports whether the filter keeps a touch. A site filter keeps the
// site's own file and the shared values of any environment (of Env, when
// that is set too); a fleet touch is kept only without a filter.
func (f Filter) keeps(t Touch) bool {
	if f.Env != "" && t.Env != f.Env {
		return false
	}

	if f.Site != "" {
		return t.Site == f.Site || t.Shared()
	}

	return true
}
