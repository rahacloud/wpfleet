package clone

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/rahacloud/wpfleet/internal/domain/anonymize"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/domain/localsite"
	"github.com/rahacloud/wpfleet/internal/infra/assets"
	"github.com/rahacloud/wpfleet/internal/infra/docker"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/untar"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Paths in the site's pod.
const (
	// DumpRemote is where the database dump is copied in the pod.
	DumpRemote = "/tmp/wpfleet-" + assets.DBDumpName
	// UploadsPath is the uploads directory the chart mounts.
	UploadsPath = "/var/www/html/wp-content/uploads"
)

// Paths in the wp-cli container, which runs build.base: WordPress's core
// is in /usr/src/wordpress, where the image's entrypoint copies it from.
const (
	cliWordPress = "/usr/src/wordpress"
	cliPhar      = "/opt/wpfleet/wp-cli.phar"
	cliRehost    = "/opt/wpfleet/" + assets.RehostExtraName
)

// Files in the private work directory.
const (
	dbEnvFile     = "db.env"
	clientEnvFile = "client.env"
	cliConfigFile = "wp-config.php"
)

// The temporary database: the database's name, where it answers inside its
// network namespace, and the length of its root password.
const (
	tmpDatabase   = localsite.DatabaseName
	tmpHost       = "127.0.0.1"
	passwordChars = 32
	// LocalPasswordLength is the length of the users' local password.
	LocalPasswordLength = 24
	nameSuffixBytes     = 4
)

// Modes of what clone writes.
const (
	privateFile = 0o600
	privateDir  = 0o700
	publicFile  = 0o644
	publicDir   = 0o755
)

// cleanupTimeout bounds the removal of the temporary database after the
// command was cancelled.
const cleanupTimeout = time.Minute

// ErrDatabaseNotReady is returned when the temporary database does not start
// in time.
var ErrDatabaseNotReady = errors.New("the temporary database did not start in time")

// errStopped ends a stream whose reader stopped before its end.
var errStopped = errors.New("the reader stopped")

// cloner makes one copy.
type cloner struct {
	d      Deps
	req    request
	site   site
	pod    string
	phar   string
	dbImg  string
	base   string
	errw   io.Writer
	docker *docker.Containers

	work string // the private work directory
	db   string // the temporary database container
	root string // its root password
}

// say prints a line of progress on stderr.
func (c *cloner) sayf(format string, args ...any) {
	_, _ = fmt.Fprintf(c.errw, format+"\n", args...)
}

// clone makes the copy and removes what it made when it fails.
func (c *cloner) clone(ctx context.Context) (Result, error) {
	created, err := prepareDir(c.req.dir)
	if err != nil {
		return Result{}, err
	}

	result, err := c.make(ctx)
	if err != nil {
		removeDir(c.req.dir, created)

		return Result{}, err
	}

	return result, nil
}

// make runs every step: the database through the temporary container, then
// the uploads, then the files around them.
func (c *cloner) make(ctx context.Context) (Result, error) {
	work, err := os.MkdirTemp("", "wpfleet-clone-")
	if err != nil {
		return Result{}, fmt.Errorf("making a work directory: %w", err)
	}

	c.work = work

	defer func() { _ = os.RemoveAll(work) }()

	password, err := c.database(ctx)
	if err != nil {
		return Result{}, err
	}

	stats := untar.Stats{Files: 0, Bytes: 0, Skipped: 0}

	uploads := filepath.Join(c.req.dir, localsite.UploadsDir)

	// The web server's user in the container reads the uploads.
	err = os.Mkdir(uploads, publicDir) //nolint:gosec // the web server in the container reads it
	if err != nil {
		return Result{}, fmt.Errorf("making %s: %w", uploads, err)
	}

	if c.req.uploads {
		stats, err = c.copyUploads(ctx, uploads)
		if err != nil {
			return Result{}, err
		}
	}

	err = c.writeFiles()
	if err != nil {
		return Result{}, err
	}

	return Result{
		Site:       c.site.site.Name,
		Env:        c.req.env,
		Dir:        c.req.dir,
		URL:        localsite.URL(c.req.port),
		Start:      "docker compose -f " + filepath.Join(c.req.dir, localsite.ComposeFile) + " up",
		Anonymized: c.req.anonymize,
		Password:   password,
		Uploads:    stats.Files,
		Bytes:      stats.Bytes,
	}, nil
}

// database copies the site's database into a temporary container, cleans
// it, and writes the dump. It returns the users' local password when the
// personal data was replaced. The container goes away on every path out,
// a cancelled context included.
func (c *cloner) database(ctx context.Context) (string, error) {
	err := c.startDatabase(ctx)

	defer c.removeDatabase(ctx)

	if err != nil {
		return "", err
	}

	err = c.importDatabase(ctx)
	if err != nil {
		return "", err
	}

	password := ""

	if c.req.anonymize {
		password, err = c.anonymize(ctx)
		if err != nil {
			return "", err
		}
	}

	err = c.rehost(ctx)
	if err != nil {
		return "", err
	}

	err = c.export(ctx)
	if err != nil {
		return "", err
	}

	return password, nil
}

// startDatabase starts the temporary MariaDB with no network and its data in
// memory, so the raw database never reaches the disk, and waits until it
// answers over TCP, which it does only once its own initialisation is done.
func (c *cloner) startDatabase(ctx context.Context) error {
	root, err := ops.RandomString(c.d.Random, fleet.PasswordAlphabet, passwordChars)
	if err != nil {
		return err
	}

	c.root = root

	err = c.writeWork(dbEnvFile, "MARIADB_ROOT_PASSWORD="+root+"\nMARIADB_DATABASE="+tmpDatabase+"\n")
	if err != nil {
		return err
	}

	err = c.writeWork(clientEnvFile, "MYSQL_PWD="+root+"\n")
	if err != nil {
		return err
	}

	suffix := make([]byte, nameSuffixBytes)

	_, err = io.ReadFull(c.d.Random, suffix)
	if err != nil {
		return fmt.Errorf("reading random bytes: %w", err)
	}

	name := "wpfleet-clone-" + c.site.site.Name + "-" + hex.EncodeToString(suffix)

	c.sayf("Starting a temporary database (%s).", c.dbImg)

	err = c.docker.Start(ctx, docker.Container{
		Name:       name,
		Image:      c.dbImg,
		Network:    "none",
		EnvFile:    filepath.Join(c.work, dbEnvFile),
		Mounts:     nil,
		Tmpfs:      []string{"/var/lib/mysql"},
		Entrypoint: "",
		Args:       nil,
	})
	// A failed start may still have made the container.
	c.db = name

	if err != nil {
		return fmt.Errorf("starting the temporary database: %w", err)
	}

	return c.waitDatabase(ctx)
}

// waitDatabase polls the image's health check until it passes.
func (c *cloner) waitDatabase(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.d.Wait)
	defer cancel()

	for {
		err := c.docker.Exec(ctx, c.db, "", nil, io.Discard, io.Discard,
			"healthcheck.sh", "--connect", "--innodb_initialized")
		if err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("%w (%s): %w", ErrDatabaseNotReady, c.d.Wait, err)
			}

			return fmt.Errorf("waiting for the temporary database: %w", ctx.Err())
		case <-time.After(c.d.Poll):
		}
	}
}

// removeDatabase removes the temporary database, even when ctx was
// cancelled, and only warns when it cannot.
func (c *cloner) removeDatabase(ctx context.Context) {
	if c.db == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()

	err := c.docker.Remove(ctx, c.db)
	if err != nil {
		slog.WarnContext(ctx, "the temporary database is left behind; remove it with docker rm -f",
			"container", c.db, "err", err)

		return
	}

	c.db = ""
}

// client is the mariadb client in the temporary database, as root over TCP.
func (c *cloner) client(args ...string) []string {
	return append([]string{"mariadb", "--protocol=tcp", "-h" + tmpHost, "-uroot", "--skip-ssl"}, args...)
}

// importDatabase streams the site's database from the pod into the
// temporary one: the dump script writes SQL on the exec's stdout, and the
// mariadb client reads it on docker exec's stdin.
func (c *cloner) importDatabase(ctx context.Context) error {
	local, cleanup, err := assets.WriteTemp(assets.DBDumpName, assets.DBDump)
	if err != nil {
		return err
	}

	defer cleanup()

	err = c.site.env.Kube.CopyFile(ctx, c.pod, local, DumpRemote)
	if err != nil {
		return err
	}

	c.sayf("Copying the database of %s from %s.", c.site.site.Name, c.pod)

	var podErr strings.Builder

	pr, pw := io.Pipe()
	done := make(chan error, 1)

	go func() {
		err := c.site.env.Kube.Exec(ctx, c.pod, kube.WordPressContainer,
			[]string{"php", "-d", "display_errors=stderr", DumpRemote}, nil, pw, &podErr)
		_ = pw.CloseWithError(err) // always nil
		done <- err
	}()

	counter := &countingReader{r: pr, n: 0}

	loadErr := c.docker.Exec(ctx, c.db, filepath.Join(c.work, clientEnvFile), counter, io.Discard, c.errw,
		c.client("--binary-mode", tmpDatabase)...)
	// Unblock the dump when the client stopped reading before the end.
	_ = pr.CloseWithError(errStopped) // always nil

	dumpErr := <-done

	if dumpErr != nil {
		if msg := strings.TrimSpace(podErr.String()); msg != "" {
			dumpErr = fmt.Errorf("%w: %s", dumpErr, msg)
		}

		return fmt.Errorf("dumping the database in %s: %w", c.pod, dumpErr)
	}

	if loadErr != nil {
		return fmt.Errorf("loading the database: %w", loadErr)
	}

	if msg := strings.TrimSpace(podErr.String()); msg != "" {
		c.sayf("%s", msg)
	}

	c.sayf("Copied %s of SQL.", size(counter.n))

	return nil
}

// anonymize replaces the personal data and returns the password every user
// now has.
func (c *cloner) anonymize(ctx context.Context) (string, error) {
	var columns strings.Builder

	err := c.docker.Exec(ctx, c.db, filepath.Join(c.work, clientEnvFile), nil, &columns, c.errw,
		c.client("--batch", "--skip-column-names", "-e",
			"SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = '"+
				tmpDatabase+"' ORDER BY TABLE_NAME, ORDINAL_POSITION")...)
	if err != nil {
		return "", fmt.Errorf("reading the database's tables: %w", err)
	}

	password, err := ops.RandomString(c.d.Random, fleet.PasswordAlphabet, LocalPasswordLength)
	if err != nil {
		return "", err
	}

	// WordPress checks a bcrypt hash with password_verify, both before 6.8
	// (through phpass's crypt fallback) and after.
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hashing the local password: %w", err)
	}

	script, err := anonymize.SQL(anonymize.ParseSchema(columns.String()),
		anonymize.Options{Prefix: c.site.prefix, PasswordHash: string(hash)})
	if err != nil {
		return "", err
	}

	c.sayf("Replacing personal data.")

	err = c.docker.Exec(ctx, c.db, filepath.Join(c.work, clientEnvFile), strings.NewReader(script), io.Discard,
		c.errw, c.client(tmpDatabase)...)
	if err != nil {
		return "", fmt.Errorf("replacing personal data: %w", err)
	}

	return password, nil
}

// rehost moves the database from the site's address to the local one with
// wp-cli, in a container of build.base beside the temporary database: first
// the URL, so https becomes http, then the bare host, which catches what
// is left (protocol-relative and escaped URLs), each by search-replace and
// the page builder fix-up. Plugins and themes stay unloaded: their code is
// not in build.base, and nothing here needs them.
func (c *cloner) rehost(ctx context.Context) error {
	config, err := localsite.CLIConfig(tmpHost, c.root, c.site.prefix)
	if err != nil {
		return err
	}

	err = c.writeWork(cliConfigFile, string(config))
	if err != nil {
		return err
	}

	err = c.writeWork(assets.RehostExtraName, string(assets.RehostExtra))
	if err != nil {
		return err
	}

	c.sayf("Moving %s to %s.", c.site.url, localsite.URL(c.req.port))

	for _, pair := range [][2]string{
		{c.site.url, localsite.URL(c.req.port)},
		{c.site.host, localsite.Host(c.req.port)},
	} {
		err = c.wp(ctx, "search-replace", pair[0], pair[1],
			"--all-tables-with-prefix", "--skip-columns=guid", "--precise", "--report-changed-only")
		if err != nil {
			return err
		}

		err = c.wp(ctx, "eval-file", cliRehost, pair[0], pair[1])
		if err != nil {
			return err
		}
	}

	return nil
}

// wp runs wp-cli on the temporary database. Its output is progress.
func (c *cloner) wp(ctx context.Context, args ...string) error {
	cmd := append([]string{
		cliPhar, "--allow-root", "--path=" + cliWordPress, "--skip-plugins", "--skip-themes",
	}, args...)

	err := c.docker.Run(ctx, docker.Container{
		Name:    "",
		Image:   c.base,
		Network: "container:" + c.db,
		EnvFile: "",
		Mounts: []docker.Mount{
			{Source: c.phar, Target: cliPhar, ReadOnly: true},
			{Source: filepath.Join(c.work, cliConfigFile), Target: cliWordPress + "/wp-config.php", ReadOnly: true},
			{Source: filepath.Join(c.work, assets.RehostExtraName), Target: cliRehost, ReadOnly: true},
		},
		Tmpfs:      nil,
		Entrypoint: "php",
		Args:       cmd,
	}, c.errw, c.errw)
	if err != nil {
		return fmt.Errorf("wp %s: %w", args[0], err)
	}

	return nil
}

// export writes the cleaned database to database.sql, mode 0600.
func (c *cloner) export(ctx context.Context) error {
	path := filepath.Join(c.req.dir, localsite.DumpFile)

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFile) //nolint:gosec // the path is --dir's
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	err = c.docker.Exec(ctx, c.db, filepath.Join(c.work, clientEnvFile), nil, f, c.errw,
		"mariadb-dump", "--protocol=tcp", "-h"+tmpHost, "-uroot", "--skip-ssl", "--single-transaction",
		"--default-character-set=utf8mb4", tmpDatabase)

	err = errors.Join(err, f.Close())
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	c.sayf("Wrote %s.", path)

	return nil
}

// copyUploads streams the uploads from the pod into dir, extracting them
// safely as they come.
func (c *cloner) copyUploads(ctx context.Context, dir string) (untar.Stats, error) {
	c.sayf("Copying the uploads of %s.", c.site.site.Name)

	var podErr strings.Builder

	pr, pw := io.Pipe()
	done := make(chan error, 1)

	go func() {
		err := c.site.env.Kube.Exec(ctx, c.pod, kube.WordPressContainer,
			[]string{"tar", "-C", UploadsPath, "--exclude=./lost+found", "-cf", "-", "."}, nil, pw, &podErr)
		_ = pw.CloseWithError(err) // always nil
		done <- err
	}()

	stats, extractErr := untar.Extract(pr, dir)
	if extractErr == nil {
		// tar pads the archive past its end marker, where the reader
		// stops; read the padding so that tar can finish writing.
		_, extractErr = io.Copy(io.Discard, pr)
		if extractErr != nil {
			extractErr = fmt.Errorf("reading the uploads: %w", extractErr)
		}
	}

	_ = pr.CloseWithError(errStopped) // always nil

	tarErr := <-done

	if tarErr != nil {
		if msg := strings.TrimSpace(podErr.String()); msg != "" {
			tarErr = fmt.Errorf("%w: %s", tarErr, msg)
		}

		return stats, fmt.Errorf("reading the uploads in %s: %w", c.pod, tarErr)
	}

	if extractErr != nil {
		return stats, extractErr
	}

	c.sayf("Copied %d files, %s.", stats.Files, size(stats.Bytes))

	return stats, nil
}

// writeFiles writes compose.yaml, with the local secrets and so mode 0600,
// and README.md.
func (c *cloner) writeFiles() error {
	secrets, err := ops.NewSiteSecrets(c.d.Random)
	if err != nil {
		return err
	}

	image := c.site.image
	if c.req.source != "" {
		image = c.base

		_, err := os.Stat(filepath.Join(c.req.source, "wp-config.php"))
		if err == nil {
			c.sayf("Warning: %s has a wp-config.php, which WordPress uses instead of the database and salts "+
				"in %s; point it at the db service or remove it.", c.req.source, localsite.ComposeFile)
		}
	}

	spec := localsite.Spec{
		Site:             c.site.site.Name,
		Env:              c.req.env,
		Image:            image,
		Source:           c.req.source,
		DatabaseImage:    c.dbImg,
		Port:             c.req.port,
		TablePrefix:      c.site.prefix,
		DatabasePassword: secrets.Password,
		Salts:            secrets.Salts,
		Anonymized:       c.req.anonymize,
		Uploads:          c.req.uploads,
	}

	compose, err := localsite.Compose(spec)
	if err != nil {
		return err
	}

	err = createFile(filepath.Join(c.req.dir, localsite.ComposeFile), compose, privateFile)
	if err != nil {
		return err
	}

	return createFile(filepath.Join(c.req.dir, localsite.ReadmeFile), localsite.Readme(spec), publicFile)
}

// writeWork writes a file of the private work directory.
func (c *cloner) writeWork(name, content string) error {
	return createFile(filepath.Join(c.work, name), []byte(content), privateFile)
}

// createFile writes a new file with mode.
func createFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // clone's own paths
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	_, err = f.Write(data)

	err = errors.Join(err, f.Close())
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	return nil
}

// prepareDir makes dir when it is missing and reports whether it did.
func prepareDir(dir string) (bool, error) {
	err := os.Mkdir(dir, privateDir)

	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrExist):
		return false, nil
	default:
		return false, fmt.Errorf("making %s: %w", dir, err)
	}
}

// removeDir removes what a failed clone wrote: dir itself when clone made
// it, else everything in it, since it was empty.
func removeDir(dir string, created bool) {
	if created {
		_ = os.RemoveAll(dir)

		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// countingReader counts what passes through it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)

	return n, err //nolint:wrapcheck // a reader passes its source's errors on, io.EOF included
}

// size writes a byte count for people.
func size(n int64) string {
	const unit = 1024

	if n < unit {
		return fmt.Sprintf("%d B", n)
	}

	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
