package web_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

func TestFleetOpsAddsAndDeletesASiteInTheClone(t *testing.T) {
	t.Parallel()

	dir := fleetDir(t)
	o := fleetOps(t.TempDir()) // the edits name their own directory, the clone

	opts := ops.NewSiteOptions{Domains: []string{"news.example.com"}, Tag: tagNew, Random: nil}
	file, err := o.NewSite(context.Background(), dir, envDev, siteNews, opts)
	testutil.NoError(t, err)
	testutil.Equal(t, "file", file, "environments/development/news.yaml")

	text := testutil.ReadFile(t, filepath.Join(dir, file))
	testutil.Contains(t, "site file", text,
		"site: news\n", "  - news.example.com\n", "password: ", "nonceSalt: ",
		"repository: registry.example.com/sites/news\n", `tag: "`+tagNew+`"`)

	_, err = o.NewSite(context.Background(), dir, envDev, siteNews, opts)
	testutil.ErrorIs(t, err, ops.ErrSiteExists)

	file, err = o.DeleteSite(context.Background(), dir, envDev, siteNews)
	testutil.NoError(t, err)
	testutil.Equal(t, "deleted", file, "environments/development/news.yaml")

	_, err = os.Stat(filepath.Join(dir, file))
	testutil.ErrorIs(t, err, os.ErrNotExist)

	_, err = o.DeleteSite(context.Background(), dir, envDev, siteNews)
	testutil.ErrorIs(t, err, fleet.ErrUnknownSite)
}
