package sites

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/domain/settings"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// ErrSetUsage is returned when sites set is not given a site and at least
// one key=value.
var ErrSetUsage = errors.New("sites set takes a site and at least one key=value")

// Change is one setting sites set changed, as it prints it.
type Change = ops.SettingChange

// setCommand builds wpfleet sites set.
func setCommand() *cli.Command {
	keys := make([]string, 0, len(settings.Keys()))
	for _, k := range settings.Keys() {
		keys = append(keys, k.Path)
	}

	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "set",
		Usage:     "change settings of one site of --env in its values file",
		ArgsUsage: "<site> <key=value>...",
		Description: "Writes the values into environments/<env>/<site>.yaml, keeping its comments and order, " +
			"the same way the server's settings page does. Every value is checked first, and one refused " +
			"value writes nothing. A list takes commas (domains=a.example.com,b.example.com). " +
			"It does not deploy; run deploy after it. The keys: " + strings.Join(keys, ", ") + ".",
		Action: runSet,
	}
}

// runSet plans every value before it writes the file, and prints what
// changed.
func runSet(_ context.Context, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	if len(args) < 2 { //nolint:mnd // a site and one key=value
		return ErrSetUsage
	}

	input := make(map[string]string, len(args)-1)

	for _, a := range args[1:] {
		key, value, ok := strings.Cut(a, "=")
		if !ok || key == "" {
			return fmt.Errorf("%w: %q has no =", ErrSetUsage, a)
		}

		input[key] = value
	}

	env := cmd.String(cmdutil.FlagEnv)
	if env == "" {
		return cmdutil.ErrNoEnv
	}

	f, err := cmdutil.LoadFleet(cmd)
	if err != nil {
		return err
	}

	site, err := ops.SettingsSite(f, env, args[0])
	if err != nil {
		return err
	}

	p, err := ops.PlanSettings(f, site, input, ops.SettingsOptions{Hash: ""})
	if err != nil {
		return err
	}

	err = ops.ApplySettings(p)
	if err != nil {
		return err
	}

	return cmdutil.Print(cmd, p.Changes,
		cmdutil.Column[Change]{Header: "key", Value: func(c Change) string { return c.Key }},
		cmdutil.Column[Change]{Header: "old", Value: func(c Change) string { return c.Old }},
		cmdutil.Column[Change]{Header: "new", Value: func(c Change) string { return c.New }},
	)
}
