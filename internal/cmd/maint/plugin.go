package maint

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Plugin is one installed plugin of a site.
type Plugin = ops.Plugin

func pluginCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "plugin",
		Usage: "list a site's plugins and turn them on or off; the code stays in the image",
		Commands: []*cli.Command{
			pluginListCommand(d),
			pluginSetCommand(d, "activate", true),
			pluginSetCommand(d, "deactivate", false),
		},
	}
}

func pluginListCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "list",
		Usage:     "list the site's installed plugins (wp plugin list)",
		Arguments: siteArgument(),
		Action:    d.pluginList,
	}
}

func (d deps) pluginList(ctx context.Context, cmd *cli.Command) error {
	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	plugins, err := ops.ListPlugins(ctx, t.env, t.site, t.opts)
	if err != nil {
		return err
	}

	return cmdutil.Print(cmd, plugins,
		cmdutil.Column[Plugin]{Header: "name", Value: func(p Plugin) string { return p.Name }},
		cmdutil.Column[Plugin]{Header: "status", Value: func(p Plugin) string { return p.Status }},
		cmdutil.Column[Plugin]{Header: "version", Value: func(p Plugin) string { return p.Version }},
		cmdutil.Column[Plugin]{Header: "title", Value: func(p Plugin) string { return p.Title }},
	)
}

// pluginSetCommand is plugin activate or plugin deactivate.
func pluginSetCommand(d deps, name string, active bool) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      name,
		Usage:     "turn an installed plugin " + onOff(active) + " in the site's database (wp plugin " + name + ")",
		ArgsUsage: "<site> <plugin>",
		Arguments: []cli.Argument{
			//nolint:exhaustruct_v5 // urfave/cli arguments are configured by their set fields
			&cli.StringArg{Name: argSite, UsageText: "<site>"},
			//nolint:exhaustruct_v5 // urfave/cli arguments are configured by their set fields
			&cli.StringArg{Name: argPlugin, UsageText: "<plugin>"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return d.pluginSet(ctx, cmd, active)
		},
	}
}

func (d deps) pluginSet(ctx context.Context, cmd *cli.Command, active bool) error {
	plugin := cmd.StringArg(argPlugin)
	if plugin == "" {
		return ErrNoPlugin
	}

	err := ops.ValidPluginName(plugin)
	if err != nil {
		return err
	}

	t, err := d.target(ctx, cmd)
	if err != nil {
		return err
	}

	change, err := ops.SetPlugin(ctx, t.env, t.site, plugin, active, t.opts, cmdutil.ProgressTo(cmd))
	if err != nil {
		return err
	}

	errw := cmd.Root().ErrWriter

	switch {
	case !change.Changed:
		_, _ = fmt.Fprintf(errw, "%s was already %s on %s in %s.\n",
			plugin, change.Plugin.Status, t.site.Name, t.env.Env.Name)
	case change.Network:
		_, _ = fmt.Fprintf(errw, "Deactivated %s for the whole network of %s in %s.\n", plugin, t.site.Name, t.env.Env.Name)
	case active:
		_, _ = fmt.Fprintf(errw, "Activated %s on %s in %s.\n", plugin, t.site.Name, t.env.Env.Name)
	default:
		_, _ = fmt.Fprintf(errw, "Deactivated %s on %s in %s.\n", plugin, t.site.Name, t.env.Env.Name)
	}

	return nil
}

// onOff is "on" or "off".
func onOff(active bool) string {
	if active {
		return "on"
	}

	return "off"
}
