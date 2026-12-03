// Package maint is the wpfleet maint command group: maintenance of a site's
// WordPress with wp-cli in its pod, through the same wp-cli code as wpfleet
// admin. It shows whether a site's database needs an update and runs it,
// flushes the object cache and rewrite rules, lists the installed plugins
// and turns them on or off, switches maintenance mode and the site's
// visibility to search engines, and lists and runs its WP-Cron events. A
// plugin's code stays in the image: nothing here installs, updates or
// deletes one.
package maint

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Flag and argument names of the commands.
const (
	flagAll      = "all"
	flagNoBackup = "no-backup"
	argSite      = "site"
	argPlugin    = "plugin"
)

// ErrNoSite is returned when a command gets no site.
var ErrNoSite = errors.New("name a site")

// ErrNoPlugin is returned when a plugin command gets no plugin.
var ErrNoPlugin = errors.New("name a plugin")

// deps are what the commands reach the outside through, so that a test can
// replace them.
type deps struct {
	// connect returns the pods and wp-cli to use; nil uses the
	// environment's cluster and a wp-cli runner on it.
	connect func(ctx context.Context, env *cmdutil.Env) (kube.Pods, ops.WP, error)
	// backup takes the safety backup before update-db; nil is ops.SafetyBackup.
	backup func(ctx context.Context, env *cmdutil.Env, site fleet.Site, progress ops.Progress) (ops.BackupRun, error)
}

// Command is wpfleet maint.
func Command() *cli.Command {
	return newCommand(deps{connect: nil, backup: nil})
}

func newCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name: "maint",
		Usage: "maintain a site's WordPress with wp-cli: database update, cache flush, plugins, " +
			"maintenance mode, search engines, WP-Cron",
		Commands: []*cli.Command{
			statusCommand(d),
			updateDBCommand(d),
			flushCommand(d),
			pluginCommand(d),
			modeCommand(d),
			searchCommand(d),
			cronCommand(d),
		},
	}
}

// siteArgument is the site argument of the commands on one site.
func siteArgument() []cli.Argument {
	//nolint:exhaustruct_v5 // urfave/cli arguments are configured by their set fields
	return []cli.Argument{&cli.StringArg{Name: argSite, UsageText: "<site>"}}
}

// target is one site of the environment of --env, with the options that
// reach its pod.
type target struct {
	env  *cmdutil.Env
	site fleet.Site
	opts ops.MaintainOptions
}

// target opens the environment of --env and the site named by the site
// argument.
func (d deps) target(ctx context.Context, cmd *cli.Command) (target, error) {
	name := cmd.StringArg(argSite)
	if name == "" {
		return target{}, ErrNoSite
	}

	env, err := cmdutil.OpenEnv(cmd)
	if err != nil {
		return target{}, err
	}

	site, err := env.Site(name)
	if err != nil {
		return target{}, err
	}

	opts, err := d.options(ctx, env)
	if err != nil {
		return target{}, err
	}

	return target{env: env, site: site, opts: opts}, nil
}

// options are the maintenance options of env: the test's connection, or
// the environment's own.
func (d deps) options(ctx context.Context, env *cmdutil.Env) (ops.MaintainOptions, error) {
	opts := ops.MaintainOptions{Pods: nil, WP: nil}
	if d.connect == nil {
		return opts, nil
	}

	var err error

	opts.Pods, opts.WP, err = d.connect(ctx, env)

	return opts, err
}

// StatusRow is one site's database state.
type StatusRow struct {
	// Site and Env name the site.
	Site string `json:"site"`
	Env  string `json:"env"`
	// Database is the database's version, on a multisite the lower of the
	// main site's and the network's; Required is the code's.
	Database int `json:"database"`
	Required int `json:"required"`
	// NeedsUpdate says the database is older than the code.
	NeedsUpdate bool `json:"needsUpdate"`
	// Multisite says the site is a multisite network.
	Multisite bool `json:"multisite"`
	// Error is why the state could not be read.
	Error string `json:"error,omitempty"`
}

func statusCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "status",
		Usage:     "show whether each site's database needs an update",
		ArgsUsage: "<site>... | --all",
		Flags: []cli.Flag{
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.BoolFlag{Name: flagAll, Aliases: []string{"a"}, Usage: "every site of the environment"},
		},
		Action: d.status,
	}
}

// status reads the database state of every selected site; a site that
// cannot be read shows its error, and the command then fails naming it.
func (d deps) status(ctx context.Context, cmd *cli.Command) error {
	env, err := cmdutil.OpenEnv(cmd)
	if err != nil {
		return err
	}

	sites, err := env.SelectSites(cmd.Args().Slice(), cmd.Bool(flagAll))
	if err != nil {
		return err
	}

	opts, err := d.options(ctx, env)
	if err != nil {
		return err
	}

	rows := make([]StatusRow, 0, len(sites))

	var failed []string

	for _, site := range sites {
		row := StatusRow{Site: site.Name, Env: env.Env.Name, Database: 0, Required: 0, NeedsUpdate: false,
			Multisite: false, Error: ""}

		s, err := ops.ReadDatabaseStatus(ctx, env, site, opts)
		if err != nil {
			row.Error = err.Error()
			failed = append(failed, site.Name)
		} else {
			row.Database, row.Required, row.NeedsUpdate, row.Multisite = s.Lowest(), s.Required, s.NeedsUpdate(), s.Multisite
		}

		rows = append(rows, row)
	}

	err = cmdutil.Print(cmd, rows,
		cmdutil.Column[StatusRow]{Header: "site", Value: func(r StatusRow) string { return r.Site }},
		cmdutil.Column[StatusRow]{Header: "env", Value: func(r StatusRow) string { return r.Env }},
		cmdutil.Column[StatusRow]{Header: "database", Value: func(r StatusRow) string { return version(r.Database, r) }},
		cmdutil.Column[StatusRow]{Header: "required", Value: func(r StatusRow) string { return version(r.Required, r) }},
		cmdutil.Column[StatusRow]{Header: "update", Value: needsUpdate},
		cmdutil.Column[StatusRow]{Header: "error", Value: func(r StatusRow) string { return r.Error }},
	)
	if err != nil {
		return err
	}

	if len(failed) > 0 {
		return fmt.Errorf("%w: %v", ops.ErrSitesFailed, failed)
	}

	return nil
}

// version writes a version of a row, empty when the row could not be read.
func version(n int, r StatusRow) string {
	if r.Error != "" {
		return ""
	}

	return strconv.Itoa(n)
}

// needsUpdate says in a word whether a row's database needs an update.
func needsUpdate(r StatusRow) string {
	switch {
	case r.Error != "":
		return "unknown"
	case r.NeedsUpdate:
		return "needed"
	default:
		return "no"
	}
}

func updateDBCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "update-db",
		Usage: "run WordPress's database update (wp core update-db), after a backup when the fleet has a bucket",
		Description: "Takes a backup through the site's backup CronJob first when the fleet has a backup bucket " +
			"and the site's backups are on, unless --no-backup; a failed backup stops the update. " +
			"A database that needs no update is left alone, with no backup. " +
			"On a multisite the update runs for the whole network.",
		Arguments: siteArgument(),
		Flags: []cli.Flag{
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.BoolFlag{Name: flagNoBackup, Usage: "do not take a backup first"},
		},
		Action: d.updateDB,
	}
}

// updateDB checks that the database needs an update, takes the safety
// backup when it can and was not turned off, then updates the database. A
// database already up to date gets no backup: it would cost a backup run
// and hold the site for nothing.
func (d deps) updateDB(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	progress := cmdutil.ProgressTo(cmd)
	errw := cmd.Root().ErrWriter

	before, err := ops.ReadDatabaseStatus(ctx, t.env, t.site, t.opts)
	if err != nil {
		return err
	}

	if !before.NeedsUpdate() {
		_, _ = fmt.Fprintf(errw, "The database of %s in %s was already at version %d.\n",
			t.site.Name, t.env.Env.Name, before.Lowest())

		return nil
	}

	if !cmd.Bool(flagNoBackup) {
		err = d.safetyBackup(ctx, cmd, t, progress)
		if err != nil {
			return err
		}
	}

	res, err := ops.UpdateDatabase(ctx, t.env, t.site, t.opts, progress)
	if err != nil {
		return err
	}

	switch {
	case !res.Updated:
		_, _ = fmt.Fprintf(errw, "The database of %s in %s was already at version %d.\n", t.site.Name, t.env.Env.Name, res.To)
	case res.Network:
		_, _ = fmt.Fprintf(errw, "Updated the database of every site of %s in %s from version %d to %d.\n",
			t.site.Name, t.env.Env.Name, res.From, res.To)
	default:
		_, _ = fmt.Fprintf(errw, "Updated the database of %s in %s from version %d to %d.\n",
			t.site.Name, t.env.Env.Name, res.From, res.To)
	}

	return nil
}

// safetyBackup takes the backup before an update when one can be taken,
// and says so on stderr when none can.
func (d deps) safetyBackup(ctx context.Context, cmd *cli.Command, t target, progress ops.Progress) error {
	ok, err := ops.SafetyBackupAvailable(t.env, t.site)
	if err != nil {
		return err
	}

	if !ok {
		_, _ = fmt.Fprintln(cmd.Root().ErrWriter,
			"No backup bucket or the site's backups are off; updating without a backup.")

		return nil
	}

	backup := d.backup
	if backup == nil {
		backup = func(ctx context.Context, env *cmdutil.Env, site fleet.Site, progress ops.Progress) (ops.BackupRun, error) {
			return ops.SafetyBackup(ctx, env, site, ops.BackupOptions{Now: nil, Poll: 0, Getenv: os.Getenv}, progress)
		}
	}

	_, err = backup(ctx, t.env, t.site, progress)
	if err != nil {
		return fmt.Errorf("the backup before the update failed, so the database was not touched: %w", err)
	}

	return nil
}

func flushCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "flush",
		Usage:     "flush the site's object cache and rewrite rules (wp cache flush, wp rewrite flush)",
		Arguments: siteArgument(),
		Action:    d.flush,
	}
}

func (d deps) flush(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	return ops.Flush(ctx, t.env, t.site, t.opts, cmdutil.ProgressTo(cmd))
}
