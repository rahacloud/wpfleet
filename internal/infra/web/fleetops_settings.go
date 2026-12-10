package web

import (
	"errors"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Interface check.
var _ SettingsEditor = FleetOps{Dir: nil, Getenv: nil, Authors: nil, Revisions: nil, Commits: nil, Code: nil}

// ReadSettings reads a site's settings and the hash of its values.
func (o FleetOps) ReadSettings(env, site string) (ops.SiteSettings, error) {
	f, s, err := fleetSite(o.Dir(), env, site)
	if err != nil {
		return ops.SiteSettings{}, err
	}

	return ops.ReadSettings(f, s)
}

// PlanSettings says what saving input changes, refusing a site whose values
// no longer have hash.
func (o FleetOps) PlanSettings(env, site string, input map[string]string, hash string) (ops.SettingsPlan, error) {
	f, s, err := fleetSite(o.Dir(), env, site)
	if err != nil {
		return ops.SettingsPlan{}, err
	}

	return ops.PlanSettings(f, s, input, ops.SettingsOptions{Hash: hash})
}

// ApplySettings saves input in the fleet at dir, which is the clone that
// Repo.Commit hands its edit, and returns the plan it applied and the
// changed file relative to dir. Values whose hash is no longer hash but
// already hold every value of input are a plan without changes and no
// files, so the branch is deployed as it is.
func (o FleetOps) ApplySettings(
	dir, env, site string, input map[string]string, hash string,
) (ops.SettingsPlan, []string, error) {
	f, s, err := fleetSite(dir, env, site)
	if err != nil {
		return ops.SettingsPlan{}, nil, err
	}

	p, err := ops.PlanSettings(f, s, input, ops.SettingsOptions{Hash: hash})
	if errors.Is(err, ops.ErrSettingsChanged) {
		// A push the remote took but answered with an error is retried on
		// a clone that already holds the commit, whose hash differs: when
		// the branch already has every value input asks for, there is
		// nothing to commit, not a conflict.
		held, again := ops.PlanSettings(f, s, input, ops.SettingsOptions{Hash: ""})
		if again == nil && !held.Changed() {
			return held, nil, nil
		}
	}

	if err != nil || !p.Changed() {
		return p, nil, err
	}

	err = ops.ApplySettings(p)
	if err != nil {
		return ops.SettingsPlan{}, nil, err
	}

	rel, err := relativeTo(dir, p.File)
	if err != nil {
		return ops.SettingsPlan{}, nil, err
	}

	return p, []string{rel}, nil
}

// fleetSite loads the fleet at dir and finds site in env, without opening
// the environment's cluster.
func fleetSite(dir, env, site string) (*ops.Fleet, fleet.Site, error) {
	f, err := ops.LoadFleet(dir)
	if err != nil {
		return nil, fleet.Site{}, err
	}

	s, err := ops.SettingsSite(f, env, site)
	if err != nil {
		return nil, fleet.Site{}, err
	}

	return f, s, nil
}
