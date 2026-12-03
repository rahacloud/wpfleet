// Package rollback is the rollback command: it puts a site's file back as
// an earlier commit held it, keeping the site's secrets as they are now. It
// does not commit or deploy.
package rollback

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Flag and argument names of the command.
const (
	flagTo     = "to"
	flagDryRun = "dry-run"
	argSite    = "site"
)

// ErrNoSite is returned when the command gets no site.
var ErrNoSite = errors.New("name a site: wpfleet rollback <site> --to <revision>")

// Result is the rollback as the command prints it.
type Result = ops.Rollback

// Command is wpfleet rollback.
func Command() *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "rollback",
		Usage:     "put a site's file back as an earlier commit held it, keeping its secrets",
		ArgsUsage: "<site>",
		Description: "Writes the site's file of --env as the Git revision --to held it (a full or short hash, " +
			"a tag, HEAD~2), keeping the database host, name, user and password and the WordPress salts as the " +
			"file has them now, and prints the change with the password and the salts hidden. Only the site's " +
			"own file goes back; _shared.yaml and the chart stay as they are. It does not commit or deploy; " +
			"commit the file and run deploy after it.",
		Arguments: []cli.Argument{
			//nolint:exhaustruct_v5 // urfave/cli arguments are configured by their set fields
			&cli.StringArg{Name: argSite, UsageText: "the site to roll back"},
		},
		Flags: []cli.Flag{
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.StringFlag{
				Name:     flagTo,
				Usage:    "the Git revision whose version of the site file to go back to",
				Required: true,
			},
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.BoolFlag{Name: flagDryRun, Usage: "print the change without writing the file"},
		},
		Action: run,
	}
}

// run plans the rollback, prints it and, unless --dry-run, writes the file.
func run(ctx context.Context, cmd *cli.Command) error {
	name := cmd.StringArg(argSite)
	if name == "" {
		return ErrNoSite
	}

	format, err := cmdutil.ParseFormat(cmd.String(cmdutil.FlagOutput))
	if err != nil {
		return err
	}

	envName := cmd.String(cmdutil.FlagEnv)
	if envName == "" {
		return cmdutil.ErrNoEnv
	}

	f, err := cmdutil.LoadFleet(cmd)
	if err != nil {
		return err
	}

	env, site, err := f.FindSite(envName, name)
	if err != nil {
		return err
	}

	r, err := ops.PlanRollback(ctx, f, env, site, cmd.String(flagTo), ops.RollbackOptions{Revisions: nil})
	if err != nil {
		return err
	}

	dryRun := cmd.Bool(flagDryRun)
	if !dryRun {
		err = ops.ApplyRollback(ctx, r)
		if err != nil {
			return err
		}
	}

	return report(cmd, format, r, dryRun)
}

// report writes the rollback in format: for a table, the diff first.
func report(cmd *cli.Command, format cmdutil.Format, r Result, dryRun bool) error {
	if format == cmdutil.FormatTable && r.Diff != "" {
		_, err := fmt.Fprint(cmd.Root().Writer, r.Diff)
		if err != nil {
			return fmt.Errorf("writing the diff: %w", err)
		}
	}

	return cmdutil.Write(cmd.Root().Writer, format, []Result{r},
		cmdutil.Column[Result]{Header: "site", Value: func(r Result) string { return r.Site }},
		cmdutil.Column[Result]{Header: "env", Value: func(r Result) string { return r.Env }},
		cmdutil.Column[Result]{Header: "to", Value: func(r Result) string { return short(r.To.SHA) + " " + r.To.Subject }},
		cmdutil.Column[Result]{Header: "file", Value: func(r Result) string { return r.File }},
		cmdutil.Column[Result]{Header: "change", Value: func(r Result) string { return change(r, dryRun) }},
	)
}

// short cuts a commit hash to the digits people read.
func short(sha string) string {
	const digits = 8

	return sha[:min(len(sha), digits)]
}

// change says what happened to the file.
func change(r Result, dryRun bool) string {
	switch {
	case !r.Changed:
		return "unchanged"
	case dryRun:
		return "would change (dry run)"
	default:
		return "written"
	}
}
