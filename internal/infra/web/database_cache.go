package web

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rahacloud/wpfleet/internal/ops"
)

// databaseTTL is how long the home page's badges reuse a site's database
// state. Each read runs wp-cli in the site's pod, which boots WordPress
// there, and the home page asks for every environment of every card on
// each render, the search box's included.
const databaseTTL = 5 * time.Minute

// databaseFailureTTL is how long a failed read is given back instead of
// reading again, so a site whose pod does not answer is not asked on every
// render of the home page.
const databaseFailureTTL = time.Minute

// databaseReads is how many database states the server reads at once, so a
// home page of many sites does not start a wp-cli run in every pod at the
// same moment.
const databaseReads = 4

// databaseReadTimeout bounds one read. A read is shared by every request
// waiting for the same site, so it does not end when the request that
// started it goes away.
const databaseReadTimeout = time.Minute

// errEarlierRead marks a failure given back from an earlier read, which
// was already reported when it happened.
var errEarlierRead = errors.New("an earlier read failed")

// siteRef names one site in one environment.
type siteRef struct {
	env, site string
}

// databaseRead is one read of a site's database state, finished when done
// is closed; status, err and at are set before that. stale marks a read
// that an action may have overtaken: those waiting get it, but it is not
// reused.
type databaseRead struct {
	siteRef

	done   chan struct{}
	status ops.DatabaseStatus
	err    error
	at     time.Time
	stale  bool
}

// databaseCache keeps the database states the server read for a short
// while, joins the requests for a site whose state is being read, and
// limits how many reads run at once. It is a cache of the cluster's state,
// not data of its own: it is lost on restart and costs one read to refill.
type databaseCache struct {
	read  func(ctx context.Context, env, site string) (ops.DatabaseStatus, error)
	now   func() time.Time
	slots chan struct{}

	mu    sync.Mutex
	reads map[siteRef]*databaseRead
}

// newDatabaseCache reads the states with read, on the clock now.
func newDatabaseCache(
	read func(ctx context.Context, env, site string) (ops.DatabaseStatus, error), now func() time.Time,
) *databaseCache {
	return &databaseCache{
		read: read, now: now, slots: make(chan struct{}, databaseReads),
		mu: sync.Mutex{}, reads: map[siteRef]*databaseRead{},
	}
}

// status is the site's database state. Unless fresh is set, a state read
// less than databaseTTL ago is reused, a failure less than
// databaseFailureTTL ago is given back wrapped in errEarlierRead, and a read
// in progress is joined. A fresh request always starts a read of its own,
// since one in progress may have begun before a change it must see.
func (c *databaseCache) status(ctx context.Context, env, site string, fresh bool) (ops.DatabaseStatus, error) {
	ref := siteRef{env: env, site: site}

	c.mu.Lock()

	r, ok := c.reads[ref]
	if ok && !fresh && !r.stale {
		select {
		case <-r.done:
			age := c.now().Sub(r.at)

			switch {
			case r.err == nil && age < databaseTTL:
				c.mu.Unlock()

				return r.status, nil
			case r.err != nil && age < databaseFailureTTL:
				c.mu.Unlock()

				return noStatus(), fmt.Errorf("%w: %w", errEarlierRead, r.err)
			}
		default:
			c.mu.Unlock()

			return c.wait(ctx, r)
		}
	}

	r = &databaseRead{siteRef: ref, done: make(chan struct{}), status: noStatus(), err: nil, at: time.Time{}, stale: false}
	c.reads[ref] = r
	c.mu.Unlock()

	go c.run(context.WithoutCancel(ctx), ref, r)

	return c.wait(ctx, r)
}

// forget drops the site's state, after an action that changed it.
func (c *databaseCache) forget(env, site string) {
	ref := siteRef{env: env, site: site}

	c.mu.Lock()
	defer c.mu.Unlock()

	r, ok := c.reads[ref]
	if !ok {
		return
	}

	// A read in progress may have started before the change: those waiting
	// on it still get it, but nobody reuses it.
	r.stale = true
}

// wait waits for r, or for ctx to end.
func (c *databaseCache) wait(ctx context.Context, r *databaseRead) (ops.DatabaseStatus, error) {
	select {
	case <-r.done:
		return r.status, r.err
	case <-ctx.Done():
		return noStatus(), fmt.Errorf("waiting for the database version of %s in %s: %w", r.site, r.env, context.Cause(ctx))
	}
}

// run reads the state for r once a slot is free, and drops r again when
// it was forgotten while it ran.
func (c *databaseCache) run(ctx context.Context, ref siteRef, r *databaseRead) {
	ctx, cancel := context.WithTimeout(ctx, databaseReadTimeout)
	defer cancel()

	var (
		status ops.DatabaseStatus
		err    error
	)

	select {
	case c.slots <- struct{}{}:
		status, err = c.read(ctx, ref.env, ref.site)
		<-c.slots
	case <-ctx.Done():
		err = fmt.Errorf("waiting to read the database version of %s in %s: %w", ref.site, ref.env, context.Cause(ctx))
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	r.status, r.err, r.at = status, err, c.now()
	close(r.done)

	if r.stale && c.reads[ref] == r {
		delete(c.reads, ref)
	}
}

// noStatus is the state of a read that has not answered.
func noStatus() ops.DatabaseStatus {
	return ops.DatabaseStatus{Version: 0, Required: 0, Multisite: false, Network: 0}
}
