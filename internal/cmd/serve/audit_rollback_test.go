package serve_test

import (
	"bytes"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// A rollback deploys, so it puts an Event on the Deployment as a deploy
// does, naming the commit it made.
func TestAuditEventForARollback(t *testing.T) {
	t.Parallel()

	cs := newFakeCluster()
	a := newTestAuditor(cs, &bytes.Buffer{})

	rec := record("rollback", audit.ResultOK, true)
	rec.Commit, rec.Detail = "0123456789abcdef0123456789abcdef01234567", "to fedcba9876543210fedcba9876543210fedcba98"
	a.Write(t.Context(), rec)
	a.Wait()

	events, err := listEvents(t, cs)
	testutil.NoError(t, err)
	testutil.Equal(t, "events", len(events.Items), 1)
	testutil.Equal(t, "reason", events.Items[0].Reason, "WpfleetRollback")
	testutil.Contains(t, "note", events.Items[0].Note, "rollback by editor@example.com",
		"at commit 0123456789abcdef", "to fedcba98")
}
