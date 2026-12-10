package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrInvalidContainer is returned for a container specification docker
// would read differently than meant.
var ErrInvalidContainer = errors.New("invalid container")

// Mount is a file or directory of the host bound into a container.
type Mount struct {
	// Source is the absolute path on the host; it must exist.
	Source string
	// Target is the absolute path in the container.
	Target string
	// ReadOnly mounts it read-only.
	ReadOnly bool
}

// arg is the --mount value. A missing source fails, where -v would make a
// directory in its place.
func (m Mount) arg() (string, error) {
	if m.Source == "" || m.Target == "" || strings.ContainsAny(m.Source+m.Target, ",\n") {
		return "", fmt.Errorf("%w: mount %q on %q", ErrInvalidContainer, m.Source, m.Target)
	}

	a := "type=bind,source=" + m.Source + ",target=" + m.Target
	if m.ReadOnly {
		a += ",readonly"
	}

	return a, nil
}

// Container is a container to run.
type Container struct {
	// Name is the container's name.
	Name string
	// Image is the image to run; docker pulls it when it is missing.
	Image string
	// Network is docker run's --network: "none", or "container:<name>" to
	// share another container's network namespace.
	Network string
	// EnvFile is a file of KEY=VALUE lines, so values never appear in a
	// command line; empty sets none.
	EnvFile string
	// Mounts are bound into the container.
	Mounts []Mount
	// Tmpfs are directories kept in memory.
	Tmpfs []string
	// Entrypoint replaces the image's entrypoint when set.
	Entrypoint string
	// Args are the command, or the entrypoint's arguments.
	Args []string
}

// runArgs are the arguments of docker run for c, with extra flags first.
func (c Container) runArgs(extra ...string) ([]string, error) {
	if c.Image == "" {
		return nil, fmt.Errorf("%w: no image", ErrInvalidContainer)
	}

	args := append([]string{"run"}, extra...)

	if c.Name != "" {
		args = append(args, "--name", c.Name)
	}

	if c.Network != "" {
		args = append(args, "--network", c.Network)
	}

	if c.EnvFile != "" {
		args = append(args, "--env-file", c.EnvFile)
	}

	for _, m := range c.Mounts {
		a, err := m.arg()
		if err != nil {
			return nil, err
		}

		args = append(args, "--mount", a)
	}

	for _, t := range c.Tmpfs {
		args = append(args, "--tmpfs", t)
	}

	if c.Entrypoint != "" {
		args = append(args, "--entrypoint", c.Entrypoint)
	}

	return append(append(args, c.Image), c.Args...), nil
}

// Containers runs throwaway containers through a Runner, for wpfleet clone:
// a temporary database and wp-cli runs beside it. Docker's own messages, a
// pull's progress among them, go to Log.
type Containers struct {
	runner Runner
	log    io.Writer
}

// NewContainers returns a client that runs docker through runner and sends
// its messages to log.
func NewContainers(runner Runner, log io.Writer) *Containers {
	return &Containers{runner: runner, log: log}
}

// Start starts c in the background. Remove stops and removes it.
func (d *Containers) Start(ctx context.Context, c Container) error {
	if c.Name == "" {
		return fmt.Errorf("%w: a background container needs a name", ErrInvalidContainer)
	}

	args, err := c.runArgs("--detach")
	if err != nil {
		return err
	}

	// docker run --detach prints the container's ID, which nobody needs.
	return d.runner.Run(ctx, nil, io.Discard, d.log, args...)
}

// Run runs c in the foreground, removes it when it exits, and returns an
// error when it fails.
func (d *Containers) Run(ctx context.Context, c Container, stdout, stderr io.Writer) error {
	args, err := c.runArgs("--rm")
	if err != nil {
		return err
	}

	return d.runner.Run(ctx, nil, stdout, stderr, args...)
}

// Exec runs a command in the running container name. With stdin set, the
// command reads it; envFile, when set, gives it variables.
func (d *Containers) Exec(
	ctx context.Context, name, envFile string, stdin io.Reader, stdout, stderr io.Writer, cmd ...string,
) error {
	args := []string{"exec"}
	if stdin != nil {
		args = append(args, "--interactive")
	}

	if envFile != "" {
		args = append(args, "--env-file", envFile)
	}

	return d.runner.Run(ctx, stdin, stdout, stderr, append(append(args, name), cmd...)...)
}

// Remove stops and removes the container name with its anonymous volumes.
// A container that is gone already is no error.
func (d *Containers) Remove(ctx context.Context, name string) error {
	var stderr strings.Builder

	err := d.runner.Run(ctx, nil, io.Discard, &stderr, "rm", "--force", "--volumes", name)
	if err != nil && !strings.Contains(stderr.String(), "No such container") {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return nil
}
