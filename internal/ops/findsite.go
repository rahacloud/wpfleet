package ops

import (
	"fmt"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
)

// FindSite returns the environment named env and its site named name,
// discovering the environment's sites from its values directory. Unlike
// Open it makes no kube client, so an operation on the fleet's files alone
// does not need a kubeconfig.
func (f *Fleet) FindSite(env, name string) (fleet.Environment, fleet.Site, error) {
	e, err := f.Fleet.Environment(env)
	if err != nil {
		return fleet.Environment{}, fleet.Site{}, err
	}

	sites, err := f.Sites(e)
	if err != nil {
		return fleet.Environment{}, fleet.Site{}, err
	}

	selected, err := fleet.Select(sites, []string{name})
	if err != nil {
		return fleet.Environment{}, fleet.Site{}, fmt.Errorf("environment %s: %w", env, err)
	}

	return e, selected[0], nil
}
