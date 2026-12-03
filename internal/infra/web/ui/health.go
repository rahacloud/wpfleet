package ui

import (
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
)

// The badge classes of the health section's states; the text beside each
// always says the state too.
const (
	badgeOK    = "wf-badge wf-badge-ok"
	badgeWarn  = "wf-badge wf-badge-warn"
	badgeBad   = "wf-badge wf-badge-bad"
	badgePlain = "wf-badge"
)

// The states of a site as a whole, as its health section says them. The zero
// value is unknown, so a state the view was not told never reads as running.
const (
	// SiteUnknown is a state the section has no words for.
	SiteUnknown SiteState = iota
	// SiteRunning is a site whose pods all answer.
	SiteRunning
	// SitePartly is a site with some pods answering and others not.
	SitePartly
	// SiteNotAnswering is a site with pods, none of them answering.
	SiteNotAnswering
	// SiteNotRunning is a site without pods.
	SiteNotRunning
)

// SiteState is how a site is doing as a whole.
type SiteState int

// The states of a pod, as the health section says them. The zero value is
// unknown, so a state the view was not told never reads as ready.
const (
	// PodUnknown is a state the section has no words for.
	PodUnknown PodState = iota
	// PodReady runs and answers.
	PodReady
	// PodNotReady runs but fails its readiness check.
	PodNotReady
	// PodStarting is being set up.
	PodStarting
	// PodCrashing keeps exiting (CrashLoopBackOff).
	PodCrashing
	// PodImageError cannot pull its image.
	PodImageError
	// PodConfigError cannot make its container, usually for a missing
	// Secret or ConfigMap.
	PodConfigError
	// PodUnschedulable is a pod no node can take.
	PodUnschedulable
	// PodFailed ended in failure.
	PodFailed
	// PodCompleted ended.
	PodCompleted
	// PodStopping is being deleted.
	PodStopping
)

// PodState is what a pod is doing.
type PodState int

// HealthView is the health section of a site's page: how the site is doing,
// its pods with their usage, and the cluster's recent warnings.
type HealthView struct {
	// Now is when it was read, for the relative times.
	Now time.Time
	// Failed says the pods could not be read; nothing else is shown then.
	Failed bool
	// State is the site as a whole.
	State SiteState
	// Pods are its pods.
	Pods []PodView
	// Metrics says the usage was read.
	Metrics bool
	// Events are the newest Warning events, newest first.
	Events []EventView
	// EventsFailed says the events could not be read.
	EventsFailed bool
}

// PodView is one pod of a site.
type PodView struct {
	// Name and Node name the pod and where it runs; Node is empty while it
	// is not placed.
	Name, Node string
	// State is what it does; Reason and Message are Kubernetes' words for
	// it, when there are any.
	State           PodState
	Reason, Message string
	// Restarts counts its containers' restarts.
	Restarts int
	// Created is when it was made.
	Created time.Time
	// LastStop is how a container of it last stopped; nil when none has.
	LastStop *StopView
	// Containers are its containers.
	Containers []ContainerView
}

// StopView is how a container last stopped.
type StopView struct {
	// Reason is Kubernetes' word, such as OOMKilled or Error.
	Reason string
	// ExitCode is the container's exit code.
	ExitCode int
	// At is when it stopped.
	At time.Time
}

// OOM says the container ran out of memory.
func (s StopView) OOM() bool {
	return s.Reason == "OOMKilled"
}

// ContainerView is one container with its CPU and memory.
type ContainerView struct {
	// Name is the container's name, shown only when a pod has several.
	Name string
	// CPU and Memory are its use, request and limit.
	CPU, Memory ResourceView
}

// ResourceView is a container's use of one resource with its request and
// limit; an empty field is not known or not set.
type ResourceView struct {
	Usage, Request, Limit string
}

// EventView is one Warning event.
type EventView struct {
	// Time is when it last happened.
	Time time.Time
	// Object is what it is about, such as Pod/blog-7d9f-x2.
	Object string
	// Reason and Message are the cluster's words.
	Reason, Message string
	// Count is how many times it happened.
	Count int
}

// siteStateText says how the site is doing.
func siteStateText(l i18n.Lang, s SiteState) string {
	switch s {
	case SiteRunning:
		return l.T(i18n.HealthSiteHealthy)
	case SitePartly:
		return l.T(i18n.HealthSiteDegraded)
	case SiteNotAnswering:
		return l.T(i18n.HealthSiteDown)
	case SiteNotRunning:
		return l.T(i18n.HealthSiteNoPods)
	case SiteUnknown:
		return l.T(i18n.Unknown)
	default:
		return l.T(i18n.Unknown)
	}
}

// siteStateBadge is the badge class of a site's state.
func siteStateBadge(s SiteState) string {
	switch s {
	case SiteRunning:
		return badgeOK
	case SitePartly:
		return badgeWarn
	case SiteNotAnswering, SiteNotRunning:
		return badgeBad
	case SiteUnknown:
		return badgePlain
	default:
		return badgePlain
	}
}

// podStateText says what a pod is doing.
func podStateText(l i18n.Lang, s PodState) string {
	key, ok := map[PodState]i18n.Key{
		PodReady:         i18n.PodStateReady,
		PodNotReady:      i18n.PodStateNotReady,
		PodStarting:      i18n.PodStateStarting,
		PodCrashing:      i18n.PodStateCrashing,
		PodImageError:    i18n.PodStateImageError,
		PodConfigError:   i18n.PodStateConfigError,
		PodUnschedulable: i18n.PodStateUnschedulable,
		PodFailed:        i18n.PodStateFailed,
		PodCompleted:     i18n.PodStateCompleted,
		PodStopping:      i18n.PodStateStopping,
	}[s]
	if !ok {
		return l.T(i18n.Unknown)
	}

	return l.T(key)
}

// podStateBadge is the badge class of a pod's state: good when it answers,
// a warning while it changes, bad when it fails.
func podStateBadge(s PodState) string {
	switch s {
	case PodReady:
		return badgeOK
	case PodNotReady, PodStarting, PodStopping, PodCompleted:
		return badgeWarn
	case PodCrashing, PodImageError, PodConfigError, PodUnschedulable, PodFailed:
		return badgeBad
	case PodUnknown:
		return badgePlain
	default:
		return badgePlain
	}
}

// stopText says how a container last stopped and when.
func stopText(l i18n.Lang, s StopView, now time.Time) string {
	if s.OOM() {
		return l.T(i18n.EndedOOM, l.Ago(s.At, now))
	}

	return l.T(i18n.EndedWith, s.Reason, l.Int(s.ExitCode), l.Ago(s.At, now))
}

// limitText is a resource's limit in words.
func limitText(l i18n.Lang, r ResourceView) string {
	if r.Limit == "" {
		return l.T(i18n.UsageNoLimit)
	}

	return l.T(i18n.UsageLimit, r.Limit)
}
