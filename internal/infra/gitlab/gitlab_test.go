package gitlab_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/infra/gitlab"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// token is the token the fake server takes.
const token = "glpat-test-token"

// fakeGitLab answers the two endpoints the client uses, checking the token,
// and counts the requests.
type fakeGitLab struct {
	requests atomic.Int32
	queries  atomic.Value
}

func (f *fakeGitLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)

	if r.Header.Get("Private-Token") != token {
		http.Error(w, `{"message":"401 Unauthorized"}`, http.StatusUnauthorized)

		return
	}

	switch r.URL.EscapedPath() {
	case "/api/v4/projects/web%2Fsites%2Fblog":
		_, _ = w.Write([]byte(`{"id": 42, "path_with_namespace": "web/sites/blog", "default_branch": "main",
			"web_url": "https://git.example.com/web/sites/blog", "name": "blog"}`))
	case "/api/v4/projects/42/pipelines":
		f.queries.Store(r.URL.RawQuery)

		if r.URL.Query().Get("ref") == "empty" {
			_, _ = w.Write([]byte(`[]`))

			return
		}

		_, _ = w.Write([]byte(`[{"id": 1001, "iid": 9, "project_id": 42, "sha": "1a2b3c4d5e6f7081",
			"ref": "main", "status": "success", "source": "push",
			"created_at": "2026-12-01T10:00:00.000Z", "updated_at": "2026-12-01T10:05:00.000Z",
			"web_url": "https://git.example.com/web/sites/blog/-/pipelines/1001"}]`))
	case "/api/v4/projects/43/pipelines":
		http.Error(w, "upstream down\n\nretry later", http.StatusBadGateway)
	default:
		http.Error(w, `{"message":"404 Project Not Found"}`, http.StatusNotFound)
	}
}

func newClient(t *testing.T, tok string) (*gitlab.Client, *fakeGitLab) {
	t.Helper()

	fake := &fakeGitLab{} //nolint:exhaustruct_v5 // zero counters
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	c, err := gitlab.New(srv.URL+"/", tok, srv.Client())
	testutil.NoError(t, err)

	return c, fake
}

func TestProject(t *testing.T) {
	t.Parallel()

	c, fake := newClient(t, token)

	p, err := c.Project(context.Background(), "web/sites/blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "id", p.ID, int64(42))
	testutil.Equal(t, "path", p.Path, "web/sites/blog")
	testutil.Equal(t, "default branch", p.DefaultBranch, "main")
	testutil.Equal(t, "web", p.WebURL, "https://git.example.com/web/sites/blog")

	// A second read comes from the cache.
	_, err = c.Project(context.Background(), "web/sites/blog")
	testutil.NoError(t, err)
	testutil.Equal(t, "requests", fake.requests.Load(), int32(1))

	_, err = c.Project(context.Background(), "web/sites/shop")
	testutil.ErrorIs(t, err, gitlab.ErrNotFound)
}

func TestLatestPipeline(t *testing.T) {
	t.Parallel()

	c, fake := newClient(t, token)

	p, err := c.LatestPipeline(context.Background(), 42, "main", "success")
	testutil.NoError(t, err)
	testutil.Equal(t, "id", p.ID, int64(1001))
	testutil.Equal(t, "sha", p.SHA, "1a2b3c4d5e6f7081")
	testutil.Equal(t, "status", p.Status, "success")
	testutil.True(t, "succeeded", p.Succeeded())
	testutil.Equal(t, "web", p.WebURL, "https://git.example.com/web/sites/blog/-/pipelines/1001")
	testutil.Equal(t, "updated", p.Updated, time.Date(2026, 12, 1, 10, 5, 0, 0, time.UTC))

	query, _ := fake.queries.Load().(string)
	testutil.Contains(t, "query", query, "order_by=id", "per_page=1", "ref=main", "sort=desc", "status=success")

	_, err = c.LatestPipeline(context.Background(), 42, "main", "")
	testutil.NoError(t, err)

	query, _ = fake.queries.Load().(string)
	testutil.NotContains(t, "any status", query, "status=")

	_, err = c.LatestPipeline(context.Background(), 42, "empty", "success")
	testutil.ErrorIs(t, err, gitlab.ErrNoPipeline)

	_, err = c.LatestPipeline(context.Background(), 43, "main", "success")

	statusErr, ok := errors.AsType[*gitlab.StatusError](err)
	testutil.True(t, "a status error", ok)
	testutil.Equal(t, "code", statusErr.Code, http.StatusBadGateway)
	testutil.Equal(t, "message on one line", statusErr.Message, "upstream down retry later")
}

func TestWrongToken(t *testing.T) {
	t.Parallel()

	c, _ := newClient(t, "glpat-wrong")

	_, err := c.Project(context.Background(), "web/sites/blog")
	testutil.ErrorIs(t, err, gitlab.ErrUnauthorized)
	testutil.NotContains(t, "the token is never in an error", err.Error(), "glpat-wrong")
}

func TestNewRefusesPlainHTTP(t *testing.T) {
	t.Parallel()

	_, err := gitlab.New("http://git.example.com", token, nil)
	testutil.ErrorIs(t, err, gitlab.ErrInvalid)
	testutil.True(t, "no token in the error", !strings.Contains(err.Error(), token))

	_, err = gitlab.New("/no/host", token, nil)
	testutil.ErrorIs(t, err, gitlab.ErrInvalid)

	_, err = gitlab.New("https://git.example.com", token, nil)
	testutil.NoError(t, err)

	_, err = gitlab.New("http://localhost:8080", token, nil)
	testutil.NoError(t, err)
}
