package helm

import (
	"errors"
	"fmt"
	"strings"

	"helm.sh/helm/v4/pkg/action"
	helmkube "helm.sh/helm/v4/pkg/kube"
	releasei "helm.sh/helm/v4/pkg/release"
	"helm.sh/helm/v4/pkg/storage/driver"
)

// ErrPartlyUninstalled is returned when the release's records are gone but
// Helm left some of its resources in the cluster, or reported an error after
// it purged the records: a resource it could not read to check that the
// release owns it (Helm skips that one without an error), or a failed wait
// or post-delete hook. A second Uninstall finds no release and cannot see
// what is left, so whoever removes the site must delete that by hand.
var ErrPartlyUninstalled = errors.New("the release is gone, but some of its resources may be left in the cluster")

// notDeleted is how Helm's uninstall info words a list of resources it
// skipped, because the release does not own them or because it could not
// read them to check. The resources the chart keeps on purpose are listed
// apart, as "kept due to the resource policy".
const notDeleted = "were not deleted because"

// Uninstall removes the release of site and its history, like helm
// uninstall: every resource the release made is deleted except those the
// chart keeps (the uploads claim carries helm.sh/resource-policy: keep).
// It returns false and no error when the site has no release, so a
// removal that stopped halfway can run again. When Helm fails before it
// purges the release, as when it may not delete a resource, the release
// stays and Uninstall returns false with the error, so a second run tries
// again. When the release is gone but Helm skipped resources or failed
// after the purge, it returns true with ErrPartlyUninstalled and what Helm
// said about them.
func (c *Client) Uninstall(site, namespace string) (bool, error) {
	cfg, err := c.configure(namespace)
	if err != nil {
		return false, err
	}

	uninstall := action.NewUninstall(cfg)
	uninstall.WaitStrategy = helmkube.HookOnlyStrategy
	uninstall.Timeout = c.Timeout

	res, err := uninstall.Run(site)

	switch {
	case errors.Is(err, driver.ErrReleaseNotFound):
		return false, nil
	case err != nil && hasRelease(cfg, site):
		return false, fmt.Errorf("uninstalling %s: %w", site, err)
	case err != nil:
		// Helm purges the records even when the wait or a post-delete hook
		// fails, and then returns the error.
		return true, fmt.Errorf("uninstalling %s: %w: %w", site, ErrPartlyUninstalled, err)
	}

	if left := skipped(res); left != "" {
		return true, fmt.Errorf("uninstalling %s: %w: %s", site, ErrPartlyUninstalled, left)
	}

	return true, nil
}

// hasRelease reports whether site still has release records. Storage that
// cannot be read counts as having them, so the caller keeps the site.
func hasRelease(cfg *action.Configuration, site string) bool {
	history, err := cfg.Releases.History(site)
	if errors.Is(err, driver.ErrReleaseNotFound) {
		return false
	}

	return err != nil || len(history) > 0
}

// skipped is the part of an uninstall's info that lists the resources Helm
// did not delete although the chart does not keep them; empty when there
// are none.
func skipped(res *releasei.UninstallReleaseResponse) string {
	if res == nil {
		return ""
	}

	return skippedInInfo(res.Info)
}

// skippedInInfo is the part of Helm's uninstall info from the first list of
// skipped resources on, its count included; the resources kept by their
// resource policy come before it and are left out.
func skippedInInfo(info string) string {
	before, _, found := strings.Cut(info, notDeleted)
	if !found {
		return ""
	}

	start := strings.LastIndex(before, "\n") + 1

	return strings.TrimSpace(info[start:])
}
