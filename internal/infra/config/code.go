package config

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/code"
)

// EnvGitLabToken holds the token wpfleet reads the sites' code projects
// with: a GitLab token with the read_api scope. It is never a configuration
// key, so no file can set it.
//
//nolint:gosec // G101: the name of a variable, not a credential
const EnvGitLabToken = "WPFLEET_GITLAB_TOKEN"

// DefaultCodeInterval is how often the server looks for new builds by
// default.
const DefaultCodeInterval = time.Minute

// Code says where each site's code lives and which environment receives its
// builds by itself. It is off while gitlab.url is empty.
type Code struct {
	// GitLab is the Git host with a project per site.
	GitLab GitLab `json:"gitlab" koanf:"gitlab"`
	// Deploy is the environment every new successful build of a site's
	// default branch is deployed to by wpfleet serve; empty deploys none.
	// It is never the live environment.
	Deploy string `json:"deploy" koanf:"deploy"`
	// Interval is how often wpfleet serve looks for new builds.
	Interval time.Duration `json:"interval" koanf:"interval"`
	// TagLength is how many hex digits of a build's commit its image tag
	// has: GitLab's CI_COMMIT_SHORT_SHA has 8.
	TagLength int `json:"tagLength" koanf:"tagLength"`
}

// GitLab is a GitLab instance that holds a project per site. Its token
// comes from EnvGitLabToken.
type GitLab struct {
	// URL is the instance's address, e.g. https://git.example.com.
	URL string `json:"url" koanf:"url"`
	// Group is the group whose project <group>/<site> holds each site's
	// code, e.g. web/sites.
	Group string `json:"group" koanf:"group"`
}

// DefaultCode is the code section before the file applies: off.
func DefaultCode() Code {
	return Code{
		GitLab: GitLab{URL: "", Group: ""}, Deploy: "", Interval: DefaultCodeInterval, TagLength: code.DefaultTagLength,
	}
}

// Enabled says whether the fleet names where its sites' code lives.
func (c Code) Enabled() bool {
	return c.GitLab.URL != ""
}

// validate checks the code section against the fleet: an absolute GitLab
// URL and a group, a registry for the builds' images, an environment to
// deploy to that the fleet has and that is not live, a positive interval
// and a tag length a commit has. A section that sets nothing is off and
// fine; one that sets only some keys is a mistake.
func (c Code) validate(registry string, envs []Environment) []error {
	if !c.Enabled() && c.GitLab.Group == "" && c.Deploy == "" {
		return nil
	}

	var errs []error

	err := checkGitLabURL(c.GitLab.URL)
	if err != nil {
		errs = append(errs, err)
	}

	err = checkGroup(c.GitLab.Group)
	if err != nil {
		errs = append(errs, err)
	}

	if registry == "" {
		errs = append(errs, fmt.Errorf("%w: code needs a registry: a site's builds are <registry>/<site>:<tag>",
			ErrInvalid))
	}

	if c.Deploy != "" {
		errs = append(errs, checkDeployEnv(c.Deploy, envs)...)
	}

	return append(errs, c.checkLimits()...)
}

// checkGroup refuses a group that is not a path of names, such as
// web/sites.
func checkGroup(group string) error {
	g := strings.Trim(group, "/")
	if g == "" || strings.Contains(g, "//") || strings.ContainsAny(g, " \t\n?#%") {
		return fmt.Errorf("%w: code.gitlab.group must be a group path like web/sites, not %q", ErrInvalid, group)
	}

	return nil
}

// checkLimits refuses an interval that is not positive and a tag length no
// commit has.
func (c Code) checkLimits() []error {
	var errs []error

	if c.Interval <= 0 {
		errs = append(errs, fmt.Errorf("%w: code.interval must be positive", ErrInvalid))
	}

	if c.TagLength < 1 || c.TagLength > code.MaxTagLength {
		errs = append(errs, fmt.Errorf("%w: code.tagLength must be from 1 to %d, not %d",
			ErrInvalid, code.MaxTagLength, c.TagLength))
	}

	return errs
}

// checkGitLabURL refuses a GitLab address that is not an absolute http or
// https URL of a host, or that carries a user, a query or a fragment.
func checkGitLabURL(raw string) error {
	err := checkURL("code.gitlab.url", raw)
	if err != nil {
		return err
	}

	u, _ := url.Parse(raw) // checkURL parsed it

	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%w: code.gitlab.url must be the instance's address without a user, query or fragment",
			ErrInvalid)
	}

	return nil
}

// checkDeployEnv refuses an environment to deploy builds to that the fleet
// does not have, or that is the live one: visitors see a build only after a
// person publishes it.
func checkDeployEnv(name string, envs []Environment) []error {
	for _, e := range envs {
		if e.Name != name {
			continue
		}

		if e.Live {
			return []error{fmt.Errorf("%w: code.deploy names %q, the live environment; builds are deployed "+
				"only to an environment visitors do not see", ErrInvalid, name)}
		}

		return nil
	}

	return []error{fmt.Errorf("%w: code.deploy names unknown environment %q", ErrInvalid, name)}
}
