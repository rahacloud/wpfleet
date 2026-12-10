package web

import (
	"strconv"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// The task hub keeps the running tasks, forgets finished ones after
// taskKeep, keeps at most taskHistory finished ones, and lists the running
// first, then the latest to end, never one that expired.
func TestTaskHubIsBounded(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	hub := newTaskHub(func() time.Time { return now })
	who := access.Identity{Subject: "ops", Email: "ops@example.com", Name: "Platform Person", Groups: nil}
	done := taskEvent{kind: eventDone, plain: say(0), eng: nil, text: "", ok: true}

	old := hub.create("staging", "blog", ui.ActionDeploy, who, false)
	old.finish(done, now)

	now = now.Add(2 * taskKeep)

	running := hub.create("staging", "shop", ui.ActionBackup, who, false)

	for i := range taskHistory + 10 {
		now = now.Add(time.Second)
		tk := hub.create("staging", "blog-"+strconv.Itoa(i), ui.ActionDeploy, who, false)
		tk.finish(done, now)
	}

	now = now.Add(time.Second)
	last := hub.create("staging", "news", ui.ActionFlush, who, false)

	_, ok := hub.get(old.id)
	testutil.True(t, "a task finished long ago is forgotten", !ok)

	states := hub.list()
	testutil.Equal(t, "running and the kept finished", len(states), 2+taskHistory)
	testutil.Equal(t, "the newest running first", states[0].id, last.id)
	testutil.Equal(t, "then the older running", states[1].id, running.id)
	testutil.Equal(t, "then the latest to end", states[2].site, "blog-"+strconv.Itoa(taskHistory+9))
	testutil.Equal(t, "the oldest kept", states[len(states)-1].site, "blog-10")
	testutil.Equal(t, "who", states[0].who, "Platform Person")
	testutil.Equal(t, "email", states[0].email, "ops@example.com")
	testutil.True(t, "ended well", states[2].done && states[2].ok)

	now = now.Add(2 * taskKeep)
	states = hub.list()
	testutil.Equal(t, "the list leaves out what expired before the next create", len(states), 2)
}
