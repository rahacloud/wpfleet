// Package logs is `wpfleet logs`: the web server and PHP log of a site's
// pods, once or followed, for operators and developers.
package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Flag names of the command. --follow has no -f, which is --fleet's.
const (
	flagFollow = "follow"
	flagSince  = "since"
	flagTail   = "tail"
	flagErrors = "errors"
	argSite    = "site"
)

// ErrNoSite is returned when the command gets no site.
var ErrNoSite = errors.New("name a site: wpfleet logs <site>")

// errNegative is returned for a negative --since or --tail.
var errNegative = errors.New("must not be negative")

// deps are what the command reaches the cluster through, so that a test can
// replace them.
type deps struct {
	// connect returns the pods and logs to read; nil uses the environment's
	// cluster.
	connect func(ctx context.Context, env *cmdutil.Env) (kube.Pods, kube.Logs, error)
}

// Command is `wpfleet logs`.
func Command() *cli.Command {
	return newCommand(deps{connect: nil})
}

func newCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "logs",
		Usage:     "print the web server and PHP log of a site's pods",
		ArgsUsage: "<site>",
		Arguments: []cli.Argument{
			//nolint:exhaustruct_v5 // urfave/cli arguments are configured by their set fields
			&cli.StringArg{Name: argSite, UsageText: "the site whose log to read"},
		},
		Flags: []cli.Flag{
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.BoolFlag{Name: flagFollow, Usage: "keep printing new lines until the pods end or Ctrl-C"},
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.DurationFlag{
				Name:  flagSince,
				Usage: "only lines written in this long before now, such as 10m or 2h; default: the whole log",
				Validator: func(d time.Duration) error {
					return nonNegative(flagSince, d)
				},
			},
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.IntFlag{
				Name:  flagTail,
				Usage: "only the last this many lines of each pod, or of its errors with --errors; default: all of them",
				Validator: func(n int) error {
					return nonNegative(flagTail, n)
				},
			},
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.BoolFlag{Name: flagErrors, Usage: "only Apache errors and PHP fatal errors"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return run(ctx, cmd, d)
		},
	}
}

// nonNegative refuses a negative value of a flag.
func nonNegative[T int | time.Duration](flag string, v T) error {
	if v < 0 {
		return fmt.Errorf("--%s %w", flag, errNegative)
	}

	return nil
}

// run reads the site's log and prints it as it comes.
func run(ctx context.Context, cmd *cli.Command, d deps) error {
	name := cmd.StringArg(argSite)
	if name == "" {
		return ErrNoSite
	}

	format, err := cmdutil.ParseFormat(cmd.String(cmdutil.FlagOutput))
	if err != nil {
		return err
	}

	env, err := cmdutil.OpenEnv(cmd)
	if err != nil {
		return err
	}

	site, err := env.Site(name)
	if err != nil {
		return err
	}

	opts := ops.LogsOptions{
		Follow: cmd.Bool(flagFollow), Since: cmd.Duration(flagSince), Tail: int64(cmd.Int(flagTail)),
		ErrorsOnly: cmd.Bool(flagErrors), Pods: nil, Logs: nil,
	}

	if d.connect != nil {
		opts.Pods, opts.Logs, err = d.connect(ctx, env)
		if err != nil {
			return err
		}
	}

	emit, failed := printer(cmd.Root().Writer, format)

	err = ops.SiteLogs(ctx, env, site, opts, emit)
	if err != nil {
		return err
	}

	return failed()
}

// printer writes each line as it comes: its text for people, or one JSON
// object per line for scripts, since a followed log has no end to close an
// array at. The second function returns the first write that failed.
func printer(w io.Writer, format cmdutil.Format) (func(ops.LogLine), func() error) {
	var failed error

	enc := json.NewEncoder(w)

	emit := func(l ops.LogLine) {
		if failed != nil {
			return
		}

		var err error
		if format == cmdutil.FormatJSON {
			err = enc.Encode(l)
		} else {
			_, err = fmt.Fprintln(w, l.Text)
		}

		if err != nil {
			failed = fmt.Errorf("printing the log: %w", err)
		}
	}

	return emit, func() error { return failed }
}
