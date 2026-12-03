package ops

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
)

// MaxHealthEvents is how many Warning events SiteHealth returns, newest
// first.
const MaxHealthEvents = 10

// The states of a site as a whole.
const (
	// SiteHealthy is a site whose pods are all ready.
	SiteHealthy SiteState = "healthy"
	// SiteDegraded is a site with some pods ready and others not.
	SiteDegraded SiteState = "degraded"
	// SiteDown is a site with pods, none of them ready.
	SiteDown SiteState = "down"
	// SiteNoPods is a site without any pod: not installed, scaled to zero,
	// or its pods not made yet.
	SiteNoPods SiteState = "no-pods"
)

// SiteState says in a word how a site is doing.
type SiteState string

// The states of one pod, from the worst on: the first that fits is the
// pod's.
const (
	// PodStopping is a pod being deleted.
	PodStopping PodState = "stopping"
	// PodUnschedulable is a pod no node can take: too little CPU or memory
	// free, or its volume bound to a node that cannot take it.
	PodUnschedulable PodState = "unschedulable"
	// PodCrashing is a pod whose container keeps exiting, so the kubelet
	// waits longer and longer before it starts it again (CrashLoopBackOff).
	PodCrashing PodState = "crashing"
	// PodImageError is a pod whose image cannot be pulled.
	PodImageError PodState = "image-error"
	// PodConfigError is a pod whose container cannot be made, usually for a
	// missing Secret or ConfigMap.
	PodConfigError PodState = "config-error"
	// PodFailed is a pod that ended in failure, such as an evicted one.
	PodFailed PodState = "failed"
	// PodCompleted is a pod whose containers all exited.
	PodCompleted PodState = "completed"
	// PodNotReady is a running pod whose readiness check fails.
	PodNotReady PodState = "not-ready"
	// PodStarting is a pod still being set up: pulling its image, running
	// its init containers or starting.
	PodStarting PodState = "starting"
	// PodReady is a running pod that answers.
	PodReady PodState = "ready"
)

// PodState says in a word what a pod is doing.
type PodState string

// Health is how a site in one environment is doing: its pods, what they use
// and the cluster's recent warnings about them.
type Health struct {
	// Site, Env and Namespace name the site.
	Site      string `json:"site"`
	Env       string `json:"env"`
	Namespace string `json:"namespace"`
	// State is the site as a whole.
	State SiteState `json:"state"`
	// Pods are the site's pods, backup pods left out, by name.
	Pods []PodHealth `json:"pods"`
	// Metrics says the usage of the containers was read; MetricsError says
	// why it was not, when the metrics API is missing or refused.
	Metrics      bool   `json:"metrics"`
	MetricsError string `json:"metricsError,omitempty"`
	// Events are the newest Warning events of the site's pods, Deployment,
	// ReplicaSets and uploads claim, at most MaxHealthEvents; EventsError
	// says why they could not be read.
	Events      []HealthEvent `json:"events"`
	EventsError string        `json:"eventsError,omitempty"`
}

// PodHealth is one pod of a site.
type PodHealth struct {
	// Name is the pod's name.
	Name string `json:"name"`
	// Node is the node it runs on; empty while it is not scheduled.
	Node string `json:"node"`
	// Phase is the pod's phase as Kubernetes names it, e.g. Running.
	Phase string `json:"phase"`
	// Ready says the pod answers.
	Ready bool `json:"ready"`
	// State says what the pod is doing; Reason is Kubernetes' own word for
	// it, such as CrashLoopBackOff, and Message its explanation, when there
	// is one.
	State   PodState `json:"state"`
	Reason  string   `json:"reason,omitempty"`
	Message string   `json:"message,omitempty"`
	// Restarts counts the restarts of all its containers.
	Restarts int32 `json:"restarts"`
	// Created is when the pod was made.
	Created time.Time `json:"created"`
	// LastTermination is the latest time one of its containers ended, and
	// why; nil when none has.
	LastTermination *Termination `json:"lastTermination"`
	// Containers are its containers, in the pod's order.
	Containers []ContainerHealth `json:"containers"`
}

// Termination is how a container last ended.
type Termination struct {
	// Container is the container that ended.
	Container string `json:"container"`
	// Reason is Kubernetes' word for it: OOMKilled, Error, Completed.
	Reason string `json:"reason"`
	// ExitCode is the container's exit code.
	ExitCode int32 `json:"exitCode"`
	// At is when it ended.
	At time.Time `json:"at"`
}

// ContainerHealth is one container of a pod, with what it uses beside what
// it asked for.
type ContainerHealth struct {
	// Name is the container's name.
	Name string `json:"name"`
	// Ready says the container passes its readiness check.
	Ready bool `json:"ready"`
	// Restarts counts its restarts.
	Restarts int32 `json:"restarts"`
	// CPU and Memory are its usage, request and limit.
	CPU    Resource `json:"cpu"`
	Memory Resource `json:"memory"`
}

// Resource is a container's usage of one resource with its request and
// limit, CPU in millicores ("250m") and memory in mebibytes ("512Mi"); an
// empty field is not known or not set.
type Resource struct {
	Usage   string `json:"usage,omitempty"`
	Request string `json:"request,omitempty"`
	Limit   string `json:"limit,omitempty"`
}

// HealthEvent is one Warning event about the site.
type HealthEvent struct {
	// Time is when it last happened.
	Time time.Time `json:"time"`
	// Kind and Name are the object it is about, e.g. Pod and blog-7d9f-x2.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Reason is the event's reason, e.g. BackOff or FailedScheduling.
	Reason string `json:"reason"`
	// Message is what the cluster said.
	Message string `json:"message"`
	// Count is how many times it happened; at least 1.
	Count int32 `json:"count"`
}

// HealthOptions are the options of SiteHealth.
type HealthOptions struct {
	// Cluster reads the site's pods, ReplicaSets and events; nil uses the
	// environment's kube client.
	Cluster Cluster
	// Metrics reads the containers' usage; nil uses the environment's kube
	// client when it has a metrics API.
	Metrics kube.Metrics
}

// SiteHealth reads how a site is doing: each pod's state, restarts, last
// termination and its containers' usage against their requests and limits,
// and the site's newest Warning events. Only the pods must be read: when the
// metrics API is missing or refuses, Metrics is false with the reason, and
// when the events cannot be read, EventsError says why.
func SiteHealth(ctx context.Context, env *Env, site fleet.Site, opts HealthOptions) (Health, error) {
	v, err := env.ChartValues(site)
	if err != nil {
		return Health{}, err
	}

	cluster := opts.Cluster
	if cluster == nil {
		cluster, err = kubeCluster(env)
		if err != nil {
			return Health{}, err
		}
	}

	ns := env.Env.Namespace
	pods, err := cluster.SitePods(ctx, site.Name)
	if err != nil {
		return Health{}, err
	}

	// Empty lists, not null, so that the JSON of `wpfleet status` always has
	// arrays to read.
	out := Health{
		Site: site.Name, Env: env.Env.Name, Namespace: ns, State: SiteNoPods, Pods: make([]PodHealth, 0, len(pods)),
		Metrics: false, MetricsError: "", Events: []HealthEvent{}, EventsError: "",
	}

	usage, err := siteUsage(ctx, env, site.Name, opts.Metrics)
	if err != nil {
		out.MetricsError = err.Error()
	} else {
		out.Metrics = true
	}

	for _, p := range pods {
		out.Pods = append(out.Pods, podHealth(p, usage[p.Name]))
	}

	out.State = siteState(out.Pods)

	events, err := siteEvents(ctx, cluster, ns, site.Name, fullname(v), claimName(v), pods)
	if err != nil {
		out.EventsError = err.Error()
	} else {
		out.Events = events
	}

	return out, nil
}

// siteUsage reads the usage of the site's containers through m, else the
// environment's client.
func siteUsage(ctx context.Context, env *Env, site string, m kube.Metrics) (map[string]map[string]kube.Usage, error) {
	if m == nil {
		var ok bool

		m, ok = env.Kube.(kube.Metrics)
		if !ok {
			return nil, kube.ErrNoMetrics
		}
	}

	return m.SiteMetrics(ctx, site)
}

// siteState is the state of a site from its pods'.
func siteState(pods []PodHealth) SiteState {
	ready := 0

	for _, p := range pods {
		if p.Ready {
			ready++
		}
	}

	switch {
	case len(pods) == 0:
		return SiteNoPods
	case ready == len(pods):
		return SiteHealthy
	case ready > 0:
		return SiteDegraded
	default:
		return SiteDown
	}
}

// podHealth reads one pod, with the usage of its containers by name.
func podHealth(p corev1.Pod, usage map[string]kube.Usage) PodHealth {
	h := PodHealth{
		Name: p.Name, Node: p.Spec.NodeName, Phase: string(p.Status.Phase), Ready: kube.Ready(p),
		State: "", Reason: "", Message: "", Restarts: 0, Created: p.CreationTimestamp.UTC(),
		LastTermination: lastTermination(p), Containers: nil,
	}

	statuses := map[string]corev1.ContainerStatus{}
	for _, s := range p.Status.ContainerStatuses {
		statuses[s.Name] = s
		h.Restarts += s.RestartCount
	}

	for _, c := range p.Spec.Containers {
		s := statuses[c.Name]
		u, measured := usage[c.Name]
		h.Containers = append(h.Containers, ContainerHealth{
			Name: c.Name, Ready: s.Ready, Restarts: s.RestartCount,
			CPU:    resourceOf(c.Resources, corev1.ResourceCPU, u.CPU, measured, millicores),
			Memory: resourceOf(c.Resources, corev1.ResourceMemory, u.Memory, measured, mebibytes),
		})
	}

	h.State, h.Reason, h.Message = podState(p)

	return h
}

// resourceOf is one resource of a container: its usage when measured, its
// request and its limit, each written by format.
func resourceOf(
	req corev1.ResourceRequirements, name corev1.ResourceName, used resource.Quantity, measured bool,
	format func(resource.Quantity) string,
) Resource {
	r := Resource{Usage: "", Request: "", Limit: ""}

	if measured {
		r.Usage = format(used)
	}

	if q, ok := req.Requests[name]; ok {
		r.Request = format(q)
	}

	if q, ok := req.Limits[name]; ok {
		r.Limit = format(q)
	}

	return r
}

// millicores writes a CPU quantity in millicores, rounded up.
func millicores(q resource.Quantity) string {
	return fmt.Sprintf("%dm", q.MilliValue())
}

// mebibytes writes a memory quantity in mebibytes, rounded to the nearest.
func mebibytes(q resource.Quantity) string {
	const mi = 1 << 20

	return fmt.Sprintf("%dMi", (q.Value()+mi/2)/mi)
}

// podState says what a pod is doing, with Kubernetes' reason and message
// for it. A container that is waiting says more than the phase: a pod in
// CrashLoopBackOff is Running, and one whose image cannot be pulled is
// Pending.
func podState(p corev1.Pod) (PodState, string, string) {
	if p.DeletionTimestamp != nil {
		return PodStopping, "", ""
	}

	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
			return PodUnschedulable, c.Reason, c.Message
		}
	}

	statuses := slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses)

	if state, reason, message, ok := waitingState(statuses); ok {
		return state, reason, message
	}

	return phaseState(p, statuses)
}

// phaseState is the state of a pod none of whose containers fails: what its
// phase and readiness say, and while it starts, what it waits for.
func phaseState(p corev1.Pod, statuses []corev1.ContainerStatus) (PodState, string, string) {
	switch p.Status.Phase {
	case corev1.PodFailed:
		return PodFailed, p.Status.Reason, p.Status.Message
	case corev1.PodSucceeded:
		return PodCompleted, p.Status.Reason, p.Status.Message
	case corev1.PodRunning:
		if kube.Ready(p) {
			return PodReady, "", ""
		}

		return PodNotReady, "", ""
	case corev1.PodPending, corev1.PodUnknown:
	}

	for _, s := range statuses {
		if w := s.State.Waiting; w != nil {
			return PodStarting, w.Reason, w.Message
		}
	}

	return PodStarting, "", ""
}

// waitingState is the state of a pod one of whose containers waits for a
// reason that is a failure: a crash loop, an image that cannot be pulled, a
// container that cannot be made. False when none does.
func waitingState(statuses []corev1.ContainerStatus) (PodState, string, string, bool) {
	failures := map[string]PodState{
		"CrashLoopBackOff":           PodCrashing,
		"ImagePullBackOff":           PodImageError,
		"ErrImagePull":               PodImageError,
		"InvalidImageName":           PodImageError,
		"ErrImageNeverPull":          PodImageError,
		"CreateContainerConfigError": PodConfigError,
		"CreateContainerError":       PodConfigError,
	}

	for _, s := range statuses {
		if w := s.State.Waiting; w != nil {
			if state, ok := failures[w.Reason]; ok {
				return state, w.Reason, w.Message, true
			}
		}
	}

	return "", "", "", false
}

// lastTermination is the latest end of one of the pod's containers: the
// one before the current run, or the current one when the container is
// stopped now.
func lastTermination(p corev1.Pod) *Termination {
	var last *Termination

	for _, s := range p.Status.ContainerStatuses {
		for _, t := range []*corev1.ContainerStateTerminated{s.State.Terminated, s.LastTerminationState.Terminated} {
			if t == nil || (last != nil && !t.FinishedAt.After(last.At)) {
				continue
			}

			last = &Termination{Container: s.Name, Reason: t.Reason, ExitCode: t.ExitCode, At: t.FinishedAt.UTC()}
		}
	}

	return last
}

// siteEvents reads the newest Warning events about the site: its pods, the
// pods its ReplicaSets made before (a pod that was replaced has its events
// still), its Deployment, its ReplicaSets and its uploads claim.
func siteEvents(
	ctx context.Context, cluster Cluster, namespace, site, deployment, claim string, pods []corev1.Pod,
) ([]HealthEvent, error) {
	cs := cluster.Clientset()

	//nolint:exhaustruct_v5 // a label selector is the only option needed
	sets, err := cs.AppsV1().ReplicaSets(namespace).List(ctx, metav1.ListOptions{LabelSelector: kube.SiteSelector(site)})
	if err != nil {
		return nil, fmt.Errorf("listing the ReplicaSets of %s: %w", site, err)
	}

	warnings := "type=" + corev1.EventTypeWarning

	//nolint:exhaustruct_v5 // a field selector is the only option needed
	list, err := cs.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{FieldSelector: warnings})
	if err != nil {
		return nil, fmt.Errorf("listing the events of %s: %w", site, err)
	}

	about := eventFilter(deployment, claim, pods, sets.Items)
	out := []HealthEvent{}

	for _, e := range list.Items {
		if e.Type != corev1.EventTypeWarning || !about(e.InvolvedObject) {
			continue
		}

		out = append(out, HealthEvent{
			Time: eventTime(e), Kind: e.InvolvedObject.Kind, Name: e.InvolvedObject.Name,
			Reason: e.Reason, Message: strings.TrimSpace(e.Message), Count: max(e.Count, 1),
		})
	}

	slices.SortStableFunc(out, func(a, b HealthEvent) int { return b.Time.Compare(a.Time) })

	return out[:min(len(out), MaxHealthEvents)], nil
}

// eventFilter reports whether an event's object is one of the site's.
func eventFilter(
	deployment, claim string, pods []corev1.Pod, sets []appsv1.ReplicaSet,
) func(corev1.ObjectReference) bool {
	podNames := map[string]bool{}
	for _, p := range pods {
		podNames[p.Name] = true
	}

	setNames := map[string]bool{}
	for _, rs := range sets {
		setNames[rs.Name] = true
	}

	return func(o corev1.ObjectReference) bool {
		switch o.Kind {
		case "Pod":
			// A pod is named <ReplicaSet>-<suffix>.
			i := strings.LastIndexByte(o.Name, '-')

			return podNames[o.Name] || (i > 0 && setNames[o.Name[:i]])
		case "Deployment":
			return o.Name == deployment
		case "ReplicaSet":
			return setNames[o.Name]
		case "PersistentVolumeClaim":
			return o.Name == claim
		default:
			return false
		}
	}
}

// eventTime is when an event last happened: the newest of the times the
// two event APIs and the old recorders fill in.
func eventTime(e corev1.Event) time.Time {
	times := []time.Time{e.LastTimestamp.Time, e.EventTime.Time, e.FirstTimestamp.Time, e.CreationTimestamp.Time}
	if e.Series != nil {
		times = append(times, e.Series.LastObservedTime.Time)
	}

	return slices.MaxFunc(times, func(a, b time.Time) int { return a.Compare(b) }).UTC()
}

// ErrRolloutFailed is returned when a restart's rollout stops making
// progress, as the Deployment's progress deadline says.
var ErrRolloutFailed = errors.New("the rollout stopped making progress")

// rolloutStatus says whether a Deployment's rollout is done, as kubectl
// rollout status does, and what it waits for when it is not.
func rolloutStatus(d appsv1.Deployment) (bool, string, error) {
	if d.Generation > d.Status.ObservedGeneration {
		return false, "waiting for the Deployment's update to be seen", nil
	}

	for _, c := range d.Status.Conditions {
		if c.Type == appsv1.DeploymentProgressing && c.Reason == "ProgressDeadlineExceeded" {
			return false, "", fmt.Errorf("%w: %s", ErrRolloutFailed, c.Message)
		}
	}

	want := int32(1)
	if d.Spec.Replicas != nil {
		want = *d.Spec.Replicas
	}

	st := d.Status

	switch {
	case st.UpdatedReplicas < want:
		return false, fmt.Sprintf("%d of %d new pods made", st.UpdatedReplicas, want), nil
	case st.Replicas > st.UpdatedReplicas:
		return false, fmt.Sprintf("%d old pods still stopping", st.Replicas-st.UpdatedReplicas), nil
	case st.AvailableReplicas < st.UpdatedReplicas:
		return false, fmt.Sprintf("%d of %d new pods ready", st.AvailableReplicas, st.UpdatedReplicas), nil
	default:
		return true, "", nil
	}
}

// describePods says in one line per pod what the pods are doing, for an
// error that must say why a rollout did not end.
func describePods(pods []PodHealth) string {
	lines := make([]string, 0, len(pods))

	for _, p := range pods {
		line := p.Name + ": " + string(p.State)
		if p.Reason != "" {
			line += " (" + p.Reason + ")"
		}

		if t := p.LastTermination; t != nil {
			line += fmt.Sprintf(", last ended %s with exit code %d", t.Reason, t.ExitCode)
		}

		lines = append(lines, line)
	}

	slices.SortFunc(lines, cmp.Compare)

	return strings.Join(lines, "; ")
}
