package code

// The Helm statuses the decision reads.
const (
	// ReleaseDeployed is a release whose last revision was deployed.
	ReleaseDeployed = "deployed"
	// ReleaseFailed is a release whose last revision failed.
	ReleaseFailed = "failed"
)

// Verdict is what the auto-deploy does with a site at one look.
type Verdict int

// The verdicts.
const (
	// Wait leaves the site alone for the Reason the decision gives.
	Wait Verdict = iota
	// Current is a site whose file already names the newest build.
	Current
	// Deploy writes the newest build into the site's file and deploys it.
	Deploy
)

// Reason says why the auto-deploy waits.
type Reason string

// The reasons to wait.
const (
	// NoReason is the reason of a verdict other than Wait.
	NoReason Reason = ""
	// NotInstalled is a site with no release in the environment: it was
	// never deployed, and a first deploy is a person's.
	NotInstalled Reason = "not-installed"
	// ReleaseNotDeployed is a site whose release is failed or pending, which
	// a person is likely fixing or another deploy is changing.
	ReleaseNotDeployed Reason = "release-not-deployed"
	// NoBuild is a project with no successful pipeline on its default
	// branch.
	NoBuild Reason = "no-build"
	// BadCommit is a pipeline whose commit gives no tag.
	BadCommit Reason = "bad-commit"
	// OtherImage is a site file that names an image other than the site's
	// own repository in the registry, which builds do not push to.
	OtherImage Reason = "other-image"
	// Tried is a build the auto-deploy already tried and that failed, which
	// it does not try again; the next build does.
	Tried Reason = "tried"
)

// Site is a site as the decision sees it.
type Site struct {
	// Name is the site's name.
	Name string
	// Release is the Helm status of its release; empty when it has none.
	Release string
	// Repository and Tag are image.repository and image.tag in the site's
	// own file; empty when the file does not set them.
	Repository, Tag string
}

// Input is what one decision is made on.
type Input struct {
	// Site is the site in the environment that receives builds.
	Site Site
	// Registry is the fleet's registry; a build of the site is
	// <Registry>/<site>.
	Registry string
	// Build is the newest successful pipeline of the default branch; nil
	// when there is none.
	Build *Pipeline
	// TagLength is how many digits of the commit the tag has.
	TagLength int
	// Tried is the tag of the last build the auto-deploy tried on the site
	// and that failed; empty when none did.
	Tried string
}

// Decision is what the auto-deploy does with a site.
type Decision struct {
	// Verdict is what it does.
	Verdict Verdict
	// Reason says why it waits.
	Reason Reason
	// Repository and Tag are the image of the newest build, when there is
	// one with a tag.
	Repository, Tag string
}

// ReleaseReason says why a site with a release in the given Helm status
// must wait, or NoReason when it may get a build. A failed release may when
// the failure was the auto-deploy's own (autoFailed): otherwise a build that
// failed to deploy would stop every later one until a person deployed.
func ReleaseReason(status string, autoFailed bool) Reason {
	switch {
	case status == "":
		return NotInstalled
	case status == ReleaseDeployed:
		return NoReason
	case status == ReleaseFailed && autoFailed:
		return NoReason
	default:
		return ReleaseNotDeployed
	}
}

// Repository is the image repository a site's builds push to.
func Repository(registry, site string) string {
	return registry + "/" + site
}

// Decide says what the auto-deploy does with a site: wait while it has no
// release or one that is not deployed, while there is no build, or when its
// file names another image; nothing when the file already names the newest
// build; otherwise deploy the build, unless it is the one that failed last.
// The newest build wins over a tag a person wrote into the file.
func Decide(in Input) Decision {
	wait := func(r Reason) Decision {
		return Decision{Verdict: Wait, Reason: r, Repository: "", Tag: ""}
	}

	if r := ReleaseReason(in.Site.Release, in.Tried != ""); r != NoReason {
		return wait(r)
	}

	if in.Build == nil {
		return wait(NoBuild)
	}

	tag, err := Tag(in.Build.SHA, in.TagLength)
	if err != nil {
		return wait(BadCommit)
	}

	repo := Repository(in.Registry, in.Site.Name)
	d := Decision{Verdict: Deploy, Reason: NoReason, Repository: repo, Tag: tag}

	switch {
	case in.Site.Repository != "" && in.Site.Repository != repo:
		d.Verdict, d.Reason = Wait, OtherImage
	case in.Site.Repository == repo && in.Site.Tag == tag:
		d.Verdict = Current
	case tag == in.Tried:
		d.Verdict, d.Reason = Wait, Tried
	}

	return d
}
