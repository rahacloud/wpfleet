package docker_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/infra/docker"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// busybox is the image of the refused containers.
const busybox = "busybox"

// errExit is a failing docker command.
var errExit = errors.New("exit status 1")

// recorder records docker invocations and what they read, and answers rm
// with stderr when it is set.
type recorder struct {
	calls    []string
	stdin    []string
	rmStderr string
}

func (r *recorder) Run(_ context.Context, stdin io.Reader, _, stderr io.Writer, args ...string) error {
	r.calls = append(r.calls, strings.Join(args, " "))

	if stdin != nil {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return fmt.Errorf("reading stdin: %w", err)
		}

		r.stdin = append(r.stdin, string(b))
	}

	if args[0] == "rm" && r.rmStderr != "" {
		_, _ = io.WriteString(stderr, r.rmStderr)

		return errExit
	}

	return nil
}

func TestContainers(t *testing.T) {
	t.Parallel()

	r := &recorder{calls: nil, stdin: nil, rmStderr: ""}
	d := docker.NewContainers(r, io.Discard)
	ctx := t.Context()

	db := docker.Container{
		Name:       "wpfleet-clone-blog-1",
		Image:      "docker.io/library/mariadb:11.8",
		Network:    "none",
		EnvFile:    "/tmp/w/db.env",
		Mounts:     nil,
		Tmpfs:      []string{"/var/lib/mysql"},
		Entrypoint: "",
		Args:       nil,
	}
	testutil.NoError(t, d.Start(ctx, db))

	wp := docker.Container{
		Name:    "",
		Image:   "docker.io/library/wordpress:7.2.0-php8.5-apache",
		Network: "container:wpfleet-clone-blog-1",
		EnvFile: "",
		Mounts: []docker.Mount{
			{Source: "/tmp/w/wp-config.php", Target: "/usr/src/wordpress/wp-config.php", ReadOnly: true},
		},
		Tmpfs:      nil,
		Entrypoint: "php",
		Args:       []string{"/opt/wp-cli.phar", "--info"},
	}
	testutil.NoError(t, d.Run(ctx, wp, io.Discard, io.Discard))
	testutil.NoError(t, d.Exec(ctx, "wpfleet-clone-blog-1", "/tmp/w/client.env", strings.NewReader("SELECT 1"),
		io.Discard, io.Discard, "mariadb", "wordpress"))
	testutil.NoError(t, d.Remove(ctx, "wpfleet-clone-blog-1"))

	testutil.DeepEqual(t, "calls", r.calls, []string{
		"run --detach --name wpfleet-clone-blog-1 --network none --env-file /tmp/w/db.env --tmpfs /var/lib/mysql " +
			"docker.io/library/mariadb:11.8",
		"run --rm --network container:wpfleet-clone-blog-1 --mount " +
			"type=bind,source=/tmp/w/wp-config.php,target=/usr/src/wordpress/wp-config.php,readonly " +
			"--entrypoint php docker.io/library/wordpress:7.2.0-php8.5-apache /opt/wp-cli.phar --info",
		"exec --interactive --env-file /tmp/w/client.env wpfleet-clone-blog-1 mariadb wordpress",
		"rm --force --volumes wpfleet-clone-blog-1",
	})
	testutil.DeepEqual(t, "stdin", r.stdin, []string{"SELECT 1"})
}

func TestContainersRefuse(t *testing.T) {
	t.Parallel()

	d := docker.NewContainers(&recorder{calls: nil, stdin: nil, rmStderr: ""}, io.Discard)

	//nolint:exhaustruct_v5 // the test leaves out what it refuses
	for name, c := range map[string]docker.Container{
		"no image":        {Name: "a"},
		"no name":         {Image: busybox},
		"comma in mount":  {Name: "a", Image: busybox, Mounts: []docker.Mount{{Source: "/a,b", Target: "/x"}}},
		"mount no target": {Name: "a", Image: busybox, Mounts: []docker.Mount{{Source: "/a"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			testutil.ErrorIs(t, d.Start(t.Context(), c), docker.ErrInvalidContainer)
		})
	}
}

func TestRemoveGone(t *testing.T) {
	t.Parallel()

	gone := &recorder{calls: nil, stdin: nil, rmStderr: "Error response from daemon: No such container: x"}
	testutil.NoError(t, docker.NewContainers(gone, io.Discard).Remove(t.Context(), "x"))

	failing := &recorder{calls: nil, stdin: nil, rmStderr: "Cannot connect to the Docker daemon"}
	err := docker.NewContainers(failing, io.Discard).Remove(t.Context(), "x")
	testutil.ErrorIs(t, err, errExit)
	testutil.Contains(t, "message", err.Error(), "Cannot connect to the Docker daemon")
}
