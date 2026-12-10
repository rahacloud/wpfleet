// Package gitlab reads the sites' code projects and their pipelines from
// GitLab's REST API (v4) with plain net/http: a project by its path, for
// its default branch, and the newest pipeline of a branch, of any status or
// of one. It caches the projects, whose default branch rarely changes, and
// never writes the token anywhere but in the PRIVATE-TOKEN header.
package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/code"
)

// ProjectTTL is how long a project read is reused: its default branch
// rarely changes, and the server asks for it every minute for every site.
const ProjectTTL = time.Hour

// requestTimeout bounds one request to GitLab.
const requestTimeout = 30 * time.Second

// maxBody is the largest answer read: a project or one pipeline is a few
// KiB.
const maxBody = 1 << 20

// maxMessage is how much of an error answer an error quotes.
const maxMessage = 200

// tokenHeader carries a personal, project or group access token: GitLab's
// PRIVATE-TOKEN, which HTTP reads without case.
const tokenHeader = "Private-Token"

// Errors of the client.
var (
	// ErrInvalid is returned by New for an address it will not send the
	// token to.
	ErrInvalid = errors.New("invalid GitLab address")
	// ErrNotFound is GitLab's 404: the project does not exist, or the token
	// may not see it.
	ErrNotFound = errors.New("not found on GitLab, or the token may not read it")
	// ErrUnauthorized is GitLab's 401 or 403: the token is wrong, expired or
	// lacks the read_api scope.
	ErrUnauthorized = errors.New("GitLab refused the token")
	// ErrNoPipeline is returned when a branch has no pipeline that matches.
	ErrNoPipeline = errors.New("no pipeline")
)

// StatusError is an answer of GitLab with an unexpected status.
type StatusError struct {
	// Code is the HTTP status.
	Code int
	// Message is the start of the answer's body.
	Message string
}

// Error says what GitLab answered.
func (e *StatusError) Error() string {
	return fmt.Sprintf("GitLab answered %d: %s", e.Code, e.Message)
}

// Client reads one GitLab instance with one token.
type Client struct {
	base  *url.URL
	token string
	http  *http.Client
	now   func() time.Time

	mu       sync.Mutex
	projects map[string]cachedProject
}

// cachedProject is a project and when it was read.
type cachedProject struct {
	project code.Project
	at      time.Time
}

// New returns a client of the instance at baseURL, e.g.
// https://git.example.com, that sends token. Plain http is refused, since
// the token would cross the network in clear text, except to a loopback
// address, which never leaves the machine (tests). A nil hc uses a client
// with a timeout of its own.
func New(baseURL, token string, hc *http.Client) (*Client, error) {
	u, err := url.Parse(strings.TrimSuffix(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	switch {
	case u.Host == "":
		return nil, fmt.Errorf("%w: %q has no host", ErrInvalid, baseURL)
	case u.Scheme == "https":
	case u.Scheme == "http" && loopback(u.Hostname()):
	default:
		return nil, fmt.Errorf("%w: the token needs an https address, not %q", ErrInvalid, u.Scheme)
	}

	if hc == nil {
		//nolint:exhaustruct_v5 // net/http's defaults with a timeout
		hc = &http.Client{Timeout: requestTimeout}
	}

	return &Client{
		base: u, token: token, http: hc, now: time.Now, mu: sync.Mutex{}, projects: map[string]cachedProject{},
	}, nil
}

// loopback reports whether host is localhost or a loopback address.
func loopback(host string) bool {
	ip := net.ParseIP(host)

	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// project is GitLab's project, as far as wpfleet reads it.
type project struct {
	ID                int64  `json:"id"`
	PathWithNamespace string `json:"path_with_namespace"`
	DefaultBranch     string `json:"default_branch"`
	WebURL            string `json:"web_url"`
}

// pipeline is GitLab's pipeline, as far as wpfleet reads it.
type pipeline struct {
	ID        int64     `json:"id"`
	SHA       string    `json:"sha"`
	Ref       string    `json:"ref"`
	Status    string    `json:"status"`
	WebURL    string    `json:"web_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Project reads the project at path, e.g. web/sites/blog (GET
// /projects/:id with the path encoded), and reuses it for ProjectTTL.
func (c *Client) Project(ctx context.Context, path string) (code.Project, error) {
	c.mu.Lock()
	cached, ok := c.projects[path]
	c.mu.Unlock()

	if ok && c.now().Sub(cached.at) < ProjectTTL {
		return cached.project, nil
	}

	p, err := get[project](ctx, c, "projects/"+url.PathEscape(path), nil)
	if err != nil {
		return code.Project{}, fmt.Errorf("project %s: %w", path, err)
	}

	got := code.Project{ID: p.ID, Path: p.PathWithNamespace, DefaultBranch: p.DefaultBranch, WebURL: p.WebURL}

	c.mu.Lock()
	c.projects[path] = cachedProject{project: got, at: c.now()}
	c.mu.Unlock()

	return got, nil
}

// LatestPipeline reads the newest pipeline of ref in the project, by ID,
// with the given status, or of any status when status is empty (GET
// /projects/:id/pipelines?ref=&status=&order_by=id&sort=desc&per_page=1).
// A branch without one is ErrNoPipeline.
func (c *Client) LatestPipeline(ctx context.Context, projectID int64, ref, status string) (code.Pipeline, error) {
	q := url.Values{"ref": {ref}, "order_by": {"id"}, "sort": {"desc"}, "per_page": {"1"}}
	if status != "" {
		q.Set("status", status)
	}

	list, err := get[[]pipeline](ctx, c, "projects/"+strconv.FormatInt(projectID, 10)+"/pipelines", q)
	if err != nil {
		return code.Pipeline{}, fmt.Errorf("pipelines of project %d: %w", projectID, err)
	}

	if len(list) == 0 {
		return code.Pipeline{}, fmt.Errorf("%w on %s", ErrNoPipeline, ref)
	}

	p := list[0]

	return code.Pipeline{
		ID: p.ID, SHA: p.SHA, Ref: p.Ref, Status: p.Status, WebURL: p.WebURL, Created: p.CreatedAt, Updated: p.UpdatedAt,
	}, nil
}

// get reads /api/v4/<path>?<query> of c as JSON. The path is already
// escaped, so a project path keeps its %2F.
//
//nolint:ireturn // T is the concrete type of the answer each caller names
func get[T any](ctx context.Context, c *Client, path string, query url.Values) (T, error) {
	var out T

	u := c.base.JoinPath("api", "v4")
	raw := u.String() + "/" + path

	if len(query) > 0 {
		raw += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return out, fmt.Errorf("making the request: %w", err)
	}

	req.Header.Set(tokenHeader, c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return out, fmt.Errorf("asking GitLab: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // a read body; its errors are the read's

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return out, fmt.Errorf("reading GitLab's answer: %w", err)
	}

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return out, ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return out, ErrUnauthorized
	case resp.StatusCode != http.StatusOK:
		return out, &StatusError{Code: resp.StatusCode, Message: message(body)}
	}

	err = json.Unmarshal(body, &out)
	if err != nil {
		return out, fmt.Errorf("reading GitLab's answer: %w", err)
	}

	return out, nil
}

// message is the start of an error answer on one line.
func message(body []byte) string {
	s := strings.Join(strings.Fields(string(body)), " ")
	if len(s) > maxMessage {
		s = strings.ToValidUTF8(s[:maxMessage], "") + "…"
	}

	return s
}
