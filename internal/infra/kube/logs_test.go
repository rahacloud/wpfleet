package kube_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/kube"
	"github.com/rahacloud/wpfleet/internal/infra/kube/kubetest"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

func TestPodLogs(t *testing.T) {
	t.Parallel()

	k := kubetest.New(ns, kubetest.RunningPod(ns, blog, pod))

	var logs bytes.Buffer

	opts := kube.LogOptions{Follow: false, Since: time.Hour, Tail: 10}
	testutil.NoError(t, k.PodLogs(t.Context(), pod, kube.WordPressContainer, opts, &logs))

	// The fake clientset answers every log request with this text.
	testutil.Equal(t, "logs", logs.String(), "fake logs")
}

// The options reach the API as it counts them: whole seconds rounded up,
// and nothing for a zero Since or Tail.
func TestPodLogOptions(t *testing.T) {
	t.Parallel()

	opts := kube.LogOptions{Follow: true, Since: 1500 * time.Millisecond, Tail: 50}
	got := kube.PodLogOptions(kube.WordPressContainer, opts)
	testutil.Equal(t, "container", got.Container, kube.WordPressContainer)
	testutil.Equal(t, "follow", got.Follow, true)
	testutil.True(t, "since is set", got.SinceSeconds != nil)
	testutil.Equal(t, "since", *got.SinceSeconds, int64(2))
	testutil.True(t, "tail is set", got.TailLines != nil)
	testutil.Equal(t, "tail", *got.TailLines, int64(50))

	none := kube.PodLogOptions(kube.WordPressContainer, kube.LogOptions{Follow: false, Since: 0, Tail: 0})
	testutil.True(t, "no since", none.SinceSeconds == nil)
	testutil.True(t, "no tail", none.TailLines == nil)
	testutil.Equal(t, "no follow", none.Follow, false)
}
