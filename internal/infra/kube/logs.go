package kube

import (
	"context"
	"fmt"
	"io"
	"math"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// LogOptions select what PodLogs reads of a container's log.
type LogOptions struct {
	// Follow keeps reading as the container writes, until it ends or ctx
	// does.
	Follow bool
	// Since reads only what was written in this long before now; zero reads
	// from the start. The API counts whole seconds, so it is rounded up.
	Since time.Duration
	// Tail reads only the last Tail lines; zero reads them all.
	Tail int64
	// SinceTime reads only what was written at or after this time, to the
	// second, and wins over Since; zero leaves it to Since.
	SinceTime time.Time
	// Timestamps starts every line with the time it was written, in RFC
	// 3339 with nanoseconds, and a space.
	Timestamps bool
}

// Logs reads the logs of a site's pods.
type Logs interface {
	// PodLogs copies a container's log into w, and with Follow keeps
	// copying until the container ends or ctx does.
	PodLogs(ctx context.Context, pod, container string, opts LogOptions, w io.Writer) error
}

var _ Logs = (*Client)(nil)

// PodLogs copies a container's log into w as opts select.
func (c *Client) PodLogs(ctx context.Context, pod, container string, opts LogOptions, w io.Writer) error {
	stream, err := c.clientset.CoreV1().Pods(c.namespace).GetLogs(pod, PodLogOptions(container, opts)).Stream(ctx)
	if err != nil {
		return fmt.Errorf("reading logs of %s/%s: %w", pod, container, err)
	}

	defer func() { _ = stream.Close() }()

	_, err = io.Copy(w, stream)
	if err != nil {
		return fmt.Errorf("reading logs of %s/%s: %w", pod, container, err)
	}

	return nil
}

// PodLogOptions are the API's options for opts on one container.
func PodLogOptions(container string, opts LogOptions) *corev1.PodLogOptions {
	//nolint:exhaustruct_v5 // the rest of the log options stay at the API's defaults
	out := &corev1.PodLogOptions{Container: container, Follow: opts.Follow, Timestamps: opts.Timestamps}

	switch {
	case !opts.SinceTime.IsZero():
		out.SinceTime = &metav1.Time{Time: opts.SinceTime}
	case opts.Since > 0:
		seconds := int64(math.Ceil(opts.Since.Seconds()))
		out.SinceSeconds = &seconds
	}

	if opts.Tail > 0 {
		tail := opts.Tail
		out.TailLines = &tail
	}

	return out
}
