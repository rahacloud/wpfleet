package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/session"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// AutoDeploySubject is the subject of the actor of an automatic update in
// the audit log: the server itself, never a person.
const AutoDeploySubject = "wpfleet:auto-deploy"

// defaultBuildInterval is how often PollBuilds asks to be called while the
// fleet names no code section: often enough to notice one soon after a push
// adds it.
const defaultBuildInterval = time.Minute

// The back-off of a site whose builds or release could not be read: the
// interval doubled for each failure in a row, at most backoffSteps times and
// never longer than maxBuildBackoff, so a Git host that is down is not asked
// about every site every minute.
const (
	backoffSteps    = 5
	maxBuildBackoff = 30 * time.Minute
)

// autoDeploySession is the session an automatic update runs and is audited
// under: no person, no groups, so it can never pass an access rule, and no
// CSRF token.
func autoDeploySession() session.Session {
	return session.Session{
		Identity: access.Identity{Subject: AutoDeploySubject, Email: "", Name: "auto-deploy", Groups: nil},
		Expires:  time.Time{}, CSRF: "", Lang: "",
	}
}

// siteKey names a site in an environment.
type siteKey struct {
	env, site string
}

// buildState is what the server remembers of a site's builds between two
// looks: why it waits, how its last look failed, and its last automatic
// update. It is in memory, so a restart forgets it.
type buildState struct {
	// reason is why the site waits; code.NoReason when it does not.
	reason code.Reason
	// unchecked says the last look failed; failures counts them in a row,
	// and retryAt is when the site is looked at again.
	unchecked bool
	failures  int
	retryAt   time.Time
	// tried is the tag of the last automatic update when it failed, which
	// is not tried again.
	tried string
	// last is the last automatic update; nil when none ran.
	last *autoDeployResult
}

// autoDeployResult is how an automatic update ended.
type autoDeployResult struct {
	tag  string
	task string
	ok   bool
	at   time.Time
}

// buildWatch keeps the buildState of every site the server looked at.
type buildWatch struct {
	mu     sync.Mutex
	sites  map[siteKey]buildState
	warned bool
}

// newBuildWatch returns an empty watch.
func newBuildWatch() *buildWatch {
	return &buildWatch{mu: sync.Mutex{}, sites: map[siteKey]buildState{}, warned: false}
}

// get returns a copy of the state of key.
func (w *buildWatch) get(key siteKey) buildState {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.sites[key]
}

// update changes the state of key.
func (w *buildWatch) update(key siteKey, change func(*buildState)) {
	w.mu.Lock()
	defer w.mu.Unlock()

	st := w.sites[key]
	change(&st)
	w.sites[key] = st
}

// looked records a look that read everything, and why the site waits.
func (w *buildWatch) looked(key siteKey, reason code.Reason) {
	w.update(key, func(st *buildState) {
		st.reason, st.unchecked, st.failures, st.retryAt = reason, false, 0, time.Time{}
	})
}

// failed records a look that could not read the site's builds or release,
// and backs the site off.
func (w *buildWatch) failed(key siteKey, interval time.Duration, now time.Time) {
	w.update(key, func(st *buildState) {
		st.unchecked = true
		st.failures++
		st.retryAt = now.Add(min(interval<<min(st.failures, backoffSteps), maxBuildBackoff))
	})
}

// finished records how an automatic update ended: a failed tag is not tried
// again, a success forgets the last failure.
func (w *buildWatch) finished(key siteKey, r autoDeployResult) {
	w.update(key, func(st *buildState) {
		st.last = &r

		st.tried = ""
		if !r.ok {
			st.tried = r.tag
		}
	})
}

// warnOnce reports whether the missing token is to be logged now: once per
// run of the server.
func (w *buildWatch) warnOnce() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	first := !w.warned
	w.warned = true

	return first
}

// PollBuilds looks once for new builds of every site of the environment
// that gets them by itself, and updates each site whose file names another
// build, one site at a time; it returns how long to wait before the next
// look. The serve command calls it in a loop. It changes nothing when the
// server has no Code, the fleet names no code section or no environment to
// deploy to, or the token is missing. A site that cannot be read does not
// stop the others; it is backed off and looked at again later.
func (s *Server) PollBuilds(ctx context.Context) time.Duration {
	settings, ok := s.buildSettings(ctx)
	if !ok {
		return defaultBuildInterval
	}

	if settings.Deploy == "" {
		return settings.Interval
	}

	sites, err := s.deps.Ops.Sites(settings.Deploy)
	if err != nil {
		s.log.WarnContext(ctx, "listing the sites that get new builds", "env", settings.Deploy, "error", err)

		return settings.Interval
	}

	for _, site := range sites {
		if ctx.Err() != nil || s.base.Err() != nil {
			break
		}

		s.pollSite(ctx, settings, site)
	}

	return settings.Interval
}

// buildSettings reads the fleet's code section for a look; false when there
// is none to act on, which is logged when it is a mistake.
func (s *Server) buildSettings(ctx context.Context) (CodeSettings, bool) {
	if s.deps.Code == nil {
		return CodeSettings{}, false //nolint:exhaustruct_v5 // no settings
	}

	settings, err := s.deps.Code.CodeSettings()

	switch {
	case errors.Is(err, ops.ErrNoCode):
		return settings, false
	case errors.Is(err, ops.ErrNoCodeToken):
		if s.builds.warnOnce() {
			s.log.WarnContext(ctx, "the fleet names where its sites' code lives, but the token is missing; "+
				"the code section and the automatic updates are off", "error", err)
		}

		return settings, false
	case err != nil:
		s.log.WarnContext(ctx, "reading the fleet's code section", "error", err)

		return settings, false
	default:
		return settings, true
	}
}

// pollSite looks at one site of the environment that gets new builds and,
// when the decision says so, updates it and waits until the update ended or
// ctx ends. A site that an action holds is left for the next look.
func (s *Server) pollSite(ctx context.Context, settings CodeSettings, site string) {
	key := siteKey{env: settings.Deploy, site: site}
	st := s.builds.get(key)

	if s.now().Before(st.retryAt) {
		return
	}

	if _, busy := s.deps.Locks.Running(key.env, site); busy {
		return
	}

	current, err := s.deps.Code.CodeSite(key.env, site)
	if err != nil {
		s.lookFailed(ctx, key, settings.Interval, "reading the site's release", err)

		return
	}

	// The release is read first: a site that waits for it costs the Git
	// host nothing.
	if reason := code.ReleaseReason(current.Release, st.tried != ""); reason != code.NoReason {
		s.builds.looked(key, reason)

		return
	}

	build, err := s.deps.Code.LatestBuild(ctx, site)
	if err != nil {
		s.lookFailed(ctx, key, settings.Interval, "reading the site's builds", err)

		return
	}

	d := code.Decide(code.Input{
		Site: current, Registry: settings.Registry, Build: build, TagLength: settings.TagLength, Tried: st.tried,
	})
	s.builds.looked(key, d.Reason)

	if d.Verdict != code.Deploy {
		return
	}

	s.runAutoDeploy(ctx, key, d, *build, current.Tag)
}

// runAutoDeploy takes the site and runs its automatic update with the build as a
// task of the server, and waits until it ended or ctx ends; a site that a
// person's action took since the look is left for the next one.
func (s *Server) runAutoDeploy(ctx context.Context, key siteKey, d code.Decision, build code.Pipeline, from string) {
	release, err := s.deps.Locks.TryLock(key.env, key.site, string(ui.ActionAutoDeploy))
	if err != nil {
		return
	}

	s.log.InfoContext(ctx, "updating a site with a new build", "env", key.env, "site", key.site, "tag", d.Tag,
		"pipeline", build.WebURL)

	t := target{sess: autoDeploySession(), env: key.env, site: key.site, action: ui.ActionAutoDeploy}

	_, ended := s.launch(ctx, t.sess, true, key.env, key.site, t.action, release,
		func(ctx context.Context, tk *task) outcome {
			out := s.autoDeploy(ctx, tk, t, d, build, from)
			s.builds.finished(key, autoDeployResult{tag: d.Tag, task: tk.id, ok: out.err == nil, at: s.now()})

			return out
		})

	select {
	case <-ended:
	case <-ctx.Done():
	}
}

// lookFailed logs a look at a site that could not read what it needs, and
// backs the site off.
func (s *Server) lookFailed(ctx context.Context, key siteKey, interval time.Duration, what string, err error) {
	s.log.WarnContext(ctx, "looking for a new build: "+what, "env", key.env, "site", key.site, "error", err)
	s.builds.failed(key, interval, s.now())
}

// autoDeploy writes the build's image into the site's file as a commit of
// the server's own identity that names the build, then deploys the commit.
// When the branch already names the build, it deploys the branch as it is.
func (s *Server) autoDeploy(
	ctx context.Context, tk *task, t target, d code.Decision, build code.Pipeline, from string,
) outcome {
	detail := fmt.Sprintf("image tag %s -> %s, pipeline %s", cmp.Or(from, "(none)"), d.Tag, build.WebURL)

	tk.lineFor(say(i18n.NewBuildFound), say(i18n.NewBuildFoundEng, names(d.Tag, build.WebURL)...))

	msg := fmt.Sprintf("Deploy build %s of %s to %s\n\n"+
		"The newest successful pipeline of the site's code built %s:%s:\n%s\n\n"+
		"Committed by wpfleet's automatic updates.\n",
		d.Tag, t.site, t.env, d.Repository, d.Tag, build.WebURL)

	edit := func(dir string) ([]string, error) {
		return s.deps.Code.SetImage(dir, t.env, t.site, d.Repository, d.Tag)
	}

	sha, err := s.deps.Repo.Commit(ctx, msg, s.deps.Committer, edit)

	switch {
	case errors.Is(err, gitrepo.ErrNothingToCommit):
		tk.lineFor(say(i18n.AlreadyHasVersion), say(i18n.AlreadyPublished))

		sha, err = s.deps.Repo.Sync(ctx)
		if err != nil {
			return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", detail)
		}
	case err != nil:
		return failed(i18n.FailedAutoDeploy, fmt.Errorf("committing the new build: %w", err), "", detail)
	default:
		tk.lineFor(say(i18n.NewVersionPublished), say(i18n.Published, names(ui.ShortSHA(sha))...))
	}

	return s.deployAt(ctx, tk, t, sha, detail)
}
