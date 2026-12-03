package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/values"
)

// ErrHostTaken is returned when a new site would serve a host that a site of
// the fleet already serves, in any environment: environments often share
// one cluster and one ingress controller, so the new site would take
// visitors from the other one.
var ErrHostTaken = errors.New("another site of the fleet already serves that address")

// HostTakenError names the host a new site would share and the site that
// serves it. It wraps ErrHostTaken.
type HostTakenError struct {
	// Host is the host both sites would serve.
	Host string
	// Site is the site that serves it now.
	Site string
	// Env is that site's environment.
	Env string
}

// Error names the host and the site that has it.
func (e *HostTakenError) Error() string {
	return fmt.Sprintf("%s is served by %s in %s: %s", e.Host, e.Site, e.Env, ErrHostTaken)
}

// Unwrap is ErrHostTaken.
func (e *HostTakenError) Unwrap() error {
	return ErrHostTaken
}

// CheckNewSiteHosts refuses a new site name in the environment env whose
// hosts a site of the fleet already serves, in any environment, with a
// *HostTakenError. The new site's hosts are domains, else the one host the
// environment's _shared.yaml and the chart derive from its name. A site,
// the new one included, whose values give no host is skipped with a
// warning, as the sites list does.
func CheckNewSiteHosts(f *Fleet, env, name string, domains []string) error {
	e, err := f.Fleet.Environment(env)
	if err != nil {
		return err
	}

	defaults, err := chartDefaults(f)
	if err != nil {
		return err
	}

	wanted, err := newSiteHosts(defaults, e, name, domains)
	if err != nil {
		return err
	}

	for _, other := range f.Fleet.Environments {
		err := checkEnvHosts(f, defaults, other, e.Name, name, wanted)
		if err != nil {
			return err
		}
	}

	return nil
}

// newSiteHosts are the hosts a new site would serve: its domains, else the
// host derived from its name over the environment's _shared.yaml and the
// chart's defaults; none when those give no host.
func newSiteHosts(defaults values.Tree, e fleet.Environment, name string, domains []string) ([]string, error) {
	if len(domains) > 0 {
		return domains, nil
	}

	var files []string

	shared := filepath.Join(e.ValuesDir, fleet.SharedValuesFile)

	_, err := os.Stat(shared)
	if err == nil {
		files = append(files, shared)
	}

	v, err := values.Load(files...)
	if err != nil {
		return nil, err
	}

	tree := values.Merge(values.Merge(defaults, v.Tree()), values.Tree{fleet.ValueSite: name})

	hosts, err := fleet.Hosts(values.New(tree))
	if err != nil {
		// Nothing to compare: the deploy fails on the same rule, as it does
		// for any site without a host.
		slog.Warn("no host", "site", name, "env", e.Name, "err", err)

		return nil, nil
	}

	return hosts, nil
}

// checkEnvHosts refuses wanted when a site of env other than the new site
// itself serves one of its hosts.
func checkEnvHosts(f *Fleet, defaults values.Tree, env fleet.Environment, newEnv, name string, wanted []string) error {
	sites, err := f.Sites(env)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // an environment with no site yet
	}

	if err != nil {
		return err
	}

	for _, site := range sites {
		if env.Name == newEnv && site.Name == name {
			continue
		}

		files, err := values.Load(site.ValuesFiles...)
		if err != nil {
			return err
		}

		hosts, err := fleet.Hosts(values.New(values.Merge(defaults, files.Tree())))
		if err != nil {
			slog.Warn("no host", "site", site.Name, "env", env.Name, "err", err)

			continue
		}

		if h, ok := shared(wanted, hosts); ok {
			return &HostTakenError{Host: h, Site: site.Name, Env: env.Name}
		}
	}

	return nil
}

// shared is the first of wanted that hosts has too.
func shared(wanted, hosts []string) (string, bool) {
	for _, h := range wanted {
		if slices.Contains(hosts, h) {
			return h, true
		}
	}

	return "", false
}
