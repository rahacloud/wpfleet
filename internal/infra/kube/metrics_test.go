package kube_test

import (
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"

	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// podMetrics is the metrics of one pod with one wordpress container.
func podMetrics(name, site, cpu, memory string) *metricsv1beta1.PodMetrics {
	//nolint:exhaustruct_v5 // the name, labels and usage are what SiteMetrics reads
	return &metricsv1beta1.PodMetrics{
		Name: name, Namespace: ns, Labels: map[string]string{kube.LabelInstance: site},
		Containers: []metricsv1beta1.ContainerMetrics{{
			Name: kube.WordPressContainer,
			Usage: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(memory),
			},
		}},
	}
}

func TestSiteMetrics(t *testing.T) {
	t.Parallel()

	k := kubetest.New(ns)

	_, err := k.SiteMetrics(t.Context(), blog)
	if !errors.Is(err, kube.ErrNoMetrics) {
		t.Fatalf("SiteMetrics without a metrics API = %v, want ErrNoMetrics", err)
	}

	// The fake's tracker files PodMetrics under the resource its guesser
	// names, while its client lists "pods", so they go in by hand.
	m := metricsfake.NewSimpleClientset()
	for _, pm := range []*metricsv1beta1.PodMetrics{
		podMetrics("blog-1", blog, "25m", "200Mi"), podMetrics("shop-1", "shop", "1", "1Gi"),
	} {
		testutil.NoError(t, m.Tracker().Create(metricsv1beta1.SchemeGroupVersion.WithResource("pods"), pm, ns))
	}

	k.SetMetrics(m)

	got, err := k.SiteMetrics(t.Context(), blog)
	testutil.NoError(t, err)

	if len(got) != 1 {
		t.Fatalf("SiteMetrics = %v, want blog-1 only", got)
	}

	u := got["blog-1"][kube.WordPressContainer]
	if u.CPU.MilliValue() != 25 || u.Memory.Value() != 200<<20 {
		t.Errorf("usage = %s / %s, want 25m / 200Mi", u.CPU.String(), u.Memory.String())
	}
}
