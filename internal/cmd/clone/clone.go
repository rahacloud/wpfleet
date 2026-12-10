// Package clone is wpfleet clone: it copies one site of one environment onto
// the developer's machine, as a directory that Docker Compose runs on
// localhost, with the personal data replaced unless asked not to. The
// database goes from the site's pod into a temporary MariaDB container,
// which cleans it and moves it to the local address, and only the cleaned
// dump is written to disk. The server does not run clone, so its logic lives
// here, as build's and copy's do.
package clone

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/backup"
	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	domain "github.com/rahacloud/wpfleet/internal/domain/backup"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/domain/localsite"
	"github.com/rahacloud/wpfleet/internal/infra/docker"
	"github.com/rahacloud/wpfleet/internal/infra/values"
	"github.com/rahacloud/wpfleet/internal/infra/wpcli"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Flags of clone.
const (
	flagDir              = "dir"
	flagSource           = "source"
	flagPort             = "port"
	flagSkipUploads      = "skip-uploads"
	flagKeepPersonalData = "keep-personal-data"
	flagYesProduction    = "yes-production"
)

// defaultPort is the local port without --port.
const defaultPort = 8080

// databaseWait is how long the temporary database may take to start.
const databaseWait = 2 * time.Minute

// production is the environment that, like a live one, keeps its personal
// data only with --yes-production.
const production = "production"

// valueTablePrefix is the site's table prefix in its values.
const valueTablePrefix = "database.tablePrefix"

// defaultTablePrefix is WordPress's prefix, and the chart's default.
const defaultTablePrefix = "wp_"

// ErrProduction is returned for --keep-personal-data from a live
// environment without --yes-production.
var ErrProduction = errors.New(
	"copying a live environment's personal data onto this machine needs --yes-production")

// ErrDirNotEmpty is returned when --dir exists and holds something.
var ErrDirNotEmpty = errors.New("--dir exists and is not empty")

// ErrNotDirectory is returned when --dir or --source is not a directory.
var ErrNotDirectory = errors.New("not a directory")

// ErrMultisite is returned for a multisite, which WordPress cannot serve on
// a host with a port, as localhost:<port> is.
var ErrMultisite = errors.New("a multisite cannot be cloned: WordPress multisite does not run on a host with a port")

// ErrNoImage is returned for a site whose values name no image.
var ErrNoImage = errors.New("the site's values name no image.repository and image.tag")

// Deps are what clone reaches outside the process. Command uses the real
// ones; tests put fakes in their place.
type Deps struct {
	// Open selects one environment of a loaded fleet.
	Open func(f *cmdutil.Fleet, env string) (*cmdutil.Env, error)
	// Phar returns the local wp-cli.phar, verified as wpfleet.yaml says.
	Phar func(ctx context.Context, f *cmdutil.Fleet) (string, error)
	// Docker runs the docker CLI.
	Docker docker.Runner
	// Random makes the local passwords and salts.
	Random io.Reader
	// Poll is how often the temporary database is checked while it starts,
	// and Wait how long it may take.
	Poll, Wait time.Duration
}

// DefaultDeps are the real dependencies.
func DefaultDeps() Deps {
	return Deps{
		Open: (*cmdutil.Fleet).Open,
		Phar: func(ctx context.Context, f *cmdutil.Fleet) (string, error) {
			return wpcli.Ensure(ctx, wpcli.Source{
				URL:             f.Config.WPCLI.URL,
				SHA512:          f.Config.WPCLI.SHA512,
				AllowUnverified: f.Config.WPCLI.AllowUnverified,
			})
		},
		Docker: docker.CLI{Binary: ""},
		Random: rand.Reader,
		Poll:   time.Second,
		Wait:   databaseWait,
	}
}

// Command is wpfleet clone.
func Command() *cli.Command {
	return NewCommand(DefaultDeps())
}

// NewCommand is wpfleet clone with the given dependencies.
func NewCommand(d Deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "clone",
		Usage: "copy a site of --env onto this machine, to run on localhost with Docker Compose",
		Description: "Copies the database from a running pod of the site into a temporary MariaDB container " +
			"(clone.database in wpfleet.yaml), replaces the personal data unless --keep-personal-data, moves the " +
			"site to http://localhost:<port> with wp-cli search-replace and the page builder fix-up, and writes " +
			"database.sql, uploads/, compose.yaml and README.md into --dir. The raw database never touches the " +
			"disk: only the cleaned dump is written. Needs a local Docker daemon. Every user's password becomes " +
			"one new password, printed at the end; it exists only in the copy.",
		Arguments: backup.SiteArgument(),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagDir, Usage: "the directory to write the copy into; missing or empty", Required: true},
			&cli.StringFlag{
				Name:  flagSource,
				Usage: "the site's code tree, mounted into build.base instead of running the site's image",
			},
			&cli.IntFlag{Name: flagPort, Usage: "the port on 127.0.0.1 that serves the copy", Value: defaultPort},
			&cli.BoolFlag{Name: flagSkipUploads, Usage: "copy the database only, not the uploads"},
			&cli.BoolFlag{
				Name:  flagKeepPersonalData,
				Usage: "keep users' and customers' personal data as the environment has it",
			},
			&cli.BoolFlag{
				Name:  flagYesProduction,
				Usage: "allow --keep-personal-data from a live environment or production",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return run(ctx, cmd, d)
		},
	}
}

// request is what the flags ask for, checked.
type request struct {
	site         string
	env          string
	dir          string
	source       string
	port         int
	uploads      bool
	anonymize    bool
	productionOK bool
}

// Result is what clone prints.
type Result struct {
	// Site and Env say what was copied.
	Site string `json:"site"`
	Env  string `json:"env"`
	// Dir is the copy's directory.
	Dir string `json:"dir"`
	// URL is where the copy answers once started.
	URL string `json:"url"`
	// Start is the command that starts it.
	Start string `json:"start"`
	// Anonymized says that the personal data was replaced.
	Anonymized bool `json:"anonymized"`
	// Password is every user's password in the copy, when it was
	// anonymized. It is the one secret clone prints: it was made for the
	// copy and opens nothing else.
	Password string `json:"password,omitempty"`
	// Uploads are the files copied into uploads/, and their size.
	Uploads int   `json:"uploads"`
	Bytes   int64 `json:"bytes"`
}

// parseRequest reads and checks the flags, before anything is contacted.
func parseRequest(cmd *cli.Command) (request, error) {
	site, err := backup.SiteArg(cmd)
	if err != nil {
		return request{}, err
	}

	env := cmd.String(cmdutil.FlagEnv)
	if env == "" {
		return request{}, cmdutil.ErrNoEnv
	}

	port := cmd.Int(flagPort)

	err = localsite.ValidatePort(port)
	if err != nil {
		return request{}, fmt.Errorf("--port: %w", err)
	}

	dir, err := filepath.Abs(cmd.String(flagDir))
	if err != nil {
		return request{}, fmt.Errorf("--dir: %w", err)
	}

	err = checkEmpty(dir)
	if err != nil {
		return request{}, err
	}

	source := cmd.String(flagSource)
	if source != "" {
		source, err = checkSource(source)
		if err != nil {
			return request{}, err
		}
	}

	return request{
		site:         site,
		env:          env,
		dir:          dir,
		source:       source,
		port:         port,
		uploads:      !cmd.Bool(flagSkipUploads),
		anonymize:    !cmd.Bool(flagKeepPersonalData),
		productionOK: cmd.Bool(flagYesProduction),
	}, nil
}

// checkEmpty fails when dir exists and is not an empty directory.
func checkEmpty(dir string) error {
	entries, err := os.ReadDir(dir)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		info, serr := os.Stat(dir)
		if serr == nil && !info.IsDir() {
			return fmt.Errorf("--dir %s: %w", dir, ErrNotDirectory)
		}

		return fmt.Errorf("--dir: %w", err)
	case len(entries) > 0:
		return fmt.Errorf("%w: %s", ErrDirNotEmpty, dir)
	}

	return nil
}

// checkSource returns the code tree's absolute path, which must be a
// directory.
func checkSource(source string) (string, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return "", fmt.Errorf("--source: %w", err)
	}

	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("--source: %w", err)
	}

	if !info.IsDir() {
		return "", fmt.Errorf("--source %s: %w", abs, ErrNotDirectory)
	}

	return abs, nil
}

// live reports whether the environment is the one visitors see: live in
// wpfleet.yaml, or named production.
func live(f *cmdutil.Fleet, env string) bool {
	if env == production {
		return true
	}

	for _, e := range f.Config.Environments {
		if e.Name == env {
			return e.Live
		}
	}

	return false
}

// site is the site to copy, as its values over the chart's defaults give it.
type site struct {
	env    *cmdutil.Env
	site   fleet.Site
	host   string
	url    string
	image  string
	prefix string
}

// resolve finds the site in its environment and refuses one clone cannot
// copy.
func resolve(f *cmdutil.Fleet, d Deps, req request) (site, error) {
	if !req.anonymize && live(f, req.env) && !req.productionOK {
		return site{}, ErrProduction
	}

	env, err := d.Open(f, req.env)
	if err != nil {
		return site{}, err
	}

	s, err := env.Site(req.site)
	if err != nil {
		return site{}, err
	}

	v, err := env.ChartValues(s)
	if err != nil {
		return site{}, err
	}

	out, err := describe(v)
	if err != nil {
		return site{}, fmt.Errorf("%s in %s: %w", s.Name, req.env, err)
	}

	out.env, out.site = env, s

	return out, nil
}

// describe reads the host, URL, image and table prefix from a site's values
// over the chart's defaults, and refuses a multisite.
func describe(v values.Values) (site, error) {
	if domain.Multisite(v) {
		return site{}, ErrMultisite
	}

	host, err := fleet.Host(v)
	if err != nil {
		return site{}, err
	}

	u, err := ops.SiteURL(v)
	if err != nil {
		return site{}, err
	}

	image := fleet.Image(v)
	if image.Repository == "" || image.Tag == "" {
		return site{}, ErrNoImage
	}

	prefix := cmp.Or(v.String(valueTablePrefix), defaultTablePrefix)

	//nolint:exhaustruct_v5 // resolve sets the environment and the site
	return site{host: host, url: u, image: image.String(), prefix: prefix}, nil
}

// run is clone's action.
func run(ctx context.Context, cmd *cli.Command, d Deps) error {
	format, err := cmdutil.ParseFormat(cmd.String(cmdutil.FlagOutput))
	if err != nil {
		return err
	}

	req, err := parseRequest(cmd)
	if err != nil {
		return err
	}

	f, err := cmdutil.LoadFleet(cmd)
	if err != nil {
		return err
	}

	s, err := resolve(f, d, req)
	if err != nil {
		return err
	}

	pod, err := s.env.Kube.RunningPod(ctx, s.site.Name)
	if err != nil {
		return err
	}

	phar, err := d.Phar(ctx, f)
	if err != nil {
		return err
	}

	c := &cloner{
		d:      d,
		req:    req,
		site:   s,
		pod:    pod.Name,
		phar:   phar,
		dbImg:  f.Config.Clone.Database,
		base:   f.Config.Build.Base,
		errw:   cmd.Root().ErrWriter,
		docker: docker.NewContainers(d.Docker, cmd.Root().ErrWriter),
		work:   "",
		db:     "",
		root:   "",
	}

	result, err := c.clone(ctx)
	if err != nil {
		return err
	}

	return write(cmd.Root().Writer, format, result)
}
