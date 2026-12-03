package logs

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
)

// NewTestCommand is the command with its cluster replaced.
func NewTestCommand(pods kube.Pods, logs kube.Logs) *cli.Command {
	return newCommand(deps{
		connect: func(context.Context, *cmdutil.Env) (kube.Pods, kube.Logs, error) { return pods, logs, nil },
	})
}
