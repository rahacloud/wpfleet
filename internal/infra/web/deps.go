package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/session"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Authenticator signs people in with OpenID Connect: the code flow with
// PKCE, state and nonce.
type Authenticator interface {
	// AuthURL is the provider's authorization URL for one sign-in.
	AuthURL(state, nonce, verifier string) string
	// Exchange redeems the code, verifies the ID token and its nonce, and
	// returns the person it names.
	Exchange(ctx context.Context, code, verifier, nonce string) (access.Identity, error)
}

// Sessions keeps the session and the sign-in flow in encrypted cookies.
type Sessions interface {
	// Get reads the session of a request; false when there is none or it
	// expired.
	Get(r *http.Request) (session.Session, bool)
	// Set writes the session.
	Set(w http.ResponseWriter, s session.Session) error
	// Clear removes the session.
	Clear(w http.ResponseWriter)
	// New starts a session for a person, with a fresh CSRF token.
	New(id access.Identity, lang string) (session.Session, error)
	// CheckCSRF reports whether the request carries the session's token, in
	// the form field csrf or the header X-CSRF-Token.
	CheckCSRF(r *http.Request, s session.Session) bool
	// SetFlow writes the state of a sign-in.
	SetFlow(w http.ResponseWriter, f session.Flow) error
	// TakeFlow reads the state of a sign-in and removes it, so it is used
	// once.
	TakeFlow(w http.ResponseWriter, r *http.Request) (session.Flow, bool)
}

// Authorizer evaluates the access rules. It denies unless a rule allows.
type Authorizer interface {
	// Allows reports whether one of groups may use perm on site in env.
	Allows(groups []string, env, site string, perm access.Permission) bool
	// Permissions lists what groups may do on site in env.
	Permissions(groups []string, env, site string) []access.Permission
	// Any reports whether groups may see anything at all; a person for whom
	// it is false is refused at sign-in.
	Any(groups []string) bool
	// AllowsSomeSite reports whether one of groups may use perm on some site
	// of env, before the site has a name: adding a site asks it.
	AllowsSomeSite(groups []string, env string, perm access.Permission) bool
}

// Repo is the server's clone of the fleet repository.
type Repo interface {
	// Sync fetches the branch, hard-resets the clone to it and returns the
	// head commit.
	Sync(ctx context.Context) (string, error)
	// Head is the commit the clone is at; empty before the first sync.
	Head() string
	// Commit runs edit in the clone, commits the paths it returns with
	// author as the author and pushes. When the push is refused it syncs,
	// runs edit again and pushes once more.
	Commit(ctx context.Context, msg string, author gitrepo.Signature, edit gitrepo.Edit) (string, error)
	// FileLog lists the last n commits that changed path, relative to the
	// clone, newest first.
	FileLog(ctx context.Context, path string, n int) ([]gitrepo.LogEntry, error)
}

// Environment is one environment of the fleet, as the UI needs it.
type Environment struct {
	// Name is the environment's name.
	Name string
	// PromoteFrom is the environment it publishes from; empty when none.
	PromoteFrom string
	// Label is how the UI names the environment to people, per language;
	// a language without one shows Name.
	Label map[i18n.Lang]string
	// Live says this is the environment visitors see, as the fleet sets it.
	Live bool
}

// In names the environment to people who read l: its label in l, else its
// name.
func (e Environment) In(l i18n.Lang) string {
	if label := e.Label[l]; label != "" {
		return label
	}

	return e.Name
}

// Operations are the operations of internal/ops the server runs, on the
// fleet as the clone holds it now. FleetOps implements it; tests pass a
// fake.
type Operations interface {
	FleetReader
	FleetRunner
	LogReader
	FleetMaintainer
	FleetHealth
	FleetSwitches
	RollbackPlanner
	FleetSites
	ActivityReader
}

// ActivityReader reads who changed what in the fleet from its Git history.
type ActivityReader interface {
	// Activity returns the newest commits of the fleet that filter and
	// visible keep, at most limit, newest first, each with the environments
	// and sites it touched.
	Activity(
		ctx context.Context, filter activity.Filter, visible func(activity.Touch) bool, limit int,
	) ([]activity.Commit, error)
}

// FleetReader reads the fleet and its clusters without changing anything.
type FleetReader interface {
	// Environments lists the environments, in the fleet's order.
	Environments() ([]Environment, error)
	// Sites lists the names of the sites of env.
	Sites(env string) ([]string, error)
	// ListSites lists the sites of envs with their image and readiness.
	ListSites(ctx context.Context, envs []string) ([]ops.SiteRow, error)
	// ShowSite reads one site in detail.
	ShowSite(ctx context.Context, env, site string) (ops.SiteDetail, error)
	// History reads the newest n revisions of a site's release, newest
	// first, with the commit and its author; none when it is not installed.
	History(ctx context.Context, env, site string, n int) ([]ops.Revision, error)
	// Diff compares a site's live release with what the clone renders.
	Diff(ctx context.Context, env, site string) (ops.SiteDiff, error)
	// ListBackups lists a site's backups.
	ListBackups(ctx context.Context, env, site string) ([]ops.BackupRow, error)
	// BackupsEnabled says whether the site's values turn its backups on.
	BackupsEnabled(env, site string) (bool, error)
	// SiteFile is the site's values file, relative to the clone.
	SiteFile(env, site string) (string, error)
	// PlanPromotion says what publishing site into to changes, without
	// writing.
	PlanPromotion(to, site string) (fleet.PromotionPlan, error)
}

// RollbackPlanner plans a rollback of a site file without writing.
type RollbackPlanner interface {
	// PlanRollback says what putting site's file in env back as the commit
	// rev held it changes, secrets kept, without writing.
	PlanRollback(ctx context.Context, env, site, rev string) (ops.Rollback, error)
}

// FleetRunner runs the operations that change a site, its files or its
// database.
type FleetRunner interface {
	// Promote publishes site into to in the fleet at dir and returns the plan
	// it applied and the files it changed, relative to dir; no files when the
	// target already runs the source's version.
	Promote(ctx context.Context, dir, to, site string) (fleet.PromotionPlan, []string, error)
	// Deploy deploys site in env, recording commit.
	Deploy(ctx context.Context, env, site string, commit ops.Commit, progress ops.Progress) (ops.DeployResult, error)
	// AdminLogin makes a one-time login link, as the WordPress user whose
	// email is matchEmail when there is one.
	AdminLogin(ctx context.Context, env, site, matchEmail string) (ops.Login, error)
	// RunBackup takes a backup now and follows it.
	RunBackup(ctx context.Context, env, site string, progress ops.Progress) (ops.BackupRun, error)
	// Restore restores the backup stamp, the uploads too when asked.
	Restore(ctx context.Context, env, site, stamp string, uploads bool, progress ops.Progress) error
	// Rollback puts site's file in env back as the commit rev held it, in
	// the fleet at dir, and returns the rollback it applied and the files it
	// changed, relative to dir; no files when the file already is that way.
	Rollback(ctx context.Context, dir, env, site, rev string) (ops.Rollback, []string, error)
}

// CodeSettings is the fleet's code section as the server acts on it.
type CodeSettings struct {
	// Deploy is the environment that gets every new build by itself; empty
	// when none does.
	Deploy string
	// Interval is how often the server looks for new builds.
	Interval time.Duration
	// TagLength is how many digits of a build's commit its image tag has.
	TagLength int
	// Registry is the fleet's registry; a site's builds are
	// <Registry>/<site>.
	Registry string
}

// CodeReader reads where the sites' code lives and its builds, and writes a
// build's image into a site file; FleetOps implements it.
type CodeReader interface {
	// CodeSettings reads the code section of the fleet as the clone holds it
	// now: ops.ErrNoCode when the fleet names none, ops.ErrNoCodeToken when
	// the token is missing.
	CodeSettings() (CodeSettings, error)
	// SiteCode reads a site's code project and its newest pipelines.
	SiteCode(ctx context.Context, site string) (ops.SiteCode, error)
	// LatestBuild reads the newest successful pipeline of the site's default
	// branch; nil when there is none.
	LatestBuild(ctx context.Context, site string) (*code.Pipeline, error)
	// CodeSite reads the status of the site's release in env and the image
	// its own file names.
	CodeSite(env, site string) (code.Site, error)
	// SetImage writes repository and tag into site's own file in env, in the
	// fleet at dir, which is the clone Repo.Commit hands its edit, and
	// returns the changed file relative to dir; none when the file already
	// names that image.
	SetImage(dir, env, site, repository, tag string) ([]string, error)
}

// Locker lets one operation run per site and environment, except those it
// lets run together (Beside); *ops.Locks implements it.
type Locker interface {
	// TryLock takes the site for action, or returns a *ops.BusyError.
	TryLock(env, site, action string) (func(), error)
	// Running names the action holding the site.
	Running(env, site string) (string, bool)
	// Blocking names the action holding the site that TryLock would refuse
	// action beside.
	Blocking(env, site, action string) (string, bool)
}

// Beside is the rule the server's ops.Locks runs actions together by. "Open
// admin" runs beside a deploy, a publish, a rollback, a backup and other
// logins: it only writes one short-lived option through wp-cli, which a
// deploy's new pod and a backup's dump do not mind, and an editor should not wait
// minutes for a deploy to open the admin. Nothing runs beside a restore,
// which replaces the database the login writes into, and every other pair
// stays one at a time.
func Beside(running, wanted string) bool {
	login, restore := string(ui.ActionLogin), string(ui.ActionRestore)

	return (running == login || wanted == login) && running != restore && wanted != restore
}

// Auditor writes one audit record.
type Auditor func(ctx context.Context, r audit.Record)

// Deps are what the server is built from. Every field but Logger,
// VerifyWebhook, Now, Branding, Version, Settings and Code is required.
type Deps struct {
	// Auth signs people in.
	Auth Authenticator
	// Sessions keeps the session cookie.
	Sessions Sessions
	// Access evaluates the access rules.
	Access Authorizer
	// Repo is the fleet clone.
	Repo Repo
	// Ops runs the operations.
	Ops Operations
	// Locks lets one operation run per site.
	Locks Locker
	// Audit writes the audit log.
	Audit Auditor
	// Logger logs what is not audit; nil uses slog.Default.
	Logger *slog.Logger
	// MatchEmail logs in to a site's admin as the WordPress user with the
	// person's email, when one is an administrator.
	MatchEmail bool
	// Committer is the server's bot identity, logged with each promotion.
	Committer gitrepo.Signature
	// VerifyWebhook checks a push webhook's body against its signature
	// header; nil turns /hooks/git off.
	VerifyWebhook func(body []byte, signature string) bool
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
	// Branding is the fleet's own look; the zero value is wpfleet's.
	Branding Branding
	// Version is wpfleet's version, which the footer of every page shows.
	Version string
	// Settings edits sites' settings; nil turns the settings page off.
	Settings SettingsEditor
	// Code reads the sites' code and their builds; nil turns the code
	// section and the automatic updates off.
	Code CodeReader
}

// ErrMissingDep is returned by New for a required dependency left nil.
var ErrMissingDep = errors.New("missing dependency")

// validate reports the required dependencies left nil.
func (d Deps) validate() error {
	checks := []struct {
		name    string
		missing bool
	}{
		{"Auth", d.Auth == nil},
		{"Sessions", d.Sessions == nil},
		{"Access", d.Access == nil},
		{"Repo", d.Repo == nil},
		{"Ops", d.Ops == nil},
		{"Locks", d.Locks == nil},
		{"Audit", d.Audit == nil},
	}

	var missing []string

	for _, c := range checks {
		if c.missing {
			missing = append(missing, c.name)
		}
	}

	if len(missing) > 0 {
		return fmt.Errorf("%w: %s", ErrMissingDep, strings.Join(missing, ", "))
	}

	return nil
}
