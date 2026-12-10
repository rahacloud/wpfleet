// Package code is where a site's code lives and what its builds mean for
// the fleet: a project per site on a Git host, the pipelines that build the
// site's image, the image tag a pipeline's commit gives, and whether a new
// build is deployed to the environment that receives builds by itself. It
// does no I/O; the Git host's client and the fleet's files hand it what it
// decides on.
package code

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// DefaultTagLength is how many hex digits of a commit an image tag has by
// default: GitLab's CI_COMMIT_SHORT_SHA.
const DefaultTagLength = 8

// MaxTagLength is the longest tag a commit gives: a full SHA-256 commit.
const MaxTagLength = 64

// StatusSuccess is the status of a pipeline that succeeded.
const StatusSuccess = "success"

// ErrBadCommit is returned for a commit that is not hex digits, or too short
// for the tag asked of it.
var ErrBadCommit = errors.New("not a commit hash long enough for the tag")

// Project is a site's code project on the Git host.
type Project struct {
	// ID is the host's number for the project.
	ID int64 `json:"id"`
	// Path is the project's full path, e.g. web/sites/blog.
	Path string `json:"path"`
	// DefaultBranch is the branch whose builds count; empty when the
	// project has no commit yet.
	DefaultBranch string `json:"defaultBranch"`
	// WebURL is the project's page.
	WebURL string `json:"webURL"`
}

// Pipeline is one CI pipeline of a project.
type Pipeline struct {
	// ID is the host's number for the pipeline.
	ID int64 `json:"id"`
	// SHA is the commit it ran on.
	SHA string `json:"sha"`
	// Ref is the branch or tag it ran for.
	Ref string `json:"ref"`
	// Status is the host's status, e.g. success, failed or running.
	Status string `json:"status"`
	// WebURL is the pipeline's page.
	WebURL string `json:"webURL"`
	// Created is when it was created, and Updated when it last changed.
	Created time.Time `json:"created"`
	// Updated is when its status last changed.
	Updated time.Time `json:"updated"`
}

// Succeeded says whether the pipeline succeeded.
func (p Pipeline) Succeeded() bool {
	return p.Status == StatusSuccess
}

// ProjectPath is the path of a site's project: the site's name under the
// group.
func ProjectPath(group, site string) string {
	return strings.Trim(group, "/") + "/" + site
}

// Tag is the image tag a build of the commit sha pushes: its first length
// hex digits, lowercase, as GitLab's CI_COMMIT_SHORT_SHA is with the default
// length of 8.
func Tag(sha string, length int) (string, error) {
	if length < 1 || length > MaxTagLength || len(sha) < length {
		return "", fmt.Errorf("%w: %q for %d digits", ErrBadCommit, sha, length)
	}

	tag := strings.ToLower(sha[:length])
	if strings.Trim(tag, "0123456789abcdef") != "" {
		return "", fmt.Errorf("%w: %q", ErrBadCommit, sha)
	}

	return tag, nil
}
