package helm

import (
	"errors"
	"fmt"

	"helm.sh/helm/v4/pkg/action"
	helmkube "helm.sh/helm/v4/pkg/kube"
	"helm.sh/helm/v4/pkg/storage/driver"
)

// Uninstall removes the release of site and its history, like helm
// uninstall: every resource the release made is deleted except those the
// chart keeps (the uploads claim carries helm.sh/resource-policy: keep).
// It returns false and no error when the site has no release, so a
// removal that stopped halfway can run again.
func (c *Client) Uninstall(site, namespace string) (bool, error) {
	cfg, err := c.configure(namespace)
	if err != nil {
		return false, err
	}

	uninstall := action.NewUninstall(cfg)
	uninstall.WaitStrategy = helmkube.HookOnlyStrategy
	uninstall.Timeout = c.Timeout

	_, err = uninstall.Run(site)

	switch {
	case errors.Is(err, driver.ErrReleaseNotFound):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("uninstalling %s: %w", site, err)
	default:
		return true, nil
	}
}
