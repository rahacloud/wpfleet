// Package untar extracts a tar stream into a directory without letting it
// write anywhere else: an absolute name, a name with "..", and a link that
// points out of the directory are refused, and every write goes through an
// os.Root, which the kernel keeps inside the directory even when a symbolic
// link in the archive points elsewhere. wpfleet clone extracts a site's
// uploads with it, as a pod's tar streams them.
package untar

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"strings"
)

// Modes the extracted files get at least, so the person who made the copy
// can read, change and delete them; tar's owners are not kept.
const (
	minDirMode  = 0o700
	minFileMode = 0o600
	permMask    = 0o777
)

// ErrUnsafePath is returned for an entry whose name or link target would
// leave the directory.
var ErrUnsafePath = errors.New("archive entry leaves the directory")

// Stats says what an extraction wrote.
type Stats struct {
	// Files is the number of regular files.
	Files int `json:"files"`
	// Bytes is their total size.
	Bytes int64 `json:"bytes"`
	// Skipped is the number of entries of other kinds, such as devices and
	// pipes, which are left out.
	Skipped int `json:"skipped"`
}

// Extract reads a tar stream from r into dir, which must exist. A file that
// exists already is refused rather than overwritten.
func Extract(r io.Reader, dir string) (Stats, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Stats{}, fmt.Errorf("extracting into %s: %w", dir, err)
	}

	defer func() { _ = root.Close() }()

	var stats Stats

	tr := tar.NewReader(r)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return stats, nil
		}

		if err != nil {
			return stats, fmt.Errorf("reading the archive: %w", err)
		}

		err = extract(root, tr, hdr, &stats)
		if err != nil {
			return stats, err
		}
	}
}

// extract writes one entry.
func extract(root *os.Root, r io.Reader, hdr *tar.Header, stats *Stats) error {
	name, err := Clean(hdr.Name)
	if err != nil {
		return err
	}

	if name == "." {
		return nil
	}

	mode := os.FileMode(hdr.Mode) & permMask //nolint:gosec // masked to the permission bits

	switch hdr.Typeflag {
	case tar.TypeDir:
		return wrap(name, root.MkdirAll(name, mode|minDirMode))
	case tar.TypeReg:
		n, err := writeFile(root, name, r, mode|minFileMode)
		if err != nil {
			return err
		}

		stats.Files++
		stats.Bytes += n

		return wrap(name, root.Chtimes(name, hdr.ModTime, hdr.ModTime))
	case tar.TypeSymlink:
		return symlink(root, name, hdr.Linkname)
	case tar.TypeLink:
		return hardlink(root, name, hdr.Linkname)
	default:
		slog.Warn("left out of the extraction", "name", name, "type", string(hdr.Typeflag))

		stats.Skipped++

		return nil
	}
}

// Clean returns an entry's name relative to the directory, slash-separated
// and without "./", and refuses one that is absolute or has a ".."
// component.
func Clean(name string) (string, error) {
	if path.IsAbs(name) || strings.HasPrefix(name, `\`) {
		return "", fmt.Errorf("%w: %s is absolute", ErrUnsafePath, name)
	}

	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: %s", ErrUnsafePath, name)
		}
	}

	return path.Clean(name), nil
}

// hardlink links name to target, which must be in the directory.
func hardlink(root *os.Root, name, target string) error {
	clean, err := Clean(target)
	if err != nil || clean == "." {
		return fmt.Errorf("%w: %s links to %s", ErrUnsafePath, name, target)
	}

	err = parent(root, name)
	if err != nil {
		return err
	}

	return wrap(name, root.Link(clean, name))
}

// symlink makes a relative symbolic link whose target stays in the
// directory.
func symlink(root *os.Root, name, target string) error {
	if target == "" || path.IsAbs(target) {
		return fmt.Errorf("%w: %s links to %q", ErrUnsafePath, name, target)
	}

	resolved := path.Join(path.Dir(name), target)
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("%w: %s links to %s", ErrUnsafePath, name, target)
	}

	err := parent(root, name)
	if err != nil {
		return err
	}

	return wrap(name, root.Symlink(target, name))
}

// writeFile creates name, which must not exist, with mode and the content
// of r, and returns its size.
func writeFile(root *os.Root, name string, r io.Reader, mode os.FileMode) (int64, error) {
	err := parent(root, name)
	if err != nil {
		return 0, err
	}

	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return 0, wrap(name, err)
	}

	n, cerr := io.Copy(f, r)

	return n, wrap(name, errors.Join(cerr, f.Close()))
}

// parent makes the directory of name.
func parent(root *os.Root, name string) error {
	dir := path.Dir(name)
	if dir == "." {
		return nil
	}

	return wrap(name, root.MkdirAll(dir, minDirMode))
}

// wrap names the entry in an error.
func wrap(name string, err error) error {
	if err != nil {
		return fmt.Errorf("extracting %s: %w", name, err)
	}

	return nil
}
