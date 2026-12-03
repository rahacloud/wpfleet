package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// LogEntry is one commit in the history of a file.
type LogEntry struct {
	// SHA is the commit's full hash.
	SHA string
	// Author is the author's name: for a promotion from the UI, the person
	// who made it.
	Author string
	// Email is the author's email.
	Email string
	// When is the author's time.
	When time.Time
	// Subject is the first line of the message.
	Subject string
}

// FileLog returns the newest n commits at or before the head that changed
// path (absolute, or relative to the clone), newest first. A path no commit
// touched gives an empty list.
func (r *Repo) FileLog(ctx context.Context, path string, n int) ([]LogEntry, error) {
	rel, err := r.relative(path)
	if err != nil {
		return nil, err
	}

	name := filepath.ToSlash(rel)

	r.mu.RLock()
	defer r.mu.RUnlock()

	//nolint:exhaustruct_v5 // no date range, no ordering override: the default log from the head
	iter, err := r.repo.Log(&git.LogOptions{From: r.head, FileName: &name})
	if err != nil {
		return nil, fmt.Errorf("reading the history of %s: %w", name, err)
	}
	defer iter.Close()

	entries := make([]LogEntry, 0, min(max(n, 0), 64)) //nolint:mnd // a small first capacity; the UI asks for a page

	err = iter.ForEach(func(c *object.Commit) error {
		if len(entries) >= n {
			return storer.ErrStop
		}

		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("reading the history: %w", err)
		}

		subject, _, _ := strings.Cut(c.Message, "\n")
		entries = append(entries, LogEntry{
			SHA:     c.Hash.String(),
			Author:  c.Author.Name,
			Email:   c.Author.Email,
			When:    c.Author.When,
			Subject: subject,
		})

		return nil
	})
	if err != nil && !errors.Is(err, storer.ErrStop) {
		return nil, fmt.Errorf("reading the history of %s: %w", name, err)
	}

	return entries, nil
}

// ErrUnknownCommit is returned for a commit the repository does not have,
// or a name that is not a full commit hash.
var ErrUnknownCommit = errors.New("unknown commit")

// CommitAuthor returns the author of the commit sha (a full hash) in the
// clone: for a promotion from the UI, the person who made it. A commit the
// clone does not have, such as one deployed from another branch or from a
// CLI's unpushed tree, is ErrUnknownCommit.
func (r *Repo) CommitAuthor(ctx context.Context, sha string) (Signature, error) {
	err := ctx.Err()
	if err != nil {
		return Signature{}, fmt.Errorf("reading commit %s: %w", sha, err)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return Author(r.repo, sha)
}

// Author returns the author of the commit sha (a full hash) in repo, or
// ErrUnknownCommit when repo does not have it.
func Author(repo *git.Repository, sha string) (Signature, error) {
	if !plumbing.IsHash(sha) {
		return Signature{}, fmt.Errorf("%w: %q", ErrUnknownCommit, sha)
	}

	c, err := repo.CommitObject(plumbing.NewHash(sha))

	switch {
	case errors.Is(err, plumbing.ErrObjectNotFound):
		return Signature{}, fmt.Errorf("%w: %s", ErrUnknownCommit, sha)
	case err != nil:
		return Signature{}, fmt.Errorf("reading commit %s: %w", sha, err)
	}

	return Signature{Name: c.Author.Name, Email: c.Author.Email}, nil
}

// Commit is one commit with the paths it changed.
type Commit struct {
	LogEntry

	// Paths are the paths the commit added, changed or deleted against its
	// first parent (every path, for a root commit), relative to the
	// repository's root in slash form.
	Paths []string
}

// WalkCommits hands visit the newest commits at or before the head, newest
// first by commit time, each with the paths it changed, until visit returns
// false or max commits were read.
func (r *Repo) WalkCommits(ctx context.Context, maxCommits int, visit func(Commit) bool) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return WalkCommits(ctx, r.repo, r.head, maxCommits, visit)
}

// WalkCommits is Repo.WalkCommits on any go-git repository, from the commit
// from.
func WalkCommits(
	ctx context.Context, repo *git.Repository, from plumbing.Hash, maxCommits int, visit func(Commit) bool,
) error {
	if from.IsZero() || maxCommits <= 0 {
		return nil
	}

	//nolint:exhaustruct_v5 // no date range or path: the whole history from one commit
	iter, err := repo.Log(&git.LogOptions{From: from, Order: git.LogOrderCommitterTime})
	if err != nil {
		return fmt.Errorf("reading the history: %w", err)
	}
	defer iter.Close()

	read := 0

	err = iter.ForEach(func(c *object.Commit) error {
		if read >= maxCommits {
			return storer.ErrStop
		}

		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("reading the history: %w", err)
		}

		read++

		paths, err := changedPaths(ctx, c)
		if err != nil {
			return err
		}

		subject, _, _ := strings.Cut(c.Message, "\n")
		entry := LogEntry{
			SHA: c.Hash.String(), Author: c.Author.Name, Email: c.Author.Email, When: c.Author.When, Subject: subject,
		}

		if !visit(Commit{LogEntry: entry, Paths: paths}) {
			return storer.ErrStop
		}

		return nil
	})
	if err != nil && !errors.Is(err, storer.ErrStop) {
		return fmt.Errorf("reading the history: %w", err)
	}

	return nil
}

// changedPaths lists the paths c changed against its first parent, or every
// path of a root commit.
func changedPaths(ctx context.Context, c *object.Commit) ([]string, error) {
	tree, err := c.Tree()
	if err != nil {
		return nil, fmt.Errorf("reading the tree of %s: %w", c.Hash, err)
	}

	var parent *object.Tree

	if c.NumParents() > 0 {
		p, err := c.Parent(0)
		if err != nil {
			return nil, fmt.Errorf("reading the parent of %s: %w", c.Hash, err)
		}

		parent, err = p.Tree()
		if err != nil {
			return nil, fmt.Errorf("reading the tree of %s: %w", p.Hash, err)
		}
	}

	changes, err := object.DiffTreeContext(ctx, parent, tree)
	if err != nil {
		return nil, fmt.Errorf("comparing %s with its parent: %w", c.Hash, err)
	}

	paths := make([]string, 0, len(changes))

	for _, ch := range changes {
		name := ch.To.Name
		if name == "" {
			name = ch.From.Name
		}

		paths = append(paths, name)
	}

	return paths, nil
}
