package values

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ErrSecretMismatch is returned by KeepScalars when one version of a site
// file sets a value that the other leaves unset, so the value cannot be kept
// as it is without inventing or dropping it.
var ErrSecretMismatch = errors.New("a secret is set in one version of the site file and not in the other")

// scalar is a scalar value node found at a path, and whether the mapping
// that holds it is a flow mapping.
type scalar struct {
	node *yaml.Node
	flow bool
}

// set reports whether the scalar holds a value: an empty value or an
// explicit null counts as unset.
func (s scalar) set() bool {
	return s.node != nil && s.node.Tag != "!!null" && s.node.Value != ""
}

// scalarAt finds the value at the dot-separated path under root, a block
// mapping or nil. A path that is missing gives the zero scalar; one that
// leads to something other than a scalar is ErrUnsupportedLayout.
func scalarAt(root *yaml.Node, path string) (scalar, error) {
	node, flow := root, false

	for key := range strings.SplitSeq(path, ".") {
		if node == nil || node.Kind != yaml.MappingNode {
			return scalar{node: nil, flow: false}, nil
		}

		flow = node.Style&yaml.FlowStyle != 0
		_, node = mappingValue(node, key)
	}

	if node == nil {
		return scalar{node: nil, flow: false}, nil
	}

	if node.Kind != yaml.ScalarNode {
		return scalar{node: nil, flow: false}, fmt.Errorf("%w: %s on line %d is not a scalar",
			ErrUnsupportedLayout, path, node.Line)
	}

	return scalar{node: node, flow: flow}, nil
}

// KeepScalars returns src, a site file, with the value at each of paths set
// to the value from has there, so that a site file from another commit keeps
// the current file's secrets. Only the bytes of those values change, as with
// SetImage. A path that both files leave unset stays unset; a path that one
// sets and the other does not is ErrSecretMismatch, since keeping it would
// mean adding or dropping a secret. A layout it cannot edit in place is
// ErrUnsupportedLayout.
func KeepScalars(src, from []byte, paths []string) ([]byte, error) {
	srcRoot, _, err := parseRoot(src)
	if err != nil {
		return nil, err
	}

	fromRoot, _, err := parseRoot(from)
	if err != nil {
		return nil, err
	}

	ed := newEditor(src)
	wanted := map[string]string{}

	for _, path := range paths {
		err = keepScalar(ed, srcRoot, fromRoot, path, wanted)
		if err != nil {
			return nil, err
		}
	}

	out := ed.apply()

	return out, checkScalars(out, wanted)
}

// keepScalar queues on ed the edit that sets the value at path under
// srcRoot to the value under fromRoot, and records that value in wanted
// for checkScalars. Nothing is queued when both leave it unset or both
// hold the same value.
func keepScalar(ed *editor, srcRoot, fromRoot *yaml.Node, path string, wanted map[string]string) error {
	have, err := scalarAt(srcRoot, path)
	if err != nil {
		return err
	}

	want, err := scalarAt(fromRoot, path)
	if err != nil {
		return err
	}

	switch {
	case !have.set() && !want.set():
		return nil
	case have.set() != want.set():
		return fmt.Errorf("%w: %s", ErrSecretMismatch, path)
	}

	wanted[path] = want.node.Value

	if have.node.Value == want.node.Value {
		return nil
	}

	err = ed.replaceScalar(have.node, have.flow, want.node.Value)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return nil
}

// RedactScalars returns src with the value at each of paths that is set
// written as mask, for showing a site file without its secrets. It edits in
// place like KeepScalars and changes nothing else.
func RedactScalars(src []byte, paths []string, mask string) ([]byte, error) {
	root, _, err := parseRoot(src)
	if err != nil {
		return nil, err
	}

	ed := newEditor(src)

	for _, path := range paths {
		have, err := scalarAt(root, path)
		if err != nil {
			return nil, err
		}

		if !have.set() {
			continue
		}

		err = ed.replaceScalar(have.node, have.flow, mask)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}

	return ed.apply(), nil
}

// checkScalars parses out again and checks that every path holds the value
// wanted, so an edit that went wrong is never written.
func checkScalars(out []byte, wanted map[string]string) error {
	root, _, err := parseRoot(out)
	if err != nil {
		return fmt.Errorf("the edited file does not parse: %w", err)
	}

	for path, value := range wanted {
		got, err := scalarAt(root, path)
		if err != nil {
			return err
		}

		if !got.set() || got.node.Value != value {
			return fmt.Errorf("%w: %s did not read back as written", ErrUnsupportedLayout, path)
		}
	}

	return nil
}

// PlanContent computes the edit that replaces the site file at path with
// content, keeping the values at keep as the file has them now
// (KeepScalars). It writes nothing; the edit's Write refuses a file that
// changed since it was read.
func PlanContent(path string, content []byte, keep []string) (ImageEdit, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the caller names the site file to edit
	if err != nil {
		return ImageEdit{}, fmt.Errorf("reading site file: %w", err)
	}

	out, err := KeepScalars(content, data, keep)
	if err != nil {
		return ImageEdit{}, fmt.Errorf("%s: %w", path, err)
	}

	return ImageEdit{Path: path, Before: data, After: out}, nil
}
