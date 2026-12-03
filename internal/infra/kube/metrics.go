package kube

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"
)

// ErrNoMetrics is returned when the client has no metrics API to ask.
var ErrNoMetrics = errors.New("the metrics API is not available")

// Usage is what one container uses now, as the metrics API last measured
// it: CPU in cores and memory as its working set.
type Usage struct {
	CPU    resource.Quantity
	Memory resource.Quantity
}

// Metrics reads the current usage of a site's pods from metrics.k8s.io,
// which metrics-server or a compatible adapter serves.
type Metrics interface {
	// SiteMetrics returns the usage of every container of the site's pods,
	// by pod name and then by container name, backup pods left out.
	SiteMetrics(ctx context.Context, site string) (map[string]map[string]Usage, error)
}

var _ Metrics = (*Client)(nil)

// SetMetrics sets the metrics API the client asks; NewForConfig sets it from
// the same REST config as the clientset, and a test passes a fake.
func (c *Client) SetMetrics(m metricsclient.Interface) {
	c.metrics = m
}

// SiteMetrics returns the usage of every container of the site's pods. A
// cluster without the metrics API, or a client without one, is an error the
// caller shows as "metrics unavailable".
func (c *Client) SiteMetrics(ctx context.Context, site string) (map[string]map[string]Usage, error) {
	if c.metrics == nil {
		return nil, ErrNoMetrics
	}

	//nolint:exhaustruct_v5 // a label selector is the only option needed
	list, err := c.metrics.MetricsV1beta1().PodMetricses(c.namespace).List(ctx,
		metav1.ListOptions{LabelSelector: SiteSelector(site)})
	if err != nil {
		return nil, fmt.Errorf("reading the metrics of %s: %w", site, err)
	}

	out := make(map[string]map[string]Usage, len(list.Items))

	for _, pm := range list.Items {
		containers := make(map[string]Usage, len(pm.Containers))
		for _, cm := range pm.Containers {
			containers[cm.Name] = Usage{CPU: cm.Usage[corev1.ResourceCPU], Memory: cm.Usage[corev1.ResourceMemory]}
		}

		out[pm.Name] = containers
	}

	return out, nil
}
