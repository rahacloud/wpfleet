// Package activity is wpfleet activity: who changed what in the fleet, read
// from the Git history of the fleet repository, with the environments and
// sites each commit touched.
package activity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	domain "github.com/rahacloud/wpfleet/internal/domain/activity"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Flag names of the command.
const (
	flagSite  = "site"
	flagLimit = "limit"
)

// defaultLimit is how many commits the command prints without --limit.
const defaultLimit = 20

// ErrBadLimit is returned for a --limit that is not positive.
var ErrBadLimit = errors.New("--limit must be at least 1")

// Command is wpfleet activity.
func Command() *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "activity",
		Usage: "who changed what in the fleet, from its Git history",
		Description: "Prints the newest commits of the Git repository that holds the fleet, newest first: when, " +
			"who, the short commit, what each touched and the subject. A site's own file touches that site " +
			"(env/site), an environment's _shared.yaml every site there (env/*), and any other file the " +
			"fleet as a whole (fleet). --env keeps what touched that environment, and --site what touched " +
			"that site or the shared values that reach it; the site may be one that was removed. It reads " +
			fmt.Sprintf("at most the newest %d commits and needs no cluster.", ops.ActivityScan),
		Flags: []cli.Flag{
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.StringFlag{Name: flagSite, Usage: "only what touched this site"},
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.IntFlag{
				Name:  flagLimit,
				Usage: "how many commits to print",
				Value: defaultLimit,
				Validator: func(n int) error {
					if n < 1 {
						return ErrBadLimit
					}

					return nil
				},
			},
		},
		Action: run,
	}
}

// run reads the fleet's activity and prints it.
func run(ctx context.Context, cmd *cli.Command) error {
	format, err := cmdutil.ParseFormat(cmd.String(cmdutil.FlagOutput))
	if err != nil {
		return err
	}

	f, err := cmdutil.LoadFleet(cmd)
	if err != nil {
		return err
	}

	filter := domain.Filter{Env: cmd.String(cmdutil.FlagEnv), Site: cmd.String(flagSite)}

	if filter.Env != "" {
		_, err = f.Fleet.Environment(filter.Env)
		if err != nil {
			return err
		}
	}

	if filter.Site != "" {
		err = fleet.ValidateSiteName(filter.Site)
		if err != nil {
			return err
		}
	}

	commits, err := ops.Activity(ctx, f, ops.ActivityOptions{
		Filter: filter, Visible: nil, Limit: cmd.Int(flagLimit), Log: nil,
	})
	if err != nil {
		return err
	}

	return cmdutil.Write(cmd.Root().Writer, format, commits,
		cmdutil.Column[domain.Commit]{Header: "time", Value: func(c domain.Commit) string {
			return c.When.UTC().Format(time.DateTime)
		}},
		cmdutil.Column[domain.Commit]{Header: "author", Value: func(c domain.Commit) string { return c.Author }},
		cmdutil.Column[domain.Commit]{Header: "commit", Value: func(c domain.Commit) string { return short(c.SHA) }},
		cmdutil.Column[domain.Commit]{Header: "touched", Value: touched},
		cmdutil.Column[domain.Commit]{Header: "subject", Value: func(c domain.Commit) string { return c.Subject }},
	)
}

// touched lists what a commit touched: env/site, env/* for the shared
// values, fleet for the rest.
func touched(c domain.Commit) string {
	parts := make([]string, 0, len(c.Touches))

	for _, t := range c.Touches {
		switch {
		case t.Fleet():
			parts = append(parts, "fleet")
		case t.Shared():
			parts = append(parts, t.Env+"/*")
		default:
			parts = append(parts, t.Env+"/"+t.Site)
		}
	}

	return strings.Join(parts, ", ")
}

// short cuts a commit hash to the digits people read.
func short(sha string) string {
	const digits = 8

	return sha[:min(len(sha), digits)]
}
