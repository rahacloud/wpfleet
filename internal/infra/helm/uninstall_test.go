package helm_test

import (
	"testing"

	"helm.sh/helm/v4/pkg/release/common"

	"github.com/rahacloud/wpfleet/internal/infra/helm"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

func TestUninstall(t *testing.T) {
	t.Parallel()

	client := helm.NewInMemory(embedded(t))

	removed, err := client.Uninstall(site, namespace)
	testutil.NoError(t, err)
	testutil.True(t, "nothing to remove before an install", !removed)

	_, err = client.UpgradeInstall(t.Context(), site, namespace, testValues(),
		helm.InstallOptions{Wait: false, Description: ""})
	testutil.NoError(t, err)

	removed, err = client.Uninstall(site, namespace)
	testutil.NoError(t, err)
	testutil.True(t, "removed", removed)

	_, err = client.Status(site, namespace)
	testutil.ErrorIs(t, err, helm.ErrReleaseNotFound)

	// A second removal finds nothing, so a removal that stopped halfway can
	// run again.
	removed, err = client.Uninstall(site, namespace)
	testutil.NoError(t, err)
	testutil.True(t, "removed twice", !removed)
}

// A release uninstalled with its history kept, as helm uninstall
// --keep-history leaves it, has its history purged.
func TestUninstallPurgesKeptHistory(t *testing.T) {
	t.Parallel()

	client := helm.NewInMemory(embedded(t))
	testutil.NoError(t, client.Store(namespace, record(1, common.StatusUninstalled, "kind: Gone")))

	_, err := client.Uninstall(site, namespace)
	testutil.NoError(t, err)

	_, err = client.History(site, namespace, 0)
	testutil.ErrorIs(t, err, helm.ErrReleaseNotFound)
}
