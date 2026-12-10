package web

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/infra/session"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// taskKeep is how long a finished task's progress stays to be read.
const taskKeep = time.Hour

// taskHistory is how many finished tasks the server keeps at most, within
// taskKeep, for their pages and the activity page. The tasks are in memory,
// not a database: a busy hour must not grow the server without bound, and a
// restart forgets them all. The audit log keeps every action.
const taskHistory = 100

// taskIDBytes is the entropy of a task's ID.
const taskIDBytes = 16

// keepAlive is how often an idle event stream sends a comment, so proxies do
// not close it.
const keepAlive = 15 * time.Second

// The kinds of a task's events, which are also the SSE event names the task
// page listens to.
const (
	eventLine = "line"
	eventLog  = "log"
	eventDone = "done"
)

// argKind says how a catalogue message's argument is written for a viewer.
type argKind int

// The kinds of arguments.
const (
	// argName is passed as it is.
	argName argKind = iota
	// argNumber is written in the viewer's digits.
	argNumber
	// argEnv is an environment, named by its label in the viewer's
	// language.
	argEnv
)

// msgArg is an argument of a catalogue message.
type msgArg struct {
	kind argKind
	text string
	num  int
}

// names are arguments that are passed as they are.
func names(texts ...string) []msgArg {
	args := make([]msgArg, 0, len(texts))
	for _, t := range texts {
		args = append(args, msgArg{kind: argName, text: t, num: 0})
	}

	return args
}

// number is an argument written in the viewer's digits.
func number(n int) msgArg {
	return msgArg{kind: argNumber, text: "", num: n}
}

// env is an environment, named in the viewer's language.
func env(name string) msgArg {
	return msgArg{kind: argEnv, text: name, num: 0}
}

// in writes the arguments for l, the environments by their labels in envs.
func in(l i18n.Lang, envs envNames, args []msgArg) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		switch a.kind {
		case argNumber:
			out = append(out, l.Int(a.num))
		case argEnv:
			out = append(out, envs.of(a.text))
		case argName:
			out = append(out, a.text)
		}
	}

	return out
}

// message is a catalogue message with its arguments, kept so each viewer
// reads it in their own language.
type message struct {
	key  i18n.Key
	args []msgArg
}

// say is a message of key with names as its arguments.
func say(key i18n.Key, args ...msgArg) message {
	return message{key: key, args: args}
}

// in writes the message in l, the environments by their labels in envs.
func (m message) in(l i18n.Lang, envs envNames) string {
	return l.T(m.key, in(l, envs, m.args)...)
}

// taskEvent is one step of a task. A line and the result are kept as
// messages: plain for everyone, and, when the step has engineering words
// (a Job's name, a commit, a revision), eng for people with deploy. A log
// chunk is kept as it came, and so is a failure's error, which only people
// with deploy see.
type taskEvent struct {
	kind  string
	plain message
	eng   *message
	text  string
	ok    bool
}

// say is the event's message for the viewer: the engineering one for
// people with deploy when there is one, else the plain one.
func (e taskEvent) say(l i18n.Lang, envs envNames, engineering bool) string {
	if engineering && e.eng != nil {
		return e.eng.in(l, envs)
	}

	return e.plain.in(l, envs)
}

// render is the event's HTML in l, with the environments named by their
// labels in envs. The result leads back to the site at back and names
// support; a failure's error is in it only when engineering (the viewer has
// deploy).
//
//nolint:ireturn // each kind renders another component
func (e taskEvent) render(
	l i18n.Lang, envs envNames, engineering bool, back string, support ui.Support,
) templ.Component {
	switch e.kind {
	case eventLog:
		return ui.TaskText(e.text)
	case eventDone:
		o := ui.TaskOutcome{OK: e.ok, Text: e.say(l, envs, engineering), Detail: "", Back: back, Support: support}
		if !e.ok && engineering {
			o.Detail = e.text
		}

		return ui.TaskResult(l, o)
	default:
		return ui.TaskStep(e.say(l, envs, engineering))
	}
}

// task is one action running in the background, with its progress so far.
type task struct {
	id     string
	env    string
	site   string
	action ui.Action

	// who and email name the person who started it, and started says when.
	// A task the server started by itself is system's, and who is not a
	// person's name.
	who     string
	email   string
	system  bool
	started time.Time

	mu       sync.Mutex
	events   []taskEvent
	done     bool
	ok       bool
	finished time.Time
	changed  chan struct{}
}

// taskState is a task as the activity page lists it, read under its lock.
type taskState struct {
	id, env, site, who, email string
	action                    ui.Action
	started, finished         time.Time
	done, ok, system          bool
}

// state reads the task for the activity page.
func (t *task) state() taskState {
	t.mu.Lock()
	defer t.mu.Unlock()

	return taskState{
		id: t.id, env: t.env, site: t.site, who: t.who, email: t.email, action: t.action,
		started: t.started, finished: t.finished, done: t.done, ok: t.ok, system: t.system,
	}
}

// add appends an event and wakes every reader.
func (t *task) add(e taskEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.events = append(t.events, e)
	close(t.changed)
	t.changed = make(chan struct{})
}

// finish appends the result and marks the task done.
func (t *task) finish(e taskEvent, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.events = append(t.events, e)
	t.done = true
	t.ok = e.ok
	t.finished = at
	close(t.changed)
	t.changed = make(chan struct{})
}

// since returns the events from index i on, whether the task is done, and a
// channel closed at the next event.
func (t *task) since(i int) ([]taskEvent, bool, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.events[min(i, len(t.events)):], t.done, t.changed
}

// lineFor appends a line in plain words, which people with deploy read in
// engineering words instead.
func (t *task) lineFor(plain, eng message) {
	t.add(taskEvent{kind: eventLine, plain: plain, eng: &eng, text: "", ok: false})
}

// progress turns the operations' events into the task's: the deploy and Job
// lines into catalogue lines, the logs as they are. A Job's name is only for
// people with deploy; everyone else reads what the Job does. The
// operations' own end line is left out; the task writes its result itself.
func (t *task) progress() ops.Progress {
	return func(e ops.Event) {
		switch e.Kind {
		case ops.EventDeploying:
			site := names(e.Site)[0]
			t.lineFor(say(i18n.UpdatingSite, site, env(e.Env)), say(i18n.Deploying, site, env(e.Env)))
		case ops.EventJobStarted:
			plain := say(i18n.SavingContent)
			if t.action == ui.ActionRestore {
				plain = say(i18n.PuttingContentBack)
			}

			t.lineFor(plain, say(i18n.JobStarted, names(e.Job)...))
		case ops.EventLog:
			t.add(taskEvent{kind: eventLog, plain: message{key: 0, args: nil}, eng: nil, text: e.Text, ok: false})
		case ops.EventDone:
		}
	}
}

// taskHub keeps the running and recently finished tasks.
type taskHub struct {
	mu    sync.Mutex
	tasks map[string]*task
	now   func() time.Time
}

// newTaskHub returns an empty hub.
func newTaskHub(now func() time.Time) *taskHub {
	return &taskHub{mu: sync.Mutex{}, tasks: map[string]*task{}, now: now}
}

// create registers a new task of the person who, or of the server itself
// when system, and forgets the ones finished more than taskKeep ago, and the
// oldest finished ones beyond taskHistory.
func (h *taskHub) create(env, site string, action ui.Action, who access.Identity, system bool) *task {
	b := make([]byte, taskIDBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never fails since Go 1.24

	t := &task{
		id: hex.EncodeToString(b), env: env, site: site, action: action,
		who: displayName(who), email: who.Email, system: system, started: h.now(),
		mu: sync.Mutex{}, events: nil, done: false, ok: false, finished: time.Time{}, changed: make(chan struct{}),
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	cutoff := h.now().Add(-taskKeep)

	var finished []taskState

	for id, old := range h.tasks {
		st := old.state()

		switch {
		case st.done && st.finished.Before(cutoff):
			delete(h.tasks, id)
		case st.done:
			finished = append(finished, st)
		}
	}

	if extra := len(finished) - taskHistory; extra > 0 {
		slices.SortFunc(finished, func(a, b taskState) int { return a.finished.Compare(b.finished) })

		for _, st := range finished[:extra] {
			delete(h.tasks, st.id)
		}
	}

	h.tasks[t.id] = t

	return t
}

// list reads every task the hub holds, except the ones finished more than
// taskKeep ago, which only the next create forgets: the running ones first,
// newest first, then the finished ones, the latest to end first.
func (h *taskHub) list() []taskState {
	cutoff := h.now().Add(-taskKeep)

	h.mu.Lock()

	states := make([]taskState, 0, len(h.tasks))

	for _, t := range h.tasks {
		st := t.state()
		if !st.done || !st.finished.Before(cutoff) {
			states = append(states, st)
		}
	}

	h.mu.Unlock()

	slices.SortFunc(states, func(a, b taskState) int {
		switch {
		case a.done != b.done:
			if a.done {
				return 1
			}

			return -1
		case a.done:
			return cmp.Or(b.finished.Compare(a.finished), strings.Compare(a.id, b.id))
		default:
			return cmp.Or(b.started.Compare(a.started), strings.Compare(a.id, b.id))
		}
	})

	return states
}

// get finds a task by ID.
func (h *taskHub) get(id string) (*task, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	t, ok := h.tasks[id]

	return t, ok
}

// outcome is how a task's work ended, for its result line and the audit:
// on success done says it, with eng in engineering words for people with
// deploy when set; on failure fail names what failed in the person's words
// and err, which the audit keeps, says why.
type outcome struct {
	err    error
	fail   i18n.Key
	done   message
	eng    *message
	commit string
	detail string
}

// succeeded is an outcome that went well, said in plain words to everyone.
func succeeded(done message, commit, detail string) outcome {
	return outcome{err: nil, fail: i18n.TaskFailed, done: done, eng: nil, commit: commit, detail: detail}
}

// succeededFor is an outcome that went well, said in plain words, and in
// engineering words to people with deploy.
func succeededFor(done, eng message, commit, detail string) outcome {
	return outcome{err: nil, fail: i18n.TaskFailed, done: done, eng: &eng, commit: commit, detail: detail}
}

// failed is an outcome that failed at what fail names, because of err.
func failed(fail i18n.Key, err error, commit, detail string) outcome {
	return outcome{err: err, fail: fail, done: say(fail), eng: nil, commit: commit, detail: detail}
}

// start runs work in the background as a task of the person in sess, under
// the lock already taken, and redirects the browser to its progress page.
func (s *Server) start(
	c *echo.Context, sess session.Session, env, site string, action ui.Action,
	release func(), work func(context.Context, *task) outcome,
) error {
	t, _ := s.launch(c.Request().Context(), sess, false, env, site, action, release, work)

	return c.Redirect(http.StatusSeeOther, "/tasks/"+t.id)
}

// launch runs work in the background as a task of the identity in sess, or
// of the server itself when system, under the lock already taken, and
// returns the task and a channel closed when it has ended. The action is
// audited as started before it runs, so it is in the log even when the
// process dies under it; when work ends the lock is released, then the
// result is written to the task, so a person who acts again as soon as it
// ends is not refused as busy, and the action is audited again with it.
func (s *Server) launch(
	ctx context.Context, sess session.Session, system bool, env, site string, action ui.Action,
	release func(), work func(context.Context, *task) outcome,
) (*task, <-chan struct{}) {
	t := s.tasks.create(env, site, action, sess.Identity, system)
	s.metrics.running.Inc()

	started := s.record(sess, action, env, site)
	started.Result, started.Detail = audit.ResultStarted, "task "+t.id
	s.audit(ctx, started)

	ended := make(chan struct{})

	s.wg.Go(func() {
		defer close(ended)
		defer s.metrics.running.Dec()

		out := work(s.base, t)

		// Whatever the action did to the site, its database state may have
		// changed with it.
		s.databases.forget(env, site)
		release()

		rec := s.record(sess, action, env, site)
		rec.Commit, rec.Detail = out.commit, out.detail

		if out.err != nil {
			rec.Result, rec.Detail = audit.ResultFailed, joinDetail(out.detail, out.err.Error())

			key := out.fail
			if s.base.Err() != nil {
				key = i18n.FailedStopped
			}

			t.finish(taskEvent{kind: eventDone, plain: say(key), eng: nil, text: out.err.Error(), ok: false}, s.now())
		} else {
			rec.Result = audit.ResultOK
			t.finish(taskEvent{kind: eventDone, plain: out.done, eng: out.eng, text: "", ok: true}, s.now())
		}

		s.audit(s.base, rec)
	})

	return t, ended
}

// toLF turns the line ends SSE knows (CRLF and a bare CR as well as LF)
// into LF.
func toLF(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// joinDetail puts two details in one, either may be empty.
func joinDetail(a, b string) string {
	if a == "" {
		return b
	}

	if b == "" {
		return a
	}

	return a + ": " + b
}

// watchable finds a task the person may see: they may view its site.
func (s *Server) watchable(c *echo.Context, id string) (*task, error) {
	t, ok := s.tasks.get(id)
	if !ok {
		return nil, echo.ErrNotFound
	}

	if !s.allows(sessionOf(c), t.env, t.site, access.View) {
		return nil, echo.ErrForbidden
	}

	return t, nil
}

// taskPage renders the progress page of a task.
func (s *Server) taskPage(c *echo.Context) error {
	t, err := s.watchable(c, c.Param("id"))
	if err != nil {
		return err
	}

	l := s.lang(c)
	label := s.envLabels(l).of(t.env)
	view := ui.TaskView{Env: t.env, Site: t.site, EnvLabel: label, Action: t.action, EventsURL: "/events?task=" + t.id}
	title := l.T(i18n.TaskTitle, t.action.Label(l), t.site, label)

	return render(c, http.StatusOK, ui.TaskPage(s.page(c, title), view))
}

// events streams a task's progress as server-sent events, from its first
// event on, until it is done or the browser goes away.
func (s *Server) events(c *echo.Context) error {
	t, err := s.watchable(c, c.QueryParam("task"))
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	l := s.lang(c)
	engineering := s.allows(sessionOf(c), t.env, t.site, access.Deploy)
	envs := s.envLabels(l)
	w := c.Response()
	rc := http.NewResponseController(w)

	// A server-wide write timeout would cut a long restore's stream.
	_ = rc.SetWriteDeadline(time.Time{})

	h := w.Header()
	h.Set(echo.HeaderContentType, "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	ticker := time.NewTicker(keepAlive)
	defer ticker.Stop()

	sent := 0

	for {
		evs, done, changed := t.since(sent)

		for _, e := range evs {
			err := writeEvent(ctx, w, e.kind, e.render(l, envs, engineering, taskBack(t, e), s.support()))
			if err != nil {
				return nil // the browser went away; there is nobody to tell
			}
		}

		sent += len(evs)
		_ = rc.Flush()

		if done {
			return nil
		}

		select {
		case <-ctx.Done():
			return nil
		case <-changed:
		case <-ticker.C:
			_, err := fmt.Fprint(w, ": keep-alive\n\n")
			if err != nil {
				return nil // the browser went away; there is nobody to tell
			}

			_ = rc.Flush()
		}
	}
}

// writeEvent writes one server-sent event whose data is a rendered
// component, one data line per line of HTML. SSE ends a line at CR as well
// as LF, so every line end becomes its own data line: a CR left inside one
// would let a Job's log start a field of its own, such as a fake done event.
func writeEvent(ctx context.Context, w http.ResponseWriter, name string, comp templ.Component) error {
	var buf bytes.Buffer
	err := comp.Render(ctx, &buf)
	if err != nil {
		return err
	}

	var out strings.Builder

	out.WriteString("event: " + name + "\n")

	for line := range strings.Lines(toLF(buf.String())) {
		out.WriteString("data: " + strings.TrimSuffix(line, "\n") + "\n")
	}

	out.WriteString("\n")

	_, err = fmt.Fprint(w, out.String())
	if err != nil {
		return fmt.Errorf("writing an event: %w", err)
	}

	return nil
}
