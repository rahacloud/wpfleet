package maint

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// NewTestCommand is the command with its cluster, wp-cli and safety backup
// replaced.
func NewTestCommand(pods kube.Pods, wp ops.WP, backup func(site string) error) *cli.Command {
	return newCommand(deps{
		connect: func(context.Context, *cmdutil.Env) (kube.Pods, ops.WP, error) { return pods, wp, nil },
		backup: func(_ context.Context, _ *cmdutil.Env, site fleet.Site, _ ops.Progress) (ops.BackupRun, error) {
			return ops.BackupRun{Job: site.Name + "-backup-safety", Namespace: ""}, backup(site.Name)
		},
	})
}
