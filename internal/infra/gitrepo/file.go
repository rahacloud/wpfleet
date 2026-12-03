package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// ErrNoFile is returned by FileAt when the commit does not hold the file.
var ErrNoFile = errors.New("the commit does not have the file")

// FileVersion is a file as one commit holds it.
type FileVersion struct {
	// Commit is the commit, with its author, time and subject.
	Commit LogEntry
	// Content is the file's content at the commit.
	Content []byte
}

// FileAt returns path (absolute, or relative to the clone) as the commit
// that rev names holds it. rev is anything go-git resolves: a full or
// abbreviated hash, a branch, a tag, or HEAD~2. A revision the clone cannot
// resolve is ErrUnknownCommit, and a commit without the file ErrNoFile.
func (r *Repo) FileAt(ctx context.Context, rev, path string) (FileVersion, error) {
	err := ctx.Err()
	if err != nil {
		return FileVersion{}, fmt.Errorf("reading %s at %s: %w", path, rev, err)
	}

	rel, err := r.relative(path)
	if err != nil {
		return FileVersion{}, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return FileAt(r.repo, rev, filepath.ToSlash(rel))
}

// FileAt returns the file named name, relative to the repository's root in
// slash form, as the commit that rev names holds it in repo.
func FileAt(repo *git.Repository, rev, name string) (FileVersion, error) {
	hash, err := repo.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		return FileVersion{}, fmt.Errorf("%w: %q: %w", ErrUnknownCommit, rev, err)
	}

	c, err := repo.CommitObject(*hash)

	switch {
	case errors.Is(err, plumbing.ErrObjectNotFound):
		return FileVersion{}, fmt.Errorf("%w: %s", ErrUnknownCommit, hash)
	case err != nil:
		return FileVersion{}, fmt.Errorf("reading commit %s: %w", hash, err)
	}

	f, err := c.File(name)

	switch {
	case errors.Is(err, object.ErrFileNotFound):
		return FileVersion{}, fmt.Errorf("%w: %s at %s", ErrNoFile, name, hash)
	case err != nil:
		return FileVersion{}, fmt.Errorf("reading %s at %s: %w", name, hash, err)
	}

	content, err := f.Contents()
	if err != nil {
		return FileVersion{}, fmt.Errorf("reading %s at %s: %w", name, hash, err)
	}

	subject, _, _ := strings.Cut(c.Message, "\n")

	return FileVersion{
		Commit: LogEntry{
			SHA: c.Hash.String(), Author: c.Author.Name, Email: c.Author.Email, When: c.Author.When, Subject: subject,
		},
		Content: []byte(content),
	}, nil
}
