package helm_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	helmkube "helm.sh/helm/v4/pkg/kube"
	kubefake "helm.sh/helm/v4/pkg/kube/fake"
	"helm.sh/helm/v4/pkg/release/common"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/cli-runtime/pkg/resource"

	"github.com/rahacloud/wpfleet/internal/infra/helm"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// errDenied stands for the cluster refusing a request.
var errDenied = errors.New("forbidden")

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

// printing is Helm's printing fake, writing nowhere.
func printing() kubefake.PrintingKubeClient {
	return kubefake.PrintingKubeClient{Out: io.Discard, LogOutput: io.Discard}
}

// dummyResources stand for what a release made: one Deployment, with no
// client, which Helm then takes as the release's own without asking.
func dummyResources() helmkube.ResourceList {
	return helmkube.ResourceList{&resource.Info{ //nolint:exhaustruct_v5 // a name and a kind are all Helm reads here
		Name: site, Namespace: namespace,
		Mapping: &meta.RESTMapping{ //nolint:exhaustruct_v5 // only the kind is logged
			GroupVersionKind: schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
		},
	}}
}

// A delete the cluster refuses, as one the Role does not allow, stops Helm
// before it purges the release: nothing counts as removed, and the release
// is still there for a second run.
func TestUninstallThatCannotDeleteKeepsTheRelease(t *testing.T) {
	t.Parallel()

	failing := &kubefake.FailingKubeClient{ //nolint:exhaustruct_v5 // only the failure and the dummy resources matter
		PrintingKubeClient: printing(),
		DeleteError:        errDenied,
		DummyResources:     dummyResources(),
	}
	client := helm.NewInMemoryWith(embedded(t), failing)
	testutil.NoError(t, client.Store(namespace, record(1, common.StatusDeployed, "kind: Deployment")))

	// Helm's error does not wrap the cluster's, so only the failure is known.
	removed, err := client.Uninstall(site, namespace)
	testutil.True(t, "failed", err != nil && !errors.Is(err, helm.ErrPartlyUninstalled))
	testutil.True(t, "not removed", !removed)

	_, err = client.History(site, namespace, 0)
	testutil.NoError(t, err)
}

// A wait that fails after the deletes, with nothing left to delete here, is
// reported after Helm purged the release:
// the site is removed, but the error says something may be left.
func TestUninstallThatFailsAfterThePurgeIsPartial(t *testing.T) {
	t.Parallel()

	failing := &kubefake.FailingKubeClient{ //nolint:exhaustruct_v5 // only the failure matters
		PrintingKubeClient: printing(),
		WaitForDeleteError: errDenied,
	}
	client := helm.NewInMemoryWith(embedded(t), failing)
	testutil.NoError(t, client.Store(namespace, record(1, common.StatusDeployed, "kind: Deployment")))

	removed, err := client.Uninstall(site, namespace)
	testutil.ErrorIs(t, err, helm.ErrPartlyUninstalled)
	testutil.ErrorIs(t, err, errDenied)
	testutil.True(t, "removed", removed)

	_, err = client.History(site, namespace, 0)
	testutil.ErrorIs(t, err, helm.ErrReleaseNotFound)
}

func TestSkippedInInfo(t *testing.T) {
	t.Parallel()

	kept := "These resources were kept due to the resource policy:\n[PersistentVolumeClaim] blog-uploads\n"
	unverifiable := "1 resource(s) were not deleted because their ownership could not be verified:\n" +
		"[NetworkPolicy] blog: forbidden\n"

	testutil.Equal(t, "none", helm.SkippedInInfo(""), "")
	testutil.Equal(t, "only kept on purpose", helm.SkippedInInfo(kept), "")
	testutil.Equal(t, "skipped", helm.SkippedInInfo(kept+"\n"+unverifiable), strings.TrimSpace(unverifiable))
}
