package ui

import (
	"net/url"

	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// NewSitePath is the path of the page that adds a site to env.
func NewSitePath(env string) string {
	return "/envs/" + url.PathEscape(env) + "/new"
}

// NewSiteView is the page that adds a site to an environment: its name and
// its addresses. When the form comes back with an error, what was typed is
// kept and the error stands under the field it is about.
type NewSiteView struct {
	// Env names the environment, for the path, and EnvLabel names it to
	// people, in the page's language.
	Env, EnvLabel string
	// CSRF is the session's token for the form.
	CSRF string
	// Name is the name typed before; empty on the first visit.
	Name string
	// Domains are the addresses typed before, one per line.
	Domains string
	// Tag is the image tag typed before; empty runs the image the
	// environment names.
	Tag string
	// NameError, DomainsError and TagError say what is wrong with each
	// field, in the person's words; empty when it is fine.
	NameError, DomainsError, TagError string
}

// RemoveView is the page that removes a site from an environment: what
// goes and what stays, and the site's name to type before it starts.
type RemoveView struct {
	// Env and Site name the site.
	Env, Site string
	// EnvLabel names the environment to people, in the page's language.
	EnvLabel string
	// CSRF is the session's token for the form.
	CSRF string
	// Typed is the name typed before.
	Typed string
	// Error says why the form came back; empty on the first visit.
	Error string
}

// backText is the text of a task's link back: home after a removal, whose
// site page is gone, else the site.
func backText(l i18n.Lang, back string) string {
	if back == "/" {
		return l.T(i18n.GoHome)
	}

	return l.T(i18n.Back)
}
