package web

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rahacloud/wpfleet/internal/ops"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// errRead is what the counted reader fails with.
var errRead = errors.New("the pod did not answer")

// countedReader counts its reads, holds each until release is closed when
// it is set, and remembers how many ran at once.
type countedReader struct {
	mu      sync.Mutex
	reads   int
	running int
	most    int
	release chan struct{}
	err     error
}

func (r *countedReader) read(ctx context.Context, _, _ string) (ops.DatabaseStatus, error) {
	r.mu.Lock()
	r.reads++
	r.running++
	r.most = max(r.most, r.running)
	release, err := r.release, r.err
	r.mu.Unlock()

	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
		}
	}

	r.mu.Lock()
	r.running--
	r.mu.Unlock()

	return ops.DatabaseStatus{Version: 1, Required: 2, Multisite: false, Network: 0}, err
}

func (r *countedReader) count() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.reads, r.most
}

func TestDatabaseCacheReusesARecentRead(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := &countedReader{} //nolint:exhaustruct_v5 // a reader that answers at once
		c := newDatabaseCache(r.read, time.Now)
		ctx := t.Context()

		s, err := c.status(ctx, "staging", "blog", false)
		testutil.NoError(t, err)
		testutil.True(t, "needs an update", s.NeedsUpdate())

		_, err = c.status(ctx, "staging", "blog", false)
		testutil.NoError(t, err)

		reads, _ := r.count()
		testutil.Equal(t, "reused", reads, 1)

		_, err = c.status(ctx, "staging", "shop", false)
		testutil.NoError(t, err)

		_, err = c.status(ctx, "staging", "blog", true)
		testutil.NoError(t, err)

		reads, _ = r.count()
		testutil.Equal(t, "another site and a fresh read", reads, 3)

		synctest.Sleep(databaseTTL + time.Second)

		_, err = c.status(ctx, "staging", "blog", false)
		testutil.NoError(t, err)

		c.forget("staging", "blog")

		_, err = c.status(ctx, "staging", "blog", false)
		testutil.NoError(t, err)

		reads, _ = r.count()
		testutil.Equal(t, "expired and forgotten", reads, 5)
	})
}

func TestDatabaseCacheKeepsAFailureBriefly(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := &countedReader{err: errRead} //nolint:exhaustruct_v5 // a reader that fails at once
		c := newDatabaseCache(r.read, time.Now)
		ctx := t.Context()

		_, err := c.status(ctx, "staging", "blog", false)
		testutil.ErrorIs(t, err, errRead)
		testutil.True(t, "reported as new", !errors.Is(err, errEarlierRead))

		_, err = c.status(ctx, "staging", "blog", false)
		testutil.ErrorIs(t, err, errRead)
		testutil.ErrorIs(t, err, errEarlierRead)

		reads, _ := r.count()
		testutil.Equal(t, "given back", reads, 1)

		_, err = c.status(ctx, "staging", "blog", true)
		testutil.ErrorIs(t, err, errRead)
		testutil.True(t, "a fresh read is new", !errors.Is(err, errEarlierRead))

		synctest.Sleep(databaseFailureTTL + time.Second)

		_, err = c.status(ctx, "staging", "blog", false)
		testutil.True(t, "expired", !errors.Is(err, errEarlierRead))

		reads, _ = r.count()
		testutil.Equal(t, "fresh and expired read again", reads, 3)
	})
}

func TestDatabaseCacheFreshReadDoesNotJoin(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := &countedReader{release: make(chan struct{})} //nolint:exhaustruct_v5 // a reader that waits
		c := newDatabaseCache(r.read, time.Now)

		var wg sync.WaitGroup

		// A badge read starts, perhaps on a pod a deploy is replacing.
		wg.Go(func() {
			_, err := c.status(t.Context(), "staging", "blog", false)
			testutil.NoError(t, err)
		})

		synctest.Wait()

		// The update task reads again rather than trust it.
		wg.Go(func() {
			_, err := c.status(t.Context(), "staging", "blog", true)
			testutil.NoError(t, err)
		})

		synctest.Wait()

		reads, _ := r.count()
		testutil.Equal(t, "a read of its own", reads, 2)

		close(r.release)
		wg.Wait()

		// The fresh read is the one kept.
		_, err := c.status(t.Context(), "staging", "blog", false)
		testutil.NoError(t, err)

		reads, _ = r.count()
		testutil.Equal(t, "reused", reads, 2)
	})
}

func TestDatabaseCacheForgetsARunningRead(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := &countedReader{release: make(chan struct{})} //nolint:exhaustruct_v5 // a reader that waits
		c := newDatabaseCache(r.read, time.Now)

		var wg sync.WaitGroup

		wg.Go(func() {
			_, err := c.status(t.Context(), "staging", "blog", false)
			testutil.NoError(t, err)
		})

		synctest.Wait()
		c.forget("staging", "blog")
		close(r.release)
		wg.Wait()

		_, err := c.status(t.Context(), "staging", "blog", false)
		testutil.NoError(t, err)

		reads, _ := r.count()
		testutil.Equal(t, "not reused", reads, 2)
	})
}

func TestDatabaseCacheJoinsAndLimitsReads(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := &countedReader{release: make(chan struct{})} //nolint:exhaustruct_v5 // a reader that waits
		c := newDatabaseCache(r.read, time.Now)
		sites := []string{"a", "b", "c", "d", "e", "f", "g", "h"}

		var (
			wg   sync.WaitGroup
			done atomic.Int32
		)

		for _, site := range sites {
			for range 3 {
				wg.Go(func() {
					_, err := c.status(t.Context(), "production", site, false)
					testutil.NoError(t, err)
					done.Add(1)
				})
			}
		}

		synctest.Wait()

		reads, most := r.count()
		testutil.Equal(t, "only the free slots read", reads, databaseReads)
		testutil.Equal(t, "at most the slots at once", most, databaseReads)

		close(r.release)
		wg.Wait()

		reads, most = r.count()
		testutil.Equal(t, "one read a site", reads, len(sites))
		testutil.Equal(t, "never more at once", most, databaseReads)
		testutil.Equal(t, "everyone answered", int(done.Load()), 3*len(sites))
	})
}

func TestDatabaseCacheReadOutlivesItsRequest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := &countedReader{release: make(chan struct{})} //nolint:exhaustruct_v5 // a reader that waits
		c := newDatabaseCache(r.read, time.Now)

		ctx, cancel := context.WithCancel(t.Context())

		var wg sync.WaitGroup

		wg.Go(func() {
			_, err := c.status(ctx, "staging", "blog", false)
			testutil.ErrorIs(t, err, context.Canceled)
		})

		synctest.Wait()
		cancel()
		wg.Wait()

		// A second request joins the read the first one started.
		wg.Go(func() {
			_, err := c.status(t.Context(), "staging", "blog", false)
			testutil.NoError(t, err)
		})

		synctest.Wait()
		close(r.release)
		wg.Wait()

		reads, _ := r.count()
		testutil.Equal(t, "one read", reads, 1)
	})
}
