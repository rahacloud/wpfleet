package ops_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

const healthNS = "wp-staging"

// errNoMetricsServer is what the fake metrics API refuses with.
var errNoMetricsServer = errors.New("the server could not find the requested resource")

// fakeMetrics is a metrics API with fixed usage, or an error.
type fakeMetrics struct {
	usage map[string]map[string]kube.Usage
	err   error
}

func (m fakeMetrics) SiteMetrics(context.Context, string) (map[string]map[string]kube.Usage, error) {
	return m.usage, m.err
}

// sitePod is a pod of blog with the wordpress container asking for 100m and
// 256Mi with a 512Mi limit, its state left to the test.
func sitePod(name string, created time.Time) *corev1.Pod {
	p := kubetest.RunningPod(healthNS, "blog", name)
	p.CreationTimestamp = metav1.NewTime(created)
	p.Spec.NodeName = "node-a"
	p.Spec.Containers[0].Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse("100m"), corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
		Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")},
		Claims: nil,
	}

	return p
}

// warning is a Warning event about an object.
func warning(name, kind, object, reason string, at time.Time) *corev1.Event {
	//nolint:exhaustruct_v5 // the fields SiteHealth reads
	return &corev1.Event{
		Name: name, Namespace: healthNS,
		InvolvedObject: corev1.ObjectReference{Kind: kind, Name: object, Namespace: healthNS},
		Type:           corev1.EventTypeWarning, Reason: reason, Message: reason + " happened",
		LastTimestamp: metav1.NewTime(at), Count: 2,
	}
}

// healthObjects are blog's objects in the health test: a ready pod that was
// OOM-killed once, a crashing pod, one no node can take, a ReplicaSet, and
// events about them, an older pod, the Deployment, the claim and another
// site.
func healthObjects(now time.Time) []runtime.Object {
	ready := sitePod("blog-abc-1", now.Add(-time.Hour))
	//nolint:exhaustruct_v5 // a container's readiness, restarts and last end
	ready.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: kube.WordPressContainer, Ready: true, RestartCount: 2,
		//nolint:exhaustruct_v5 // a termination's reason, exit code and time
		LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			Reason: "OOMKilled", ExitCode: 137, FinishedAt: metav1.NewTime(now.Add(-10 * time.Minute)),
		}},
	}}

	crashing := sitePod("blog-abc-2", now.Add(-time.Minute))
	crashing.Status.Conditions = nil
	//nolint:exhaustruct_v5 // a container's restarts and why it waits
	crashing.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: kube.WordPressContainer, RestartCount: 5,
		//nolint:exhaustruct_v5 // a waiting reason and message
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
			Reason: "CrashLoopBackOff", Message: "back-off 5m0s restarting failed container",
		}},
	}}

	pending := sitePod("blog-abc-3", now)
	pending.Spec.NodeName = ""
	pending.Status.Phase = corev1.PodPending
	//nolint:exhaustruct_v5 // the condition the scheduler sets
	pending.Status.Conditions = []corev1.PodCondition{{
		Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: "Unschedulable",
		Message: "0/3 nodes are available: 3 Insufficient memory.",
	}}

	//nolint:exhaustruct_v5 // a ReplicaSet of the site, by its labels
	rs := &appsv1.ReplicaSet{
		Name: "blog-abc", Namespace: healthNS, Labels: map[string]string{kube.LabelInstance: historySite},
	}

	normal := warning("e-normal", "Pod", "blog-abc-1", "Pulled", now)
	normal.Type = corev1.EventTypeNormal

	return []runtime.Object{
		ready, crashing, pending, rs, normal,
		warning("e-pod", "Pod", "blog-abc-2", "BackOff", now.Add(-time.Minute)),
		warning("e-old-pod", "Pod", "blog-abc-gone", "Unhealthy", now.Add(-2*time.Minute)),
		warning("e-deploy", "Deployment", "blog", "ProgressDeadlineExceeded", now.Add(-3*time.Minute)),
		warning("e-claim", "PersistentVolumeClaim", "blog-uploads", "ProvisioningFailed", now.Add(-4*time.Minute)),
		warning("e-shop", "Pod", "shop-abc-1", "BackOff", now),
	}
}

func TestSiteHealth(t *testing.T) {
	t.Parallel()

	env, site, _ := maintEnv(t, "", "")
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	objects := healthObjects(now)

	usage := map[string]map[string]kube.Usage{
		"blog-abc-1": {kube.WordPressContainer: {CPU: resource.MustParse("25m"), Memory: resource.MustParse("300Mi")}},
	}

	h, err := ops.SiteHealth(t.Context(), env, site, ops.HealthOptions{
		Cluster: kubetest.New(healthNS, objects...).Client, Metrics: fakeMetrics{usage: usage, err: nil},
	})
	testutil.NoError(t, err)

	testutil.Equal(t, "state", h.State, ops.SiteDegraded)
	testutil.True(t, "metrics read", h.Metrics)
	testutil.Equal(t, "pods", len(h.Pods), 3)

	p := h.Pods[0]
	testutil.Equal(t, "ready state", p.State, ops.PodReady)
	testutil.Equal(t, "restarts", p.Restarts, int32(2))
	testutil.Equal(t, "termination", *p.LastTermination, ops.Termination{
		Container: kube.WordPressContainer, Reason: "OOMKilled", ExitCode: 137, At: now.Add(-10 * time.Minute),
	})
	testutil.Equal(t, "cpu", p.Containers[0].CPU, ops.Resource{Usage: "25m", Request: "100m", Limit: ""})
	testutil.Equal(t, "memory", p.Containers[0].Memory, ops.Resource{Usage: "300Mi", Request: "256Mi", Limit: "512Mi"})

	testutil.Equal(t, "crashing", h.Pods[1].State, ops.PodCrashing)
	testutil.Equal(t, "crash reason", h.Pods[1].Reason, "CrashLoopBackOff")
	testutil.Equal(t, "no usage measured", h.Pods[1].Containers[0].CPU.Usage, "")
	testutil.Equal(t, "unschedulable", h.Pods[2].State, ops.PodUnschedulable)

	reasons := make([]string, 0, len(h.Events))
	for _, e := range h.Events {
		reasons = append(reasons, e.Reason)
	}

	testutil.Equal(t, "events, newest first", strings.Join(reasons, ","),
		"BackOff,Unhealthy,ProgressDeadlineExceeded,ProvisioningFailed")
}

func TestSiteHealthWithoutMetrics(t *testing.T) {
	t.Parallel()

	env, site, _ := maintEnv(t, "", "")
	cluster := kubetest.New(healthNS)
	env.Kube = cluster

	h, err := ops.SiteHealth(t.Context(), env, site, ops.HealthOptions{Cluster: cluster.Client, Metrics: nil})
	testutil.NoError(t, err)
	testutil.True(t, "no metrics", !h.Metrics)
	testutil.True(t, "the reason", strings.Contains(h.MetricsError, kube.ErrNoMetrics.Error()))
	testutil.Equal(t, "no pods", h.State, ops.SiteNoPods)
	testutil.True(t, "empty lists, not null in JSON", h.Pods != nil && h.Events != nil)

	h, err = ops.SiteHealth(t.Context(), env, site, ops.HealthOptions{
		Cluster: cluster.Client, Metrics: fakeMetrics{usage: nil, err: errNoMetricsServer},
	})
	testutil.NoError(t, err)
	testutil.Equal(t, "refused", h.MetricsError, errNoMetricsServer.Error())
}

// deployment is blog's Deployment with one replica at generation 2, its
// rollout at the given observed generation and counts.
func deployment(observed int64, updated, available int32) *appsv1.Deployment {
	//nolint:exhaustruct_v5 // the fields a rollout's status reads
	return &appsv1.Deployment{
		Name: historySite, Namespace: healthNS, Generation: 2,
		Spec: appsv1.DeploymentSpec{Replicas: new(int32(1))},
		Status: appsv1.DeploymentStatus{
			ObservedGeneration: observed, Replicas: updated, UpdatedReplicas: updated, AvailableReplicas: available,
		},
	}
}

func TestRestart(t *testing.T) {
	t.Parallel()

	env, site, _ := maintEnv(t, "", "")
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	cluster := kubetest.New(healthNS, deployment(1, 0, 0))

	// The controller: once the patch is seen and Restart has said that it
	// waits, a new pod from the restarted template is ready and the rollout
	// is done. Finishing before Restart's first poll would leave it nothing
	// to wait for, and the test failed that way now and then.
	ctx := t.Context()

	var l logs

	go func() {
		for ctx.Err() == nil {
			//nolint:exhaustruct_v5 // get options are all optional
			d, err := cluster.Clientset.AppsV1().Deployments(healthNS).Get(ctx, "blog", metav1.GetOptions{})
			if err == nil && d.Spec.Template.Annotations[ops.RestartedAtAnnotation] != "" &&
				strings.Contains(l.String(), "waiting: ") {
				p := kubetest.RunningPod(healthNS, "blog", "blog-new-1")
				p.Annotations = map[string]string{ops.RestartedAtAnnotation: d.Spec.Template.Annotations[ops.RestartedAtAnnotation]}

				//nolint:exhaustruct_v5 // create options are all optional
				_, _ = cluster.Clientset.CoreV1().Pods(healthNS).Create(ctx, p, metav1.CreateOptions{})
				d.Status = deployment(2, 1, 1).Status

				//nolint:exhaustruct_v5 // update options are all optional
				_, _ = cluster.Clientset.AppsV1().Deployments(healthNS).UpdateStatus(ctx, d, metav1.UpdateOptions{})

				return
			}

			time.Sleep(5 * time.Millisecond)
		}
	}()

	res, err := ops.Restart(t.Context(), env, site, ops.RestartOptions{
		Cluster: cluster.Client, Timeout: 5 * time.Second, Poll: 10 * time.Millisecond, Now: func() time.Time { return now },
	}, l.progress())
	testutil.NoError(t, err)
	testutil.Equal(t, "deployment", res.Deployment, "blog")
	testutil.Equal(t, "restarted at", res.RestartedAt, now)
	testutil.Equal(t, "new pods", strings.Join(res.Pods, ","), "blog-new-1")
	testutil.True(t, "says it waited", strings.Contains(l.String(), "waiting: "))
	testutil.True(t, "says it rolled out", strings.Contains(l.String(), "rolled out"))
}

func TestRestartFails(t *testing.T) {
	t.Parallel()

	env, site, _ := maintEnv(t, "", "")
	opts := func(c ops.Cluster) ops.RestartOptions {
		return ops.RestartOptions{Cluster: c, Timeout: 100 * time.Millisecond, Poll: 10 * time.Millisecond, Now: nil}
	}

	_, err := ops.Restart(t.Context(), env, site, opts(kubetest.New(healthNS).Client), nil)
	testutil.True(t, "no deployment: "+errString(err), errors.Is(err, ops.ErrNoDeployment))

	crashing := kubetest.RunningPod(healthNS, "blog", "blog-abc-1")
	crashing.Status.Conditions = nil
	//nolint:exhaustruct_v5 // why the container waits
	crashing.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: kube.WordPressContainer,
		//nolint:exhaustruct_v5 // a waiting reason
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
	}}

	cluster := kubetest.New(healthNS, deployment(2, 1, 0), crashing)

	_, err = ops.Restart(t.Context(), env, site, opts(cluster.Client), nil)
	testutil.True(t, "timeout: "+errString(err), errors.Is(err, ops.ErrRestartTimeout))
	testutil.True(t, "names the crash: "+errString(err), strings.Contains(err.Error(), "crashing (CrashLoopBackOff)"))

	stuck := deployment(2, 1, 0)
	//nolint:exhaustruct_v5 // the condition the controller sets
	stuck.Status.Conditions = []appsv1.DeploymentCondition{{
		Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded",
		Message: `ReplicaSet "blog-abc" has timed out progressing.`,
	}}

	_, err = ops.Restart(t.Context(), env, site, opts(kubetest.New(healthNS, stuck).Client), nil)
	testutil.True(t, "deadline: "+errString(err), errors.Is(err, ops.ErrRolloutFailed))

	paused := deployment(2, 1, 1)
	paused.Spec.Paused = true
	cluster = kubetest.New(healthNS, paused)

	_, err = ops.Restart(t.Context(), env, site, opts(cluster.Client), nil)
	testutil.True(t, "paused: "+errString(err), errors.Is(err, ops.ErrPaused))

	//nolint:exhaustruct_v5 // get options are all optional
	d, err := cluster.Clientset.AppsV1().Deployments(healthNS).Get(t.Context(), historySite, metav1.GetOptions{})
	testutil.NoError(t, err)
	testutil.Equal(t, "not patched", d.Spec.Template.Annotations[ops.RestartedAtAnnotation], "")
}

// errString is err's text, or "<nil>".
func errString(err error) string {
	if err == nil {
		return "<nil>"
	}

	return err.Error()
}
