package ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/values"
)

// secretMask is what a rollback's diff prints in place of a secret value.
const secretMask = "(secret)"

// ErrNoRepository is returned by PlanRollback when the fleet directory is
// not in a Git repository, so there is no earlier version to go back to.
var ErrNoRepository = errors.New("the fleet is not in a Git repository")

// RevisionFiles reads a fleet file as an earlier commit holds it.
// *gitrepo.Repo, the server's clone, implements it.
type RevisionFiles interface {
	// FileAt returns path, relative to the fleet directory, as the commit
	// rev names holds it; an error wrapping gitrepo.ErrUnknownCommit for a
	// revision it cannot resolve and gitrepo.ErrNoFile for a commit without
	// the file.
	FileAt(ctx context.Context, rev, path string) (gitrepo.FileVersion, error)
}

// RollbackCommit is the commit a rollback goes back to.
type RollbackCommit struct {
	// SHA is the commit's full hash.
	SHA string `json:"sha"`
	// Author is the commit author's name.
	Author string `json:"author"`
	// When is the author's time.
	When time.Time `json:"when"`
	// Subject is the first line of the commit's message.
	Subject string `json:"subject"`
}

// Rollback is a planned rollback of one site file to an earlier commit:
// the file as that commit holds it, with the secrets kept as the file has
// them now. Nothing is written until ApplyRollback.
type Rollback struct {
	// Site is the site.
	Site string `json:"site"`
	// Env is its environment.
	Env string `json:"env"`
	// To is the commit the site file goes back to.
	To RollbackCommit `json:"to"`
	// File is the site file, relative to the fleet directory in slash form.
	File string `json:"file"`
	// Changed says whether the rollback changes the site file.
	Changed bool `json:"changed"`
	// Diff is the unified diff from the site file now to the file it
	// becomes, with every secret printed as (secret); empty when it does
	// not change.
	Diff string `json:"diff"`
	// Digest identifies the rollback by the file as it is and as it
	// becomes, so a caller that showed the diff can refuse to apply another
	// one: a file that changed since the diff was shown gives another
	// digest. It is a hash of the files with their secrets, so it is not
	// printed.
	Digest string `json:"-"`

	edit values.ImageEdit
}

// digest is the Digest of an edit.
func digest(edit values.ImageEdit) string {
	before := sha256.Sum256(edit.Before)
	after := sha256.Sum256(edit.After)
	sum := sha256.Sum256(append(before[:], after[:]...))

	return hex.EncodeToString(sum[:])
}

// RollbackOptions are the options of PlanRollback.
type RollbackOptions struct {
	// Revisions reads the site file at the commit; nil reads the Git
	// repository that holds the fleet directory, as FleetCommit does.
	Revisions RevisionFiles
}

// PlanRollback plans putting site's file back as the commit rev names held
// it: rev is anything Git resolves (a full or short hash, a tag, HEAD~2).
// Only the site's own file goes back; _shared.yaml and the chart stay as
// they are. The database's server, name, user and password and the salts
// (fleet.KeptPaths) keep the values the file has now, since the site's
// database is the one they name and changing a salt logs every user out: a
// version that lacks one gets the current value added, and a version that
// sets one the current file leaves to the shared settings is refused with
// values.ErrKeptValueMismatch. A commit that does not have the site file
// is refused with gitrepo.ErrNoFile. It writes nothing and needs no
// cluster.
func PlanRollback(
	ctx context.Context, f *Fleet, env fleet.Environment, site fleet.Site, rev string, opts RollbackOptions,
) (Rollback, error) {
	file := site.File()

	rel, err := fleetPath(f.Dir, file)
	if err != nil {
		return Rollback{}, err
	}

	revisions := opts.Revisions
	if revisions == nil {
		revisions, err = localRevisions(f.Dir)
		if err != nil {
			return Rollback{}, err
		}
	}

	version, err := revisions.FileAt(ctx, rev, rel)
	if err != nil {
		return Rollback{}, err
	}

	edit, err := values.PlanContent(file, version.Content, fleet.KeptPaths())
	if err != nil {
		return Rollback{}, err
	}

	c := version.Commit
	r := Rollback{
		Site: site.Name, Env: env.Name,
		To:   RollbackCommit{SHA: c.SHA, Author: c.Author, When: c.When, Subject: c.Subject},
		File: rel, Changed: edit.Changed(), Diff: "", Digest: digest(edit), edit: edit,
	}

	if r.Changed {
		r.Diff, err = fileDiff(edit, rel, c.SHA)
		if err != nil {
			return Rollback{}, err
		}
	}

	return r, nil
}

// ApplyRollback writes the planned site file, unless it does not change.
// A file that changed since the plan is refused with
// values.ErrChangedOnDisk and left alone.
func ApplyRollback(ctx context.Context, r Rollback) error {
	err := r.edit.Write()
	if err != nil {
		return err
	}

	if r.Changed {
		slog.DebugContext(ctx, "rolled back", "site", r.Site, "env", r.Env, "to", r.To.SHA, "file", r.edit.Path)
	}

	return nil
}

// fileDiff is the unified diff of a site file's edit with its secrets
// masked, so the diff can be shown to anyone who may roll back.
func fileDiff(edit values.ImageEdit, rel, sha string) (string, error) {
	before, err := values.RedactScalars(edit.Before, fleet.SecretPaths(), secretMask)
	if err != nil {
		return "", err
	}

	after, err := values.RedactScalars(edit.After, fleet.SecretPaths(), secretMask)
	if err != nil {
		return "", err
	}

	return unifiedDiff(string(before), string(after), rel+" (now)", rel+" (at "+shortCommit(sha)+")")
}

// fleetPath is file relative to the fleet directory dir, in slash form.
func fleetPath(dir, file string) (string, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", dir, err)
	}

	absFile, err := filepath.Abs(file)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", file, err)
	}

	rel, err := filepath.Rel(absDir, absFile)
	if err != nil {
		return "", fmt.Errorf("locating %s in the fleet: %w", file, err)
	}

	return filepath.ToSlash(rel), nil
}

// shortCommit cuts a commit hash to the digits a person reads.
func shortCommit(sha string) string {
	const digits = 8

	return sha[:min(len(sha), digits)]
}

// repoRevisions reads files at commits of a repository opened with go-git,
// whose worktree holds the fleet directory under prefix.
type repoRevisions struct {
	repo   *git.Repository
	prefix string
}

// FileAt reads the fleet file path at rev.
func (r repoRevisions) FileAt(_ context.Context, rev, path string) (gitrepo.FileVersion, error) {
	return gitrepo.FileAt(r.repo, rev, r.prefix+path)
}

// localRevisions opens the Git repository that holds dir, as FleetCommit
// does, and refuses a fleet outside any repository.
func localRevisions(dir string) (repoRevisions, error) {
	//nolint:exhaustruct_v5 // the common-dir support is off, as in git's default layout
	repo, err := git.PlainOpenWithOptions(dir, &git.PlainOpenOptions{DetectDotGit: true})
	if errors.Is(err, git.ErrRepositoryNotExists) {
		return repoRevisions{repo: nil, prefix: ""}, fmt.Errorf("%w: %s", ErrNoRepository, dir)
	}

	if err != nil {
		return repoRevisions{repo: nil, prefix: ""}, fmt.Errorf("opening the fleet repository: %w", err)
	}

	wt, err := repo.Worktree()
	if err != nil {
		return repoRevisions{repo: nil, prefix: ""}, fmt.Errorf("opening the fleet worktree: %w", err)
	}

	prefix, err := relativeTo(wt.Filesystem.Root(), dir)
	if err != nil {
		return repoRevisions{repo: nil, prefix: ""}, err
	}

	return repoRevisions{repo: repo, prefix: prefix}, nil
}
