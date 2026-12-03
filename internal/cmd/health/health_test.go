package health_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/cmd/health"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

const namespace = "wp-staging"

// now is the tests' clock.
func now() time.Time {
	return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
}

// fakeMetrics is a metrics API with fixed usage.
type fakeMetrics map[string]map[string]kube.Usage

func (m fakeMetrics) SiteMetrics(context.Context, string) (map[string]map[string]kube.Usage, error) {
	return m, nil
}

// fleetDir writes a fleet with blog in staging, and a kubeconfig that
// nothing contacts.
func fleetDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "wpfleet.yaml",
		"environments:\n  - name: staging\n    namespace: wp-staging\n    kubeconfig: kubeconfig\n")
	testutil.WriteFile(t, dir, "kubeconfig", `apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://k8s.example.com:6443"}}]
users: [{name: u, user: {token: not-a-real-token}}]
contexts: [{name: c, context: {cluster: c, user: u}}]
current-context: c
`)
	testutil.WriteFile(t, dir, "environments/staging/blog.yaml", "site: blog\n")

	return dir
}

// run runs wpfleet with args against cluster and metrics, and returns
// stdout and stderr.
func run(t *testing.T, cluster ops.Cluster, metrics kube.Metrics, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	//nolint:exhaustruct_v5 // a test root needs only these
	root := &cli.Command{
		Name:           "wpfleet",
		Flags:          cmdutil.GlobalFlags(),
		Writer:         &stdout,
		ErrWriter:      &stderr,
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Commands:       health.NewTestCommands(cluster, metrics, now),
	}

	argv := append([]string{"wpfleet", "--fleet", fleetDir(t), "--env", "staging"}, args...)

	err := root.Run(t.Context(), argv)
	if err != nil {
		return stdout.String(), stderr.String(), fmt.Errorf("running: %w", err)
	}

	return stdout.String(), stderr.String(), nil
}

// crashingPod is a pod of blog that was OOM-killed and now waits to start
// again.
func crashingPod() *corev1.Pod {
	p := kubetest.RunningPod(namespace, "blog", "blog-abc-1")
	p.CreationTimestamp = metav1.NewTime(now().Add(-3*time.Hour - 20*time.Minute))
	p.Spec.NodeName = "node-a"
	p.Status.Conditions = nil
	p.Spec.Containers[0].Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")},
		Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")},
		Claims:   nil,
	}
	//nolint:exhaustruct_v5 // restarts, why it waits and how it last ended
	p.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: kube.WordPressContainer, RestartCount: 4,
		//nolint:exhaustruct_v5 // a waiting reason
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
		//nolint:exhaustruct_v5 // a termination's reason, exit code and time
		LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			Reason: "OOMKilled", ExitCode: 137, FinishedAt: metav1.NewTime(now().Add(-2 * time.Minute)),
		}},
	}}

	return p
}

func TestStatus(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // the fields the event table reads
	event := &corev1.Event{
		Name: "e1", Namespace: namespace, Type: corev1.EventTypeWarning, Reason: "BackOff", Count: 7,
		Message:        "Back-off restarting failed container wordpress",
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "blog-abc-1", Namespace: namespace},
		LastTimestamp:  metav1.NewTime(now().Add(-time.Minute)),
	}
	cluster := kubetest.New(namespace, crashingPod(), event).Client
	metrics := fakeMetrics{"blog-abc-1": {kube.WordPressContainer: {
		CPU: resource.MustParse("5m"), Memory: resource.MustParse("500Mi"),
	}}}

	out, stderr, err := run(t, cluster, metrics, "status", "blog")
	testutil.NoError(t, err)
	testutil.Contains(t, "table", out,
		"blog in staging: down",
		"crashing (CrashLoopBackOff)", "3h20m", "node-a",
		"5m/-/-", "500Mi/256Mi/512Mi", "OOMKilled (exit 137) 2m ago",
		"Pod/blog-abc-1", "BackOff", "Back-off restarting failed container wordpress")
	testutil.Equal(t, "stderr", stderr, "")

	out, _, err = run(t, cluster, metrics, "--output", "json", "status", "blog")
	testutil.NoError(t, err)

	var h ops.Health

	testutil.NoError(t, json.Unmarshal([]byte(out), &h))
	testutil.Equal(t, "json state", h.State, ops.SiteDown)
	testutil.Equal(t, "json events", len(h.Events), 1)
}

func TestStatusWithoutMetrics(t *testing.T) {
	t.Parallel()

	cluster := kubetest.New(namespace, crashingPod()).Client

	out, stderr, err := run(t, cluster, nil, "status", "blog")
	testutil.NoError(t, err)
	testutil.Contains(t, "unknown usage", out, "?/-/-", "?/256Mi/512Mi")
	testutil.Contains(t, "says why", stderr, "metrics unavailable:")
}

func TestRestart(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // a Deployment whose rollout is already done
	done := &appsv1.Deployment{
		Name: "blog", Namespace: namespace, Generation: 1,
		Status: appsv1.DeploymentStatus{ObservedGeneration: 1, Replicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1},
	}
	cluster := kubetest.New(namespace, []runtime.Object{done}...)

	out, stderr, err := run(t, cluster.Client, nil, "restart", "blog")
	testutil.NoError(t, err)
	testutil.Contains(t, "result", out, "Restarted blog in staging at 2026-12-03 10:00:00 UTC")
	testutil.Contains(t, "progress on stderr", stderr, "deployment blog restarted at 2026-12-03T10:00:00Z")

	//nolint:exhaustruct_v5 // get options are all optional
	d, err := cluster.Clientset.AppsV1().Deployments(namespace).Get(t.Context(), "blog", metav1.GetOptions{})
	testutil.NoError(t, err)
	testutil.Equal(t, "annotation", d.Spec.Template.Annotations[ops.RestartedAtAnnotation], "2026-12-03T10:00:00Z")

	_, _, err = run(t, kubetest.New(namespace).Client, nil, "restart", "--timeout", "1s", "blog")
	testutil.True(t, "no deployment", errors.Is(err, ops.ErrNoDeployment))
}

func TestAge(t *testing.T) {
	t.Parallel()

	for d, want := range map[time.Duration]string{
		-time.Second:                 "0s",
		45 * time.Second:             "45s",
		12 * time.Minute:             "12m",
		3 * time.Hour:                "3h",
		3*time.Hour + 20*time.Minute: "3h20m",
		50 * time.Hour:               "2d",
	} {
		testutil.Equal(t, d.String(), health.Age(d), want)
	}
}
