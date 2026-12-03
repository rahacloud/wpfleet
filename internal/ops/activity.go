package ops

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"

	"github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
)

// ActivityScan is how many commits Activity reads at most to find its
// limit: a filter or a person's access can hide most of a busy fleet's
// commits, and each commit read is a comparison of two trees.
const ActivityScan = 500

// CommitLog walks the history of the repository that holds the fleet.
// *gitrepo.Repo, the server's clone, implements it.
type CommitLog interface {
	// WalkCommits hands visit the newest commits, newest first, each with
	// the paths it changed relative to the repository's root, until visit
	// returns false or maxCommits were read.
	WalkCommits(ctx context.Context, maxCommits int, visit func(gitrepo.Commit) bool) error
}

// ActivityOptions are the options of Activity.
type ActivityOptions struct {
	// Filter keeps one environment or one site.
	Filter activity.Filter
	// Visible says whether the person may see a touch; nil shows every one.
	Visible func(activity.Touch) bool
	// Limit is how many commits to return; zero or less returns none.
	Limit int
	// Log walks the history; nil opens the Git repository that holds the
	// fleet directory, as FleetCommit does.
	Log CommitLog
}

// Activity returns the newest commits of the fleet that the filter and
// Visible keep, at most Limit of them, newest first, each with the
// environments and sites it touched (activity.Layout.Touches). It reads at
// most ActivityScan commits. A commit that changed nothing under the fleet
// directory, in a repository that holds more than the fleet, is left out.
// A fleet outside a Git repository is ErrNoRepository; a repository with no
// commit has no activity.
func Activity(ctx context.Context, f *Fleet, opts ActivityOptions) ([]activity.Commit, error) {
	log, prefix := opts.Log, ""

	if log == nil {
		local, err := localLog(f.Dir)
		if err != nil {
			return nil, err
		}

		log, prefix = local, local.prefix
	}

	layout := activity.LayoutOf(f.Fleet)
	commits := make([]activity.Commit, 0, min(max(opts.Limit, 0), ActivityScan))

	if opts.Limit <= 0 {
		return commits, nil
	}

	err := log.WalkCommits(ctx, ActivityScan, func(c gitrepo.Commit) bool {
		paths := underFleet(c.Paths, prefix)
		if len(paths) == 0 {
			return true
		}

		kept, ok := opts.Filter.Keep(activity.Commit{
			SHA: c.SHA, Author: c.Author, Email: c.Email, When: c.When, Subject: c.Subject,
			Touches: layout.Touches(paths), Withheld: false,
		}, opts.Visible)
		if ok {
			commits = append(commits, kept)
		}

		return len(commits) < opts.Limit
	})
	if err != nil {
		return nil, err
	}

	return commits, nil
}

// underFleet keeps the paths under prefix, the fleet directory in the
// repository, relative to it.
func underFleet(paths []string, prefix string) []string {
	if prefix == "" {
		return paths
	}

	kept := make([]string, 0, len(paths))

	for _, p := range paths {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			kept = append(kept, rest)
		}
	}

	return kept
}

// repoLog walks a repository opened with go-git from its HEAD, whose
// worktree holds the fleet directory under prefix.
type repoLog struct {
	repo   *git.Repository
	head   plumbing.Hash
	prefix string
}

// WalkCommits walks the repository's history from its HEAD.
func (r repoLog) WalkCommits(ctx context.Context, maxCommits int, visit func(gitrepo.Commit) bool) error {
	return gitrepo.WalkCommits(ctx, r.repo, r.head, maxCommits, visit)
}

// localLog opens the Git repository that holds dir, as FleetCommit does, and
// refuses a fleet outside any repository. A repository without a commit has
// no HEAD, and walks nothing.
func localLog(dir string) (repoLog, error) {
	none := repoLog{repo: nil, head: plumbing.ZeroHash, prefix: ""}

	//nolint:exhaustruct_v5 // the common-dir support is off, as in git's default layout
	repo, err := git.PlainOpenWithOptions(dir, &git.PlainOpenOptions{DetectDotGit: true})
	if errors.Is(err, git.ErrRepositoryNotExists) {
		return none, fmt.Errorf("%w: %s", ErrNoRepository, dir)
	}

	if err != nil {
		return none, fmt.Errorf("opening the fleet repository: %w", err)
	}

	wt, err := repo.Worktree()
	if err != nil {
		return none, fmt.Errorf("opening the fleet worktree: %w", err)
	}

	prefix, err := relativeTo(wt.Filesystem.Root(), dir)
	if err != nil {
		return none, err
	}

	head, err := repo.Head()
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return repoLog{repo: repo, head: plumbing.ZeroHash, prefix: prefix}, nil
	}

	if err != nil {
		return none, fmt.Errorf("reading the fleet's HEAD: %w", err)
	}

	return repoLog{repo: repo, head: head.Hash(), prefix: prefix}, nil
}
