package settings

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// iniLine is one "key = value" line of php.ini: a directive name, which may
// carry an index such as [0], an equals sign, and a value to the line's end.
var iniLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.\-]*)(?:\[[^\]=]*\])?\s*=`)

// managedDirectives are the php.ini directives that a setting or the chart
// already writes to the same fragment: a line of php.extraIni would come
// after it and win, so the form would show a value the site does not run
// with. Each names where it is set.
func managedDirectives() []string {
	return []string{
		"upload_max_filesize", // php.uploadMaxFilesize
		"post_max_size",       // php.uploadMaxFilesize
		"memory_limit",        // php.memoryLimit
		"max_execution_time",  // php.maxExecutionTime
		"max_input_time",      // php.maxExecutionTime
		"date.timezone",       // php.timezone
	}
}

// deniedDirectives load code that is neither the image's nor the site
// file's: an extension is a native library outside the image's review, and
// a prepended or appended file runs on every request, which would make a
// file someone uploaded into code.
func deniedDirectives() []string {
	return []string{"extension", "zend_extension", "auto_prepend_file", "auto_append_file"}
}

// LineError is the refusal of one line of a PHPIni value, so a form can
// point at it.
type LineError struct {
	// Line is the line refused, counted from 1.
	Line int
	// Directive is the directive on it; "" when the line is not one.
	Directive string
	// Err says why: ErrNotIni, ErrManagedDirective or ErrDeniedDirective.
	Err error
}

// Error says which line was refused and why.
func (e *LineError) Error() string {
	if e.Directive == "" {
		return fmt.Sprintf("line %d %s", e.Line, e.Err)
	}

	return fmt.Sprintf("%s on line %d %s", e.Directive, e.Line, e.Err)
}

// Unwrap gives the reason, so errors.Is finds it.
func (e *LineError) Unwrap() error {
	return e.Err
}

// NormalizeText is free text as a site file keeps it and as the form's text
// is compared with it: line breaks as \n, no spaces at the end of a line, no
// blank lines before the first line or after the last, and one line break at
// the end; "" when nothing is left. A browser sends a text area's lines
// with \r\n, and a YAML literal block ends in one \n, so both read the same.
func NormalizeText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRightFunc(line, unicode.IsSpace)
	}

	first := slices.IndexFunc(lines, func(l string) bool { return l != "" })
	if first < 0 {
		return ""
	}

	last := len(lines) - 1
	for lines[last] == "" {
		last--
	}

	return strings.Join(lines[first:last+1], "\n") + "\n"
}

// parseText normalises free text and checks it as php.ini lines or as PHP
// code: at most MaxTextBytes, no control character, and the rules of its
// kind. The empty text passes.
func parseText(kind Kind, text string) (string, error) {
	text = NormalizeText(text)

	if len(text) > MaxTextBytes {
		return "", fmt.Errorf("%w: at most %d bytes", ErrTooLong, MaxTextBytes)
	}

	if strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return "", ErrControlChar
	}

	var err error

	switch kind {
	case PHPIni:
		err = checkIni(text)
	case PHPCode:
		err = checkCode(text)
	case Bool, Int, Hosts, HostPatterns, CPU, Memory, PHPSize:
	}

	if err != nil {
		return "", err
	}

	return text, nil
}

// checkIni refuses a line that is not "key = value", a comment or blank, and
// a directive that is managed elsewhere or loads code; the error names the
// line.
func checkIni(text string) error {
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}

		m := iniLine.FindStringSubmatch(line)
		if m == nil {
			return &LineError{Line: i + 1, Directive: "", Err: ErrNotIni}
		}

		name := strings.ToLower(m[1])

		switch {
		case slices.Contains(managedDirectives(), name):
			return &LineError{Line: i + 1, Directive: m[1], Err: ErrManagedDirective}
		case slices.Contains(deniedDirectives(), name):
			return &LineError{Line: i + 1, Directive: m[1], Err: ErrDeniedDirective}
		}
	}

	return nil
}

// checkCode refuses PHP code with an opening tag or a closing one.
func checkCode(text string) error {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "<?php") || strings.Contains(lower, "<?=") || strings.Contains(lower, "?>") {
		return ErrPHPTag
	}

	return nil
}
