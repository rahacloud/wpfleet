package web

import (
	"context"

	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Interface check.
var _ CodeReader = FleetOps{Dir: nil, Getenv: nil, Authors: nil, Revisions: nil, Commits: nil, Code: nil}

// CodeSettings reads the fleet's code section; off without one, and
// without the token.
func (o FleetOps) CodeSettings() (CodeSettings, error) {
	var none CodeSettings

	f, err := o.load()
	if err != nil {
		return none, err
	}

	c := f.Config.Code

	_, err = o.codeHosts().For(c)
	if err != nil {
		return none, err
	}

	return CodeSettings{Deploy: c.Deploy, Interval: c.Interval, TagLength: c.TagLength, Registry: f.Config.Registry}, nil
}

// SiteCode reads a site's code project and its newest pipelines.
func (o FleetOps) SiteCode(ctx context.Context, site string) (ops.SiteCode, error) {
	f, host, err := o.codeHost()
	if err != nil {
		return ops.SiteCode{}, err
	}

	return ops.ReadSiteCode(ctx, f, site, host)
}

// LatestBuild reads the newest successful pipeline of a site's code.
func (o FleetOps) LatestBuild(ctx context.Context, site string) (*code.Pipeline, error) {
	f, host, err := o.codeHost()
	if err != nil {
		return nil, err
	}

	_, build, err := ops.LatestBuild(ctx, f, site, host)

	return build, err
}

// CodeSite reads a site's release status and its file's image.
func (o FleetOps) CodeSite(env, site string) (code.Site, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return code.Site{}, err
	}

	return ops.CodeSite(e, s, nil)
}

// SetImage writes an image into a site's file in the fleet at dir.
func (o FleetOps) SetImage(dir, env, site, repository, tag string) ([]string, error) {
	f, err := ops.LoadFleet(dir)
	if err != nil {
		return nil, err
	}

	edit, err := ops.PlanSiteImage(f, env, site, repository, tag)
	if err != nil || !edit.Changed() {
		return nil, err
	}

	err = edit.Write()
	if err != nil {
		return nil, err
	}

	rel, err := relativeTo(dir, edit.Path)
	if err != nil {
		return nil, err
	}

	return []string{rel}, nil
}

// codeHost loads the fleet and the host of its code section.
//
//nolint:ireturn // the operations take the Git host as an interface
func (o FleetOps) codeHost() (*ops.Fleet, ops.CodeHost, error) {
	f, err := o.load()
	if err != nil {
		return nil, nil, err
	}

	host, err := o.codeHosts().For(f.Config.Code)
	if err != nil {
		return nil, nil, err
	}

	return f, host, nil
}

// codeHosts is Code, or one for this call that reads the token with Getenv.
func (o FleetOps) codeHosts() *ops.CodeHosts {
	if o.Code != nil {
		return o.Code
	}

	return &ops.CodeHosts{Getenv: o.Getenv, HTTP: nil}
}
