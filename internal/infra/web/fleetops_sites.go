package web

import (
	"context"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// NewSite writes the site file of a new site in env of the fleet at dir,
// which is the clone that Repo.Commit hands its edit, and returns it
// relative to dir. The password and the salts come from crypto/rand and
// stay in the file.
func (o FleetOps) NewSite(_ context.Context, dir, env, site string, opts ops.NewSiteOptions) (string, error) {
	f, err := ops.LoadFleet(dir)
	if err != nil {
		return "", err
	}

	res, err := ops.NewSite(f, env, site, opts)
	if err != nil {
		return "", err
	}

	return relativeTo(dir, res.File)
}

// Uninstall removes the release of site in env from the cluster; false when
// there was none. The chart keeps the uploads claim.
func (o FleetOps) Uninstall(ctx context.Context, env, site string) (bool, error) {
	f, err := o.load()
	if err != nil {
		return false, err
	}

	e, err := f.Open(env)
	if err != nil {
		return false, err
	}

	// The site is named, not looked up: a removal that deleted the site
	// file and then failed can still uninstall what is left.
	named := fleet.Site{Name: site, Env: e.Env, ValuesFiles: nil}

	return ops.Uninstall(ctx, e, named, ops.UninstallOptions{Releases: nil})
}

// DeleteSite deletes the site file of site in env of the fleet at dir and
// returns it relative to dir.
func (o FleetOps) DeleteSite(_ context.Context, dir, env, site string) (string, error) {
	f, err := ops.LoadFleet(dir)
	if err != nil {
		return "", err
	}

	file, err := ops.DeleteSiteFile(f, env, site)
	if err != nil {
		return "", err
	}

	return relativeTo(dir, file)
}

// CheckNewSiteHosts refuses a new site in env whose addresses a site of the
// fleet in the server's clone already serves.
func (o FleetOps) CheckNewSiteHosts(_ context.Context, env, site string, domains []string) error {
	f, err := o.load()
	if err != nil {
		return err
	}

	return ops.CheckNewSiteHosts(f, env, site, domains)
}
