package untar_test

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/untar"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// entry is one entry of a test archive.
type entry struct {
	name, body, link string
	kind             byte
	mode             int64
}

// file, directory and link make entries.
func file(name, body string, mode int64) entry {
	return entry{name: name, body: body, link: "", kind: tar.TypeReg, mode: mode}
}

func directory(name string, mode int64) entry {
	return entry{name: name, body: "", link: "", kind: tar.TypeDir, mode: mode}
}

func link(kind byte, name, target string) entry {
	return entry{name: name, body: "", link: target, kind: kind, mode: 0o777}
}

// archive writes entries as a tar stream.
func archive(t *testing.T, entries ...entry) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)

	for _, e := range entries {
		//nolint:exhaustruct_v5 // a test entry needs only these
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: e.kind,
			Linkname: e.link,
			Mode:     e.mode,
			Size:     int64(len(e.body)),
			ModTime:  time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		}
		testutil.NoError(t, tw.WriteHeader(hdr))

		_, err := tw.Write([]byte(e.body))
		testutil.NoError(t, err)
	}

	testutil.NoError(t, tw.Close())

	return &buf
}

func TestExtract(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	stats, err := untar.Extract(archive(t,
		directory("./", 0o755),
		directory("./2026/", 0o555),
		file("./2026/12/a.jpg", "jpeg", 0o4644),
		link(tar.TypeSymlink, "./2026/12/latest.jpg", "a.jpg"),
		link(tar.TypeLink, "./copy.jpg", "./2026/12/a.jpg"),
		entry{name: "./fifo", body: "", link: "", kind: tar.TypeFifo, mode: 0o644},
	), dir)
	testutil.NoError(t, err)
	testutil.Equal(t, "stats", stats, untar.Stats{Files: 1, Bytes: 4, Skipped: 1})

	testutil.Equal(t, "file", testutil.ReadFile(t, filepath.Join(dir, "2026/12/a.jpg")), "jpeg")
	testutil.Equal(t, "through the link", testutil.ReadFile(t, filepath.Join(dir, "2026/12/latest.jpg")), "jpeg")
	testutil.Equal(t, "hard link", testutil.ReadFile(t, filepath.Join(dir, "copy.jpg")), "jpeg")

	info, err := os.Stat(filepath.Join(dir, "2026/12/a.jpg"))
	testutil.NoError(t, err)
	testutil.Equal(t, "no setuid", info.Mode(), os.FileMode(0o644))
	testutil.True(t, "mtime kept", info.ModTime().Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)))

	info, err = os.Stat(filepath.Join(dir, "2026"))
	testutil.NoError(t, err)
	testutil.Equal(t, "writable directory", info.Mode().Perm(), os.FileMode(0o755))

	_, err = os.Lstat(filepath.Join(dir, "fifo"))
	testutil.True(t, "fifo left out", os.IsNotExist(err))
}

func TestExtractRefuses(t *testing.T) {
	t.Parallel()

	for name, e := range map[string]entry{
		"absolute":              file("/etc/passwd", "x", 0o644),
		"parent component":      file("a/../../x", "x", 0o644),
		"absolute symlink":      link(tar.TypeSymlink, "a", "/etc"),
		"symlink out":           link(tar.TypeSymlink, "a/b", "../../etc"),
		"hard link out":         link(tar.TypeLink, "a", "../outside"),
		"hard link to absolute": link(tar.TypeLink, "a", "/etc/passwd"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			parent := t.TempDir()
			dir := filepath.Join(parent, "uploads")
			testutil.NoError(t, os.Mkdir(dir, 0o700))

			_, err := untar.Extract(archive(t, e), dir)
			testutil.ErrorIs(t, err, untar.ErrUnsafePath)

			entries, err := os.ReadDir(parent)
			testutil.NoError(t, err)
			testutil.Equal(t, "nothing beside the directory", len(entries), 1)
		})
	}
}

// A symbolic link inside the directory that points out of it is refused when
// it is made; os.Root also keeps a later write from following one.
func TestExtractWriteThroughLink(t *testing.T) {
	t.Parallel()

	parent := t.TempDir()
	dir := filepath.Join(parent, "uploads")
	testutil.NoError(t, os.Mkdir(dir, 0o700))
	testutil.NoError(t, os.Symlink(parent, filepath.Join(dir, "out")))

	_, err := untar.Extract(archive(t, file("out/x", "x", 0o644)), dir)
	testutil.Error(t, err, "a write through a link out of the directory")

	_, err = os.Stat(filepath.Join(parent, "x"))
	testutil.True(t, "nothing written outside", os.IsNotExist(err))
}

func TestExtractNoOverwrite(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "a.jpg", "mine")

	_, err := untar.Extract(archive(t, file("a.jpg", "theirs", 0o644)), dir)
	testutil.Error(t, err, "an existing file")
	testutil.Equal(t, "kept", testutil.ReadFile(t, filepath.Join(dir, "a.jpg")), "mine")
}
