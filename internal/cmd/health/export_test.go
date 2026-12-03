package health

import (
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// NewTestCommands are status and restart with their cluster and clock
// replaced.
func NewTestCommands(cluster ops.Cluster, metrics kube.Metrics, now func() time.Time) []*cli.Command {
	d := deps{
		connect: func(*cmdutil.Env) (ops.Cluster, kube.Metrics, error) { return cluster, metrics, nil },
		now:     now,
	}

	return []*cli.Command{statusCommand(d), restartCommand(d)}
}
