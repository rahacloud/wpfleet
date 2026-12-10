package clone_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	bt "github.com/rahacloud/wpfleet/internal/cmd/backup/backuptest"
	"github.com/rahacloud/wpfleet/internal/cmd/clone"
	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/infra/assets"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// Names the tests use.
const (
	pod       = "blog-1"
	siteImage = "registry.example.com/sites/blog:20261201-101500"
	dumpSQL   = "INSERT INTO `wp_options` VALUES (1,'siteurl','https://blog-staging.example.com','yes');\n"
	cleanDump = "-- the cleaned dump\n"
	schemaTSV = "wp_users\tID\nwp_users\tuser_email\nwp_users\tuser_pass\n" +
		"wp_usermeta\tmeta_key\nwp_usermeta\tmeta_value\n"
	healthWord = "healthcheck.sh"
	flagDir    = "--dir"
	flagEnv    = "--env"
)

// errDocker is a failing docker command.
var errDocker = errors.New("docker failed")

// fakeDocker answers clone's docker commands without a daemon and records
// them, with what each read on stdin.
type fakeDocker struct {
	mu      sync.Mutex
	calls   []string
	stdin   map[string]string
	unready int
	failOn  string
}

func newDocker() *fakeDocker {
	return &fakeDocker{mu: sync.Mutex{}, calls: nil, stdin: map[string]string{}, unready: 1, failOn: ""}
}

func (f *fakeDocker) Run(_ context.Context, stdin io.Reader, stdout, _ io.Writer, args ...string) error {
	line := strings.Join(args, " ")

	var in []byte

	if stdin != nil {
		var err error

		in, err = io.ReadAll(stdin)
		if err != nil {
			return fmt.Errorf("fake docker: %w", err)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, line)

	if f.failOn != "" && strings.Contains(line, f.failOn) {
		return errDocker
	}

	return f.answer(line, stdin != nil, in, stdout)
}

// Calls returns the calls whose line contains sub.
func (f *fakeDocker) Calls(sub string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return !strings.Contains(c, sub) })
}

// answer is what the fake docker does for one command, under the lock.
func (f *fakeDocker) answer(line string, hasStdin bool, in []byte, stdout io.Writer) error {
	switch {
	case strings.Contains(line, healthWord):
		if f.unready > 0 {
			f.unready--

			return errDocker
		}
	case strings.Contains(line, "information_schema"):
		_, _ = io.WriteString(stdout, schemaTSV)
	case strings.Contains(line, "mariadb-dump"):
		_, _ = io.WriteString(stdout, cleanDump)
	case strings.Contains(line, "--binary-mode"):
		f.stdin["import"] = string(in)
	case hasStdin:
		f.stdin["anonymize"] = string(in)
	}

	return nil
}

// uploads is the tar stream the pod's tar writes: one image.
func uploads(t *testing.T) []byte {
	t.Helper()

	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)

	//nolint:exhaustruct_v5 // a test entry needs only these
	testutil.NoError(t, tw.WriteHeader(&tar.Header{Name: "./2026/12/a.jpg", Typeflag: tar.TypeReg, Mode: 0o644,
		Size: 4, ModTime: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}))

	_, err := tw.Write([]byte("jpeg"))
	testutil.NoError(t, err)
	testutil.NoError(t, tw.Close())

	// GNU tar pads the archive to a record of 10 KiB, past the end marker.
	return append(buf.Bytes(), make([]byte, 10240-buf.Len()%10240)...)
}

// harness is the test fleet with blog running in staging, its image set,
// and the fakes clone needs.
type harness struct {
	*bt.Harness

	docker *fakeDocker
	deps   clone.Deps
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	h := &harness{Harness: bt.New(t, nil), docker: newDocker(), deps: clone.DefaultDeps()}

	for _, env := range []string{bt.Staging, bt.Production} {
		h.WriteSite(t, env, "blog", "image:\n  repository: registry.example.com/sites/blog\n  tag: \"20261201-101500\"\n")
		h.Seed(t, env, kubetest.RunningPod(bt.Namespace(env), "blog", pod))

		tarball := uploads(t)

		h.Kube[env].Handle(func(call kubetest.Call, stdout, _ io.Writer) error {
			switch {
			case slices.Contains(call.Command, clone.DumpRemote):
				_, _ = io.WriteString(stdout, dumpSQL)
			case slices.Contains(call.Command, clone.UploadsPath):
				_, err := stdout.Write(tarball)

				return err //nolint:wrapcheck // the fake pod's tar fails as its write does
			}

			return nil
		})
	}

	phar := testutil.WriteFile(t, h.Dir, "cache/wp-cli.phar", "<?php // not wp-cli")

	h.deps = clone.Deps{
		Open:   h.Deps.Open,
		Phar:   func(context.Context, *cmdutil.Fleet) (string, error) { return phar, nil },
		Docker: h.docker,
		Random: bytes.NewReader(bytes.Repeat([]byte("0123456789abcdef"), 1024)),
		Poll:   time.Millisecond,
		Wait:   time.Second,
	}

	return h
}

// run runs wpfleet clone blog with args.
func (h *harness) run(t *testing.T, args ...string) error {
	t.Helper()

	return h.Run(t, clone.NewCommand(h.deps), "", append([]string{"clone", "blog"}, args...)...)
}

func TestClone(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	dir := filepath.Join(t.TempDir(), "blog")

	testutil.NoError(t, h.run(t, flagEnv, bt.Staging, flagDir, dir, "--port", "8081", "-o", "json"))

	var r clone.Result

	testutil.NoError(t, json.Unmarshal(h.Out.Bytes(), &r))
	testutil.Equal(t, "url", r.URL, "http://localhost:8081")
	testutil.Equal(t, "start", r.Start, "docker compose -f "+filepath.Join(dir, "compose.yaml")+" up")
	testutil.True(t, "anonymized", r.Anonymized)
	testutil.Equal(t, "password length", len(r.Password), clone.LocalPasswordLength)
	testutil.Equal(t, "uploads", r.Uploads, 1)

	// The pod's dump went straight into the temporary database.
	testutil.Equal(t, "imported", h.docker.stdin["import"], dumpSQL)
	testutil.Equal(t, "dump script copied in", mustFile(t, h.Kube[bt.Staging], clone.DumpRemote), string(assets.DBDump))

	// The temporary database has no network, keeps its data in memory, and
	// is removed at the end.
	start := h.docker.Calls("run --detach")
	testutil.Equal(t, "one database", len(start), 1)
	testutil.Contains(t, "database", start[0],
		"--network none", "--tmpfs /var/lib/mysql", "docker.io/library/mariadb:11.8")
	testutil.Equal(t, "waited for it", len(h.docker.Calls(healthWord)), 2)
	testutil.Equal(t, "removed", len(h.docker.Calls("rm --force --volumes wpfleet-clone-blog-")), 1)

	// Every user's password is the printed one.
	script := h.docker.stdin["anonymize"]
	testutil.Contains(t, "anonymization", script,
		"UPDATE `wp_users` SET `user_email` = ", "DELETE FROM `wp_usermeta`")
	_, after, _ := strings.Cut(script, "`user_pass` = '")
	hash, _, _ := strings.Cut(after, "'")
	testutil.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte(r.Password)))

	// wp-cli moves the URL, then the bare host, on build.base beside the
	// temporary database, with plugins and themes left out.
	wp := h.docker.Calls("--entrypoint php")
	testutil.Equal(t, "wp-cli runs", len(wp), 4)
	testutil.Contains(t, "search-replace url", wp[0], "--network container:wpfleet-clone-blog-",
		"docker.io/library/wordpress:7.2.0-php8.5-apache /opt/wpfleet/wp-cli.phar --allow-root "+
			"--path=/usr/src/wordpress --skip-plugins --skip-themes search-replace "+
			"https://blog-staging.example.com http://localhost:8081 --all-tables-with-prefix --skip-columns=guid "+
			"--precise --report-changed-only")
	testutil.Contains(t, "fix-up url", wp[1],
		"eval-file /opt/wpfleet/rehost-extra.php https://blog-staging.example.com http://localhost:8081")
	testutil.Contains(t, "search-replace host", wp[2], "search-replace blog-staging.example.com localhost:8081 ")
	testutil.Contains(t, "fix-up host", wp[3],
		"eval-file /opt/wpfleet/rehost-extra.php blog-staging.example.com localhost:8081")

	// The directory holds the cleaned dump, the uploads and the files.
	testutil.Equal(t, "dump", testutil.ReadFile(t, filepath.Join(dir, "database.sql")), cleanDump)
	testutil.Equal(t, "upload", testutil.ReadFile(t, filepath.Join(dir, "uploads/2026/12/a.jpg")), "jpeg")
	mode(t, filepath.Join(dir, "database.sql"), 0o600)
	mode(t, filepath.Join(dir, "compose.yaml"), 0o600)

	compose := testutil.ReadFile(t, filepath.Join(dir, "compose.yaml"))
	testutil.Contains(t, "compose", compose, "image: "+siteImage, "- 127.0.0.1:8081:80")
	testutil.NotContains(t, "no environment password", compose, bt.Password)
	testutil.Contains(t, "readme", testutil.ReadFile(t, filepath.Join(dir, "README.md")), "Personal data was replaced")

	testutil.Contains(t, "progress", h.Err.String(), "Starting a temporary database", "Replacing personal data.",
		"Moving https://blog-staging.example.com to http://localhost:8081.", "Copied 1 files, 4 B.")
}

func TestCloneKeepPersonalData(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	dir := filepath.Join(t.TempDir(), "blog")

	testutil.NoError(t, h.run(t, flagEnv, bt.Staging, flagDir, dir, "--keep-personal-data", "--skip-uploads",
		"--source", h.Dir))

	testutil.Equal(t, "no anonymization", len(h.docker.Calls("information_schema")), 0)
	testutil.Equal(t, "no tar", len(slices.DeleteFunc(h.Kube[bt.Staging].Calls(), func(c kubetest.Call) bool {
		return !slices.Contains(c.Command, clone.UploadsPath)
	})), 0)
	testutil.Contains(t, "table", h.Out.String(), "personal data", "kept as the environment has it")
	testutil.NotContains(t, "no password", h.Out.String(), "password")

	entries, err := os.ReadDir(filepath.Join(dir, "uploads"))
	testutil.NoError(t, err)
	testutil.Equal(t, "empty uploads", len(entries), 0)

	compose := testutil.ReadFile(t, filepath.Join(dir, "compose.yaml"))
	testutil.Contains(t, "base image and tree", compose, "image: docker.io/library/wordpress:7.2.0-php8.5-apache",
		"- "+h.Dir+":/var/www/html")
}

func TestCloneProduction(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	err := h.run(t, flagEnv, bt.Production, flagDir, filepath.Join(t.TempDir(), "x"), "--keep-personal-data")
	testutil.ErrorIs(t, err, clone.ErrProduction)
	testutil.Equal(t, "nothing started", len(h.docker.Calls("")), 0)

	// Anonymized, production is fine, and so is keeping with the flag.
	testutil.NoError(t, h.run(t, flagEnv, bt.Production, flagDir, filepath.Join(t.TempDir(), "a")))
	testutil.NoError(t, h.run(t, flagEnv, bt.Production, flagDir, filepath.Join(t.TempDir(), "b"),
		"--keep-personal-data", "--yes-production"))
}

// An environment marked live keeps its personal data only with the flag,
// whatever its name.
func TestCloneLive(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	fleetFile := filepath.Join(h.Dir, "wpfleet.yaml")
	data := strings.Replace(testutil.ReadFile(t, fleetFile), "promoteFrom: development\n",
		"promoteFrom: development\n    live: true\n", 1)
	testutil.WriteFile(t, h.Dir, "wpfleet.yaml", data)

	err := h.run(t, flagEnv, bt.Staging, flagDir, filepath.Join(t.TempDir(), "x"), "--keep-personal-data")
	testutil.ErrorIs(t, err, clone.ErrProduction)
}

// A failure removes the temporary database and what clone wrote, and keeps a
// directory that was there before.
func TestCloneFailureCleansUp(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.docker.failOn = "mariadb-dump"
	dir := t.TempDir()

	err := h.run(t, flagEnv, bt.Staging, flagDir, dir)
	testutil.ErrorIs(t, err, errDocker)

	testutil.Equal(t, "removed", len(h.docker.Calls("rm --force --volumes")), 1)

	entries, err := os.ReadDir(dir)
	testutil.NoError(t, err)
	testutil.Equal(t, "empty again", len(entries), 0)

	created := filepath.Join(t.TempDir(), "new")
	h.docker.failOn = "search-replace"
	testutil.ErrorIs(t, h.run(t, flagEnv, bt.Staging, flagDir, created), errDocker)

	_, err = os.Stat(created)
	testutil.True(t, "made and removed", os.IsNotExist(err))
}

func TestCloneDatabaseNeverReady(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.docker.unready = 1 << 30

	err := h.run(t, flagEnv, bt.Staging, flagDir, filepath.Join(t.TempDir(), "x"))
	testutil.ErrorIs(t, err, clone.ErrDatabaseNotReady)
	testutil.Equal(t, "removed", len(h.docker.Calls("rm --force --volumes")), 1)
}

func TestCloneRefuses(t *testing.T) {
	t.Parallel()

	full := t.TempDir()
	testutil.WriteFile(t, full, "keep.txt", "mine")
	file := testutil.WriteFile(t, t.TempDir(), "file", "x")

	for name, c := range map[string]struct {
		args []string
		want error
	}{
		"dir not empty": {[]string{flagEnv, bt.Staging, flagDir, full}, clone.ErrDirNotEmpty},
		"dir is a file": {[]string{flagEnv, bt.Staging, flagDir, file}, clone.ErrNotDirectory},
		"source a file": {[]string{flagEnv, bt.Staging, flagDir, "x", "--source", file}, clone.ErrNotDirectory},
		"port":          {[]string{flagEnv, bt.Staging, flagDir, "x", "--port", "0"}, nil},
		"no env":        {[]string{flagDir, "x"}, cmdutil.ErrNoEnv},
		"no pod":        {[]string{flagEnv, bt.Development, flagDir, "x"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			if name == "no pod" {
				h.WriteSite(t, bt.Development, "blog", "image:\n  repository: r.example.com/blog\n  tag: x\n")
			}

			err := h.run(t, c.args...)
			if c.want != nil {
				testutil.ErrorIs(t, err, c.want)
			} else {
				testutil.Error(t, err, name)
			}

			testutil.Equal(t, "nothing started", len(h.docker.Calls("run")), 0)
		})
	}

	testutil.Equal(t, "kept", testutil.ReadFile(t, filepath.Join(full, "keep.txt")), "mine")
}

func TestCloneMultisite(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.WriteSite(t, bt.Staging, "blog", "image:\n  repository: r.example.com/blog\n  tag: x\n"+
		"wordpress:\n  configExtra: |\n    define('MULTISITE', true);\n")

	err := h.run(t, flagEnv, bt.Staging, flagDir, filepath.Join(t.TempDir(), "x"))
	testutil.ErrorIs(t, err, clone.ErrMultisite)
}

func mustFile(t *testing.T, k *kubetest.Fake, path string) string {
	t.Helper()

	data, ok := k.File(pod, path)
	testutil.True(t, "copied into the pod: "+path, ok)

	return string(data)
}

func mode(t *testing.T, path string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	testutil.NoError(t, err)
	testutil.Equal(t, "mode of "+path, info.Mode().Perm(), want)
}
