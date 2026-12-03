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

	opts := kube.LogOptions{Follow: false, Since: time.Hour, Tail: 10, SinceTime: time.Time{}, Timestamps: false}
	testutil.NoError(t, k.PodLogs(t.Context(), pod, kube.WordPressContainer, opts, &logs))

	// The fake clientset answers every log request with this text.
	testutil.Equal(t, "logs", logs.String(), "fake logs")
}

// The options reach the API as it counts them: whole seconds rounded up,
// and nothing for a zero Since or Tail.
func TestPodLogOptions(t *testing.T) {
	t.Parallel()

	opts := kube.LogOptions{
		Follow: true, Since: 1500 * time.Millisecond, Tail: 50, SinceTime: time.Time{}, Timestamps: false,
	}
	got := kube.PodLogOptions(kube.WordPressContainer, opts)
	testutil.Equal(t, "container", got.Container, kube.WordPressContainer)
	testutil.Equal(t, "follow", got.Follow, true)
	testutil.True(t, "since is set", got.SinceSeconds != nil)
	testutil.Equal(t, "since", *got.SinceSeconds, int64(2))
	testutil.True(t, "tail is set", got.TailLines != nil)
	testutil.Equal(t, "tail", *got.TailLines, int64(50))

	none := kube.PodLogOptions(kube.WordPressContainer, kube.LogOptions{
		Follow: false, Since: 0, Tail: 0, SinceTime: time.Time{}, Timestamps: false,
	})
	testutil.True(t, "no since", none.SinceSeconds == nil)
	testutil.True(t, "no tail", none.TailLines == nil)
	testutil.Equal(t, "no follow", none.Follow, false)
	testutil.Equal(t, "no timestamps", none.Timestamps, false)
	testutil.True(t, "no since time", none.SinceTime == nil)
}

// A start time wins over a duration, and timestamps reach the API.
func TestPodLogOptionsSinceTime(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 2, 10, 0, 0, 0, time.UTC)
	opts := kube.LogOptions{Follow: true, Since: time.Hour, Tail: 0, SinceTime: at, Timestamps: true}
	got := kube.PodLogOptions(kube.WordPressContainer, opts)
	testutil.True(t, "since time is set", got.SinceTime != nil)
	testutil.Equal(t, "since time", got.SinceTime.Time, at)
	testutil.True(t, "no since seconds", got.SinceSeconds == nil)
	testutil.Equal(t, "timestamps", got.Timestamps, true)
}
