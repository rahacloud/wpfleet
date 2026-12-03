package ops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
)

// RestartedAtAnnotation is the pod template annotation kubectl rollout
// restart sets; a new value makes the Deployment replace its pods.
const RestartedAtAnnotation = "kubectl.kubernetes.io/restartedAt"

// RestartFieldManager is the field manager of the restart's patch.
const RestartFieldManager = "wpfleet"

// DefaultRestartTimeout is how long a restart waits for the new pods to be
// ready when the caller does not say.
const DefaultRestartTimeout = 5 * time.Minute

// defaultRestartPoll is how often a restart reads the Deployment.
const defaultRestartPoll = 2 * time.Second

// explainTimeout bounds the read of the pods that says why a restart failed.
const explainTimeout = 10 * time.Second

// ErrNoDeployment is returned when a site has no Deployment to restart.
var ErrNoDeployment = errors.New("the site has no Deployment; deploy it first")

// ErrPaused is returned when a site's Deployment is paused, so a restart
// would replace no pod until someone resumes it.
var ErrPaused = errors.New("the Deployment is paused; resume it with kubectl rollout resume first")

// ErrRestartTimeout is returned when the new pods are not ready in time.
var ErrRestartTimeout = errors.New("the new pods were not ready in time")

// RestartOptions are the options of Restart.
type RestartOptions struct {
	// Cluster reads and patches the site's Deployment; nil uses the
	// environment's kube client.
	Cluster Cluster
	// Timeout bounds the wait for the new pods; 0 is
	// DefaultRestartTimeout.
	Timeout time.Duration
	// Poll is how often the Deployment is read; 0 is two seconds.
	Poll time.Duration
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// RestartResult is what Restart did.
type RestartResult struct {
	// Deployment is the Deployment that was restarted.
	Deployment string `json:"deployment"`
	// RestartedAt is the time written into its pod template.
	RestartedAt time.Time `json:"restartedAt"`
	// Pods are the new pods that are ready, by name.
	Pods []string `json:"pods"`
	// Took is how long the restart took.
	Took time.Duration `json:"took"`
}

// Restart replaces the site's pods the way kubectl rollout restart does: it
// writes the time into the restartedAt annotation of the Deployment's pod
// template, so the Deployment rolls its pods as for a new version, and waits
// until the rollout is done, as kubectl rollout status does, or the timeout.
// Nothing else of the release changes, so the next deploy keeps it. When the
// wait ends without ready pods, the error says what each pod is doing.
// Progress gets what the rollout waits for, as EventLog lines, each once.
func Restart(
	ctx context.Context, env *Env, site fleet.Site, opts RestartOptions, progress Progress,
) (RestartResult, error) {
	v, err := env.ChartValues(site)
	if err != nil {
		return RestartResult{}, err
	}

	cluster := opts.Cluster
	if cluster == nil {
		cluster, err = kubeCluster(env)
		if err != nil {
			return RestartResult{}, err
		}
	}

	now := opts.Now
	if now == nil {
		now = time.Now
	}

	name := fullname(v)
	start := now()
	at := start.UTC().Truncate(time.Second)
	res := RestartResult{Deployment: name, RestartedAt: at, Pods: nil, Took: 0}
	say := func(text string) {
		progress.emit(Event{Kind: EventLog, Env: env.Env.Name, Site: site.Name, Job: "", Namespace: "", Text: text + "\n"})
	}

	err = patchRestart(ctx, cluster, env.Env.Namespace, name, at)
	if err != nil {
		// Nothing was restarted, so the result carries no time.
		res.RestartedAt = time.Time{}

		return res, fmt.Errorf("site %s in %s: %w", site.Name, env.Env.Name, err)
	}

	say(fmt.Sprintf("deployment %s restarted at %s", name, at.Format(time.RFC3339)))

	err = waitRollout(ctx, cluster, env.Env.Namespace, name, opts, say)
	if err != nil {
		return res, explainRollout(ctx, cluster, site, env.Env.Name, err)
	}

	res.Pods, err = restartedPods(ctx, cluster, site.Name, at)
	if err != nil {
		return res, err
	}

	res.Took = now().Sub(start)
	say(fmt.Sprintf("deployment %s rolled out", name))

	return res, nil
}

// patchRestart writes the restart's time into the Deployment's pod template.
// A paused Deployment is refused before the patch, as kubectl rollout restart
// refuses it: its pods would not be replaced, and the wait would only time
// out.
func patchRestart(ctx context.Context, cluster Cluster, namespace, name string, at time.Time) error {
	deployments := cluster.Clientset().AppsV1().Deployments(namespace)

	//nolint:exhaustruct_v5 // get options are all optional
	d, err := deployments.Get(ctx, name, metav1.GetOptions{})

	switch {
	case apierrors.IsNotFound(err):
		return fmt.Errorf("%w: %s", ErrNoDeployment, name)
	case err != nil:
		return fmt.Errorf("reading deployment %s: %w", name, err)
	case d.Spec.Paused:
		return fmt.Errorf("%w: %s", ErrPaused, name)
	}

	// Both strings are ASCII without quotes, so Go's quoting is JSON's.
	patch := fmt.Appendf(nil, `{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`,
		RestartedAtAnnotation, at.Format(time.RFC3339))

	//nolint:exhaustruct_v5 // the field manager is the only option needed
	_, err = deployments.Patch(ctx, name, types.StrategicMergePatchType, patch,
		metav1.PatchOptions{FieldManager: RestartFieldManager})

	switch {
	case apierrors.IsNotFound(err):
		return fmt.Errorf("%w: %s", ErrNoDeployment, name)
	case err != nil:
		return fmt.Errorf("restarting deployment %s: %w", name, err)
	}

	return nil
}

// waitRollout reads the Deployment until its rollout is done, it fails, or
// the timeout ends; each new thing it waits for goes to say.
func waitRollout(
	ctx context.Context, cluster Cluster, namespace, name string, opts RestartOptions, say func(string),
) error {
	timeout := positiveOr(opts.Timeout, DefaultRestartTimeout)
	poll := positiveOr(opts.Poll, defaultRestartPoll)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	last := ""

	for {
		done, waiting, err := readRollout(ctx, cluster, namespace, name)

		switch {
		case err != nil && ctx.Err() == nil:
			return err
		case done:
			return nil
		case waiting != "" && waiting != last:
			say("waiting: " + waiting)
			last = waiting
		}

		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("%w after %s: %s", ErrRestartTimeout, timeout, last)
			}

			return fmt.Errorf("waiting for deployment %s: %w", name, ctx.Err())
		case <-ticker.C:
		}
	}
}

// readRollout reads the Deployment and says whether its rollout is done.
func readRollout(ctx context.Context, cluster Cluster, namespace, name string) (bool, string, error) {
	//nolint:exhaustruct_v5 // get options are all optional
	d, err := cluster.Clientset().AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return false, "", fmt.Errorf("reading deployment %s: %w", name, err)
	}

	return rolloutStatus(*d)
}

// positiveOr is d, or def when d is not positive.
func positiveOr(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}

	return d
}

// explainRollout adds to a failed wait what each of the site's pods is
// doing, when they can still be read.
func explainRollout(ctx context.Context, cluster Cluster, site fleet.Site, env string, err error) error {
	err = fmt.Errorf("site %s in %s: %w", site.Name, env, err)

	// The wait's own context may have ended; reading the pods gets a moment
	// of its own.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), explainTimeout)
	defer cancel()

	pods, perr := cluster.SitePods(ctx, site.Name)
	if perr != nil || len(pods) == 0 {
		return err
	}

	health := make([]PodHealth, 0, len(pods))
	for _, p := range pods {
		health = append(health, podHealth(p, nil))
	}

	return fmt.Errorf("%w; pods: %s", err, describePods(health))
}

// restartedPods are the site's serving pods made from the restarted
// template: they carry its restartedAt annotation.
func restartedPods(ctx context.Context, cluster Cluster, site string, at time.Time) ([]string, error) {
	pods, err := cluster.SitePods(ctx, site)
	if err != nil {
		return nil, err
	}

	stamp := at.Format(time.RFC3339)
	pods = slices.DeleteFunc(pods, func(p corev1.Pod) bool {
		return !kube.Serving(p) || p.Annotations[RestartedAtAnnotation] != stamp
	})

	names := make([]string, 0, len(pods))
	for _, p := range pods {
		names = append(names, p.Name)
	}

	return names, nil
}
