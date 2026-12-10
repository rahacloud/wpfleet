package ops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"

	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/config"
	"github.com/rahacloud/wpfleet/internal/infra/gitlab"
	"github.com/rahacloud/wpfleet/internal/infra/helm"
	"github.com/rahacloud/wpfleet/internal/infra/values"
)

// The image keys of a site file.
const (
	valueImageRepository = "image.repository"
	valueImageTag        = "image.tag"
)

// Errors of the code operations.
var (
	// ErrNoCode is returned when the fleet's wpfleet.yaml has no code
	// section.
	ErrNoCode = errors.New("the fleet's wpfleet.yaml has no code section")
	// ErrNoCodeToken is returned when the code section is there but the
	// token is not.
	ErrNoCodeToken = errors.New(config.EnvGitLabToken + " is not set")
	// ErrNoDefaultBranch is returned for a code project with no commit yet.
	ErrNoDefaultBranch = errors.New("the code project has no default branch yet")
)

// CodeHost reads the sites' code projects and their pipelines;
// *gitlab.Client implements it and tests fake it.
type CodeHost interface {
	// Project reads the project at a path such as web/sites/blog.
	Project(ctx context.Context, path string) (code.Project, error)
	// LatestPipeline reads the newest pipeline of ref with status, of any
	// status when it is empty; gitlab.ErrNoPipeline when there is none.
	LatestPipeline(ctx context.Context, projectID int64, ref, status string) (code.Pipeline, error)
}

// CodeHosts makes the CodeHost of a fleet's code section, with the token
// from WPFLEET_GITLAB_TOKEN, and keeps it while the section names the same
// instance, so its cache of projects lasts from one look to the next. The
// zero value reads os.Getenv.
type CodeHosts struct {
	// Getenv reads the token; nil uses os.Getenv.
	Getenv func(string) string
	// HTTP is the client the requests go through; nil uses one with a
	// timeout.
	HTTP *http.Client

	mu    sync.Mutex
	url   string
	token string
	host  *gitlab.Client
}

// For returns the CodeHost of the section c: ErrNoCode when the fleet names
// none, ErrNoCodeToken without the token.
//
//nolint:ireturn // callers take the interface so tests can fake the Git host
func (h *CodeHosts) For(c config.Code) (CodeHost, error) {
	if !c.Enabled() {
		return nil, ErrNoCode
	}

	getenv := h.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}

	token := getenv(config.EnvGitLabToken)
	if token == "" {
		return nil, ErrNoCodeToken
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.host != nil && h.url == c.GitLab.URL && h.token == token {
		return h.host, nil
	}

	host, err := gitlab.New(c.GitLab.URL, token, h.HTTP)
	if err != nil {
		return nil, err
	}

	h.url, h.token, h.host = c.GitLab.URL, token, host

	return host, nil
}

// SiteCode is where a site's code lives and its newest pipelines.
type SiteCode struct {
	// Site is the site's name.
	Site string `json:"site"`
	// Project is the code project's path, <group>/<site>.
	Project string `json:"project"`
	// URL is the project's page.
	URL string `json:"url"`
	// DefaultBranch is the branch whose builds count.
	DefaultBranch string `json:"defaultBranch"`
	// Last is the newest pipeline of the default branch, whatever its
	// status; nil when there is none.
	Last *code.Pipeline `json:"last"`
	// Build is the newest successful pipeline of the default branch; nil
	// when there is none.
	Build *code.Pipeline `json:"build"`
	// Image is the image Build pushed, <registry>/<site>:<tag>; empty
	// without a build.
	Image string `json:"image,omitempty"`
	// Deploy is the environment that receives every new build by itself;
	// empty when none does.
	Deploy string `json:"deploy,omitempty"`
}

// ReadSiteCode reads where a site's code lives and its newest pipelines:
// the newest of any status and the newest successful one, both of the
// project's default branch.
func ReadSiteCode(ctx context.Context, f *Fleet, site string, host CodeHost) (SiteCode, error) {
	c := f.Config.Code
	sc := SiteCode{
		Site: site, Project: code.ProjectPath(c.GitLab.Group, site), URL: "", DefaultBranch: "",
		Last: nil, Build: nil, Image: "", Deploy: c.Deploy,
	}

	project, build, err := LatestBuild(ctx, f, site, host)
	if err != nil {
		return sc, err
	}

	sc.URL, sc.DefaultBranch, sc.Build = project.WebURL, project.DefaultBranch, build

	if build != nil {
		tag, err := code.Tag(build.SHA, c.TagLength)
		if err == nil {
			sc.Image = fleet.ImageRef{Repository: code.Repository(f.Config.Registry, site), Tag: tag, Digest: ""}.String()
		}
	}

	last, err := host.LatestPipeline(ctx, project.ID, project.DefaultBranch, "")

	switch {
	case errors.Is(err, gitlab.ErrNoPipeline):
	case err != nil:
		return sc, err
	default:
		sc.Last = &last
	}

	return sc, nil
}

// LatestBuild reads a site's code project and the newest successful
// pipeline of its default branch, nil when there is none.
func LatestBuild(ctx context.Context, f *Fleet, site string, host CodeHost) (code.Project, *code.Pipeline, error) {
	path := code.ProjectPath(f.Config.Code.GitLab.Group, site)

	project, err := host.Project(ctx, path)
	if err != nil {
		return code.Project{}, nil, err
	}

	if project.DefaultBranch == "" {
		return project, nil, fmt.Errorf("project %s: %w", path, ErrNoDefaultBranch)
	}

	build, err := host.LatestPipeline(ctx, project.ID, project.DefaultBranch, code.StatusSuccess)

	switch {
	case errors.Is(err, gitlab.ErrNoPipeline):
		return project, nil, nil
	case err != nil:
		return project, nil, err
	default:
		return project, &build, nil
	}
}

// CodeSite reads a site as the auto-deploy decides on it: the status of its
// release, empty when it has none, and the image its own file names.
func CodeSite(env *Env, site fleet.Site, releases ReleaseStatus) (code.Site, error) {
	v, err := values.Load(site.File())
	if err != nil {
		return code.Site{}, err
	}

	s := code.Site{
		Name: site.Name, Release: "", Repository: v.String(valueImageRepository), Tag: v.String(valueImageTag),
	}

	releases, err = statusOf(env, releases)
	if err != nil {
		return s, err
	}

	rel, err := releases.Status(site.Name, env.Env.Namespace)

	switch {
	case errors.Is(err, helm.ErrReleaseNotFound):
		return s, nil
	case err != nil:
		return s, err
	default:
		s.Release = rel.Status

		return s, nil
	}
}

// PlanSiteImage plans the edit of a site's own file that sets its image to
// repository and tag, keeping the file's comments and order, as promote
// does. It writes nothing; ImageEdit.Write does, and refuses a file that
// changed since.
func PlanSiteImage(f *Fleet, env, site, repository, tag string) (values.ImageEdit, error) {
	_, s, err := f.FindSite(env, site)
	if err != nil {
		return values.ImageEdit{}, err
	}

	return values.PlanImage(s.File(), repository, tag)
}
