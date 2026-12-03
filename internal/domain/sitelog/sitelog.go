// Package sitelog reads the lines a site's web container writes. The
// official WordPress image sends Apache's access log to stdout and its error
// log, PHP's errors among them, to stderr; the Kubernetes log API merges the
// two streams, so a line is told apart by how it starts. The package is pure.
package sitelog

import (
	"regexp"
	"strings"
)

// apacheLevel matches the start of an Apache error-log line in the default
// ErrorLogFormat: the time in brackets, then the "[module:level]" field,
// such as "[php:error]" or "[core:crit]". It is anchored at the start of the
// line, so an access-log line, which starts with the client's address, never
// matches whatever its request path holds.
var apacheLevel = regexp.MustCompile(
	`^\[[^\]]*\] \[[a-z0-9_]*:(emerg|alert|crit|error|warn|notice|info|debug|trace[1-8])\]`,
)

// errorLevels are the Apache levels that count as errors; warnings and
// notices do not, so the filter stays short enough to read.
//
//nolint:gochecknoglobals // a fixed set of names
var errorLevels = map[string]bool{"emerg": true, "alert": true, "crit": true, "error": true}

// phpErrors are the prefixes PHP gives its fatal errors when it writes them
// itself, outside Apache's error log: wp-cli, a CLI script, the entrypoint.
//
//nolint:gochecknoglobals // a fixed list of messages
var phpErrors = []string{
	"PHP Fatal error:",
	"PHP Parse error:",
	"PHP Recoverable fatal error:",
	"PHP Catchable fatal error:",
	"PHP Core error:",
	"PHP Compile error:",
}

// IsError reports whether a log line is an error: an Apache error-log line
// at the level error or above (a PHP fatal error under mod_php is
// "[php:error]"), or a line that starts with a PHP fatal error's prefix.
// Access-log lines, warnings, notices and the image's start-up messages are
// not, and neither is a line that only holds such text further on, like an
// access-log line whose request path does.
func IsError(line string) bool {
	if m := apacheLevel.FindStringSubmatch(line); m != nil {
		return errorLevels[m[1]]
	}

	return hasPHPErrorPrefix(line)
}

// hasPHPErrorPrefix reports whether line starts with one of PHP's fatal error
// prefixes.
func hasPHPErrorPrefix(line string) bool {
	for _, p := range phpErrors {
		if strings.HasPrefix(line, p) {
			return true
		}
	}

	return false
}
