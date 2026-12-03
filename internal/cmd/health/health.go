// Package health is `wpfleet status` and `wpfleet restart`: how a site's
// pods are doing, what they use and what the cluster warned about, and a
// rolling restart of them, for operators without kubectl.
package health

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// Flag and argument names of the commands.
const (
	flagTimeout = "timeout"
	argSite     = "site"
)

// timeLayout is how the commands print a time, always in UTC.
const timeLayout = "2006-01-02 15:04:05 UTC"

// ErrNoSite is returned when a command gets no site.
var ErrNoSite = errors.New("name a site")

// deps are what the commands reach the cluster through, so that a test can
// replace them.
type deps struct {
	// connect returns the cluster and the metrics API to use; nil uses the
	// environment's own.
	connect func(env *cmdutil.Env) (ops.Cluster, kube.Metrics, error)
	// now is the clock; nil is time.Now.
	now func() time.Time
}

// StatusCommand is `wpfleet status`.
func StatusCommand() *cli.Command {
	return statusCommand(deps{connect: nil, now: nil})
}

// RestartCommand is `wpfleet restart`.
func RestartCommand() *cli.Command {
	return restartCommand(deps{connect: nil, now: nil})
}

// siteArgument is the site argument of both commands.
func siteArgument() []cli.Argument {
	//nolint:exhaustruct_v5 // urfave/cli arguments are configured by their set fields
	return []cli.Argument{&cli.StringArg{Name: argSite, UsageText: "<site>"}}
}

func statusCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "status",
		Usage: "how a site of --env is doing: its pods, their usage against requests and limits, recent warnings",
		Description: "Per pod: its state in a word, readiness, restarts, age, node, how a container last ended " +
			"(OOMKilled, Error) and, from the metrics API, CPU and memory as use/request/limit. " +
			"Then the newest Warning events of the site's pods, Deployment, ReplicaSets and uploads claim. " +
			"Without a metrics API the usage shows as ? and a line on stderr says why.",
		Arguments: siteArgument(),
		Action:    d.status,
	}
}

func restartCommand(d deps) *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:  "restart",
		Usage: "replace a site's pods as kubectl rollout restart does, and wait until the new ones are ready",
		Description: "Writes the time into the restartedAt annotation of the Deployment's pod template, " +
			"so the pods are replaced as for a new version, and waits as kubectl rollout status does. " +
			"When the wait ends without ready pods, the error says what each pod is doing.",
		Arguments: siteArgument(),
		Flags: []cli.Flag{
			//nolint:exhaustruct_v5 // urfave/cli flags are configured by their set fields
			&cli.DurationFlag{Name: flagTimeout, Value: ops.DefaultRestartTimeout, Usage: "how long to wait for the new pods"},
		},
		Action: d.restart,
	}
}

// target is the site a command runs on, with the cluster to reach it
// through: nil for the environment's own.
type target struct {
	env     *cmdutil.Env
	site    fleet.Site
	cluster ops.Cluster
	metrics kube.Metrics
}

// target opens the environment of --env, the site named by the argument,
// and the cluster to read it with.
func (d deps) target(cmd *cli.Command) (target, error) {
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

	t := target{env: env, site: site, cluster: nil, metrics: nil}
	if d.connect == nil {
		return t, nil
	}

	t.cluster, t.metrics, err = d.connect(env)

	return t, err
}

// status prints the site's health: a table of pods, then one of events, or
// one JSON object.
func (d deps) status(ctx context.Context, cmd *cli.Command) error {
	format, err := cmdutil.ParseFormat(cmd.String(cmdutil.FlagOutput))
	if err != nil {
		return err
	}

	t, err := d.target(cmd)
	if err != nil {
		return err
	}

	h, err := ops.SiteHealth(ctx, t.env, t.site, ops.HealthOptions{Cluster: t.cluster, Metrics: t.metrics})
	if err != nil {
		return err
	}

	w := cmd.Root().Writer
	if format == cmdutil.FormatJSON {
		return writeJSON(w, h)
	}

	return d.writeStatus(w, cmd.Root().ErrWriter, format, h)
}

// writeStatus writes the site's state, its pods and its events for people,
// and on errw why the usage or the events are missing.
func (d deps) writeStatus(w, errw io.Writer, format cmdutil.Format, h ops.Health) error {
	now := d.clock()()

	_, _ = fmt.Fprintf(w, "%s in %s: %s\n\n", h.Site, h.Env, h.State)

	if len(h.Pods) > 0 {
		err := cmdutil.Write(w, format, h.Pods, podColumns(now)...)
		if err != nil {
			return err
		}
	}

	if h.MetricsError != "" {
		_, _ = fmt.Fprintln(errw, "metrics unavailable:", h.MetricsError)
	}

	if h.EventsError != "" {
		_, _ = fmt.Fprintln(errw, "events unavailable:", h.EventsError)
	}

	if len(h.Events) == 0 {
		return nil
	}

	_, _ = fmt.Fprintln(w)

	return cmdutil.Write(w, format, h.Events, eventColumns(now)...)
}

// clock is the commands' clock.
func (d deps) clock() func() time.Time {
	if d.now == nil {
		return time.Now
	}

	return d.now
}

// podColumns are the columns of the pod table.
func podColumns(now time.Time) []cmdutil.Column[ops.PodHealth] {
	return []cmdutil.Column[ops.PodHealth]{
		{Header: "pod", Value: func(p ops.PodHealth) string { return p.Name }},
		{Header: "state", Value: podState},
		{Header: "ready", Value: func(p ops.PodHealth) string { return strconv.FormatBool(p.Ready) }},
		{Header: "restarts", Value: func(p ops.PodHealth) string { return strconv.Itoa(int(p.Restarts)) }},
		{Header: "age", Value: func(p ops.PodHealth) string { return Age(now.Sub(p.Created)) }},
		{Header: "node", Value: func(p ops.PodHealth) string { return p.Node }},
		{Header: "cpu use/req/lim", Value: func(p ops.PodHealth) string { return usage(p, cpu) }},
		{Header: "memory use/req/lim", Value: func(p ops.PodHealth) string { return usage(p, memory) }},
		{Header: "last ended", Value: func(p ops.PodHealth) string { return lastEnded(p, now) }},
	}
}

// eventColumns are the columns of the event table.
func eventColumns(now time.Time) []cmdutil.Column[ops.HealthEvent] {
	return []cmdutil.Column[ops.HealthEvent]{
		{Header: "when", Value: func(e ops.HealthEvent) string { return Age(now.Sub(e.Time)) + " ago" }},
		{Header: "object", Value: func(e ops.HealthEvent) string { return e.Kind + "/" + e.Name }},
		{Header: "reason", Value: func(e ops.HealthEvent) string { return e.Reason }},
		{Header: "count", Value: func(e ops.HealthEvent) string { return strconv.Itoa(int(e.Count)) }},
		{Header: "message", Value: func(e ops.HealthEvent) string { return e.Message }},
	}
}

// podState is a pod's state with Kubernetes' reason for it.
func podState(p ops.PodHealth) string {
	if p.Reason == "" {
		return string(p.State)
	}

	return string(p.State) + " (" + p.Reason + ")"
}

// cpu and memory pick a container's resource.
func cpu(c ops.ContainerHealth) ops.Resource    { return c.CPU }
func memory(c ops.ContainerHealth) ops.Resource { return c.Memory }

// usage writes one resource of a pod's containers as use/request/limit, a
// container per item; ? is a usage not measured and - a value not set.
func usage(p ops.PodHealth, of func(ops.ContainerHealth) ops.Resource) string {
	parts := make([]string, 0, len(p.Containers))

	for _, c := range p.Containers {
		r := of(c)
		text := orDash(r.Usage, "?") + "/" + orDash(r.Request, "-") + "/" + orDash(r.Limit, "-")

		if len(p.Containers) > 1 {
			text = c.Name + " " + text
		}

		parts = append(parts, text)
	}

	return strings.Join(parts, ", ")
}

// orDash is s, or dash when s is empty.
func orDash(s, dash string) string {
	if s == "" {
		return dash
	}

	return s
}

// lastEnded says how and when a container of the pod last ended.
func lastEnded(p ops.PodHealth, now time.Time) string {
	t := p.LastTermination
	if t == nil {
		return ""
	}

	return fmt.Sprintf("%s (exit %d) %s ago", t.Reason, t.ExitCode, Age(now.Sub(t.At)))
}

// Age writes a duration as kubectl writes an age: its largest unit or two,
// such as 45s, 12m, 3h20m or 5d.
func Age(d time.Duration) string {
	const day = 24 * time.Hour

	d = max(d, 0)

	switch {
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < day:
		h, m := int(d/time.Hour), int(d%time.Hour/time.Minute)
		if m == 0 {
			return strconv.Itoa(h) + "h"
		}

		return strconv.Itoa(h) + "h" + strconv.Itoa(m) + "m"
	default:
		return strconv.Itoa(int(d/day)) + "d"
	}
}

// restart restarts the site and prints what it did; the rollout's progress
// goes to stderr, so stdout keeps the result.
func (d deps) restart(ctx context.Context, cmd *cli.Command) error {
	format, err := cmdutil.ParseFormat(cmd.String(cmdutil.FlagOutput))
	if err != nil {
		return err
	}

	t, err := d.target(cmd)
	if err != nil {
		return err
	}

	errw := cmd.Root().ErrWriter
	progress := func(e ops.Event) { _, _ = fmt.Fprint(errw, e.Text) }

	res, err := ops.Restart(ctx, t.env, t.site, ops.RestartOptions{
		Cluster: t.cluster, Timeout: cmd.Duration(flagTimeout), Poll: 0, Now: d.now,
	}, progress)
	if err != nil {
		return err
	}

	w := cmd.Root().Writer
	if format == cmdutil.FormatJSON {
		return writeJSON(w, res)
	}

	pods := strings.Join(res.Pods, ", ")
	if pods == "" {
		pods = "none: the site runs no pod"
	}

	_, err = fmt.Fprintf(w, "Restarted %s in %s at %s; ready after %s: %s\n",
		t.site.Name, t.env.Env.Name, res.RestartedAt.Format(timeLayout), res.Took.Round(time.Second), pods)
	if err != nil {
		return fmt.Errorf("writing: %w", err)
	}

	return nil
}

// writeJSON writes v as one indented JSON object.
func writeJSON[T ops.Health | ops.RestartResult](w io.Writer, v T) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")

	err := enc.Encode(v)
	if err != nil {
		return fmt.Errorf("writing JSON: %w", err)
	}

	return nil
}
