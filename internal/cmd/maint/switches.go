package maint

import (
	"context"
	"fmt"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// The words of the switch commands.
const (
	wordOn     = "on"
	wordOff    = "off"
	wordStatus = "status"
	wordHide   = "hide"
	wordShow   = "show"
)

// CronEvent is one scheduled WP-Cron event of a site.
type CronEvent = ops.CronEvent

// SwitchRow is the state of a site-wide switch of one site.
type SwitchRow struct {
	// Site and Env name the site.
	Site string `json:"site"`
	Env  string `json:"env"`
	// On says the switch is on: maintenance mode is active, or the site is
	// hidden from search engines.
	On bool `json:"on"`
}

func modeCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "mode",
		Usage: "show or switch WordPress's maintenance mode, which shows visitors a maintenance page",
		Description: "Maintenance mode is one file in WordPress's directory, so on a multisite it covers the whole " +
			"network. WordPress ends it by itself after 10 minutes, as it does after an interrupted update.",
		Commands: []*cli.Command{
			switchStatusCommand("show whether maintenance mode is on (wp maintenance-mode status)", d.modeStatus),
			switchSetCommand(wordOn, "turn maintenance mode on: visitors see the maintenance page "+
				"(wp maintenance-mode activate)", func(ctx context.Context, cmd *cli.Command) error {
				return d.modeSet(ctx, cmd, true)
			}),
			switchSetCommand(wordOff, "turn maintenance mode off (wp maintenance-mode deactivate)",
				func(ctx context.Context, cmd *cli.Command) error {
					return d.modeSet(ctx, cmd, false)
				}),
		},
	}
}

func searchCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "search",
		Usage: "show or switch whether search engines are asked not to index the site (blog_public)",
		Description: "A non-production environment is usually hidden, so search engines do not list it beside " +
			"the live site.",
		Commands: []*cli.Command{
			switchStatusCommand("show whether the site is hidden from search engines (wp option get blog_public)",
				d.searchStatus),
			switchSetCommand(wordHide, "hide the site from search engines (wp option update blog_public 0)",
				func(ctx context.Context, cmd *cli.Command) error {
					return d.searchSet(ctx, cmd, true)
				}),
			switchSetCommand(wordShow, "show the site to search engines again (wp option update blog_public 1)",
				func(ctx context.Context, cmd *cli.Command) error {
					return d.searchSet(ctx, cmd, false)
				}),
		},
	}
}

// switchStatusCommand is the status subcommand of a switch.
func switchStatusCommand(usage string, action cli.ActionFunc) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{Name: wordStatus, Usage: usage, Arguments: siteArgument(), Action: action}
}

// switchSetCommand is a subcommand that turns a switch one way.
func switchSetCommand(name, usage string, action cli.ActionFunc) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{Name: name, Usage: usage, Arguments: siteArgument(), Action: action}
}

// printSwitch prints a switch's state as a table with a column named
// header, or as JSON.
func printSwitch(cmd *cli.Command, t target, on bool, header, yes, no string) error {
	row := SwitchRow{Site: t.site.Name, Env: t.env.Env.Name, On: on}

	return cmdutil.Print(cmd, []SwitchRow{row},
		cmdutil.Column[SwitchRow]{Header: "site", Value: func(r SwitchRow) string { return r.Site }},
		cmdutil.Column[SwitchRow]{Header: "env", Value: func(r SwitchRow) string { return r.Env }},
		cmdutil.Column[SwitchRow]{Header: header, Value: func(r SwitchRow) string {
			if r.On {
				return yes
			}

			return no
		}},
	)
}

func (d deps) modeStatus(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	on, err := ops.MaintenanceMode(ctx, t.env, t.site, t.opts)
	if err != nil {
		return err
	}

	return printSwitch(cmd, t, on, "maintenance", wordOn, wordOff)
}

func (d deps) modeSet(ctx context.Context, cmd *cli.Command, on bool) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	res, err := ops.SetMaintenanceMode(ctx, t.env, t.site, on, t.opts, cmdutil.ProgressTo(cmd))
	if err != nil {
		return err
	}

	errw := cmd.Root().ErrWriter

	switch {
	case !res.Changed:
		_, _ = fmt.Fprintf(errw, "Maintenance mode of %s in %s was already %s.\n", t.site.Name, t.env.Env.Name, onOff(on))
	case on:
		_, _ = fmt.Fprintf(errw, "Maintenance mode of %s in %s is on: visitors see the maintenance page. "+
			"WordPress turns it off by itself after %s.\n", t.site.Name, t.env.Env.Name, ops.MaintenanceModeLimit)
	default:
		_, _ = fmt.Fprintf(errw, "Maintenance mode of %s in %s is off.\n", t.site.Name, t.env.Env.Name)
	}

	return nil
}

func (d deps) searchStatus(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	hidden, err := ops.SearchHidden(ctx, t.env, t.site, t.opts)
	if err != nil {
		return err
	}

	return printSwitch(cmd, t, hidden, "search engines", "hidden", "visible")
}

func (d deps) searchSet(ctx context.Context, cmd *cli.Command, hidden bool) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	res, err := ops.SetSearchHidden(ctx, t.env, t.site, hidden, t.opts, cmdutil.ProgressTo(cmd))
	if err != nil {
		return err
	}

	state := "visible to"
	if hidden {
		state = "hidden from"
	}

	already := ""
	if !res.Changed {
		already = "already "
	}

	_, _ = fmt.Fprintf(cmd.Root().ErrWriter, "%s in %s is %s%s search engines.\n",
		t.site.Name, t.env.Env.Name, already, state)

	return nil
}

func cronCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "cron",
		Usage: "list the site's scheduled WP-Cron events and run the due ones",
		Commands: []*cli.Command{
			//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
			{
				Name: "list",
				Usage: "list the scheduled events (wp cron event list): hook, next run, recurrence; " +
					"an event more than 15 minutes late is overdue",
				Arguments: siteArgument(),
				Action:    d.cronList,
			},
			//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
			{
				Name:      "run",
				Usage:     "run the due events now (wp cron event run --due-now)",
				Arguments: siteArgument(),
				Action:    d.cronRun,
			},
		},
	}
}

func (d deps) cronList(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	schedule, err := ops.ListCronEvents(ctx, t.env, t.site, t.opts)
	if err != nil {
		return err
	}

	err = cmdutil.Print(cmd, schedule.Events,
		cmdutil.Column[CronEvent]{Header: "hook", Value: func(e CronEvent) string { return e.Hook }},
		cmdutil.Column[CronEvent]{Header: "next run", Value: func(e CronEvent) string {
			return e.Next.UTC().Format(time.DateTime) + " UTC"
		}},
		cmdutil.Column[CronEvent]{Header: "recurrence", Value: func(e CronEvent) string { return e.Recurrence }},
		cmdutil.Column[CronEvent]{Header: "state", Value: cronState},
	)
	if err != nil {
		return err
	}

	if n := schedule.Overdue(); n > 0 {
		_, _ = fmt.Fprintf(cmd.Root().ErrWriter,
			"Overdue events of %s in %s: %d. wpfleet maint cron run %s runs the due ones now.\n",
			t.site.Name, t.env.Env.Name, n, t.site.Name)
	}

	return nil
}

// cronState says in a word whether an event is due.
func cronState(e CronEvent) string {
	switch {
	case e.Overdue:
		return "overdue"
	case e.Due:
		return "due"
	default:
		return "scheduled"
	}
}

func (d deps) cronRun(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	res, err := ops.RunDueCron(ctx, t.env, t.site, t.opts, cmdutil.ProgressTo(cmd))
	if err != nil {
		return err
	}

	switch {
	case res.Busy:
		_, _ = fmt.Fprintf(cmd.Root().ErrWriter,
			"Another WP-Cron run of %s in %s is in progress, so nothing ran; try again in a minute.\n",
			t.site.Name, t.env.Env.Name)

		return nil
	case !res.Ran:
		_, _ = fmt.Fprintf(cmd.Root().ErrWriter, "No event of %s in %s was due.\n", t.site.Name, t.env.Env.Name)

		return nil
	}

	events := "events"
	if res.Due == 1 {
		events = "event"
	}

	_, _ = fmt.Fprintf(cmd.Root().ErrWriter, "Ran the %d due %s of %s in %s.\n",
		res.Due, events, t.site.Name, t.env.Env.Name)

	return nil
}
