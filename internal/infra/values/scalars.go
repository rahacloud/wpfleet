package values

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ErrKeptValueMismatch is returned by KeepScalars when the other version of
// a site file sets a value that the current one leaves unset: keeping the
// current value would mean deleting the key, and the site would then take
// the value from the files shared by the environment instead.
var ErrKeptValueMismatch = errors.New("a kept value is set in the earlier site file and not in the current one")

// nullTag is the tag of a YAML null, which a key without a value has.
const nullTag = "!!null"

// strTag is the tag of a YAML string.
const strTag = "!!str"

// scalar is a scalar value node found at a path, and whether the mapping
// that holds it is a flow mapping.
type scalar struct {
	node *yaml.Node
	flow bool
}

// set reports whether the scalar holds a value: an empty value or an
// explicit null counts as unset.
func (s scalar) set() bool {
	return s.node != nil && s.node.Tag != nullTag && s.node.Value != ""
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
// SetImage. A path that both files leave unset stays unset. A path that from
// sets and src does not is added: under its parent key when src has it, or
// in a new block at the end of the file; only two-level paths can be added.
// A path that src sets and from does not is ErrKeptValueMismatch, since
// keeping it would mean deleting a key. A layout it cannot edit in place is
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
	wanted := map[string]*yaml.Node{}

	var missing []string

	for _, path := range paths {
		add, err := keepScalar(ed, srcRoot, fromRoot, path, wanted)
		if err != nil {
			return nil, err
		}

		if add {
			missing = append(missing, path)
		}
	}

	err = ed.addScalars(srcRoot, missing, wanted)
	if err != nil {
		return nil, err
	}

	out := ed.apply()

	return out, checkScalars(out, wanted)
}

// keepScalar queues on ed the edit that sets the value at path under
// srcRoot to the value under fromRoot, and records that value in wanted
// for checkScalars. Nothing is queued when both leave it unset or both
// hold the same value of the same type: a plain 0123 and a quoted "0123"
// have the same text but Helm reads the first as a number, so the second
// replaces it. add is true when srcRoot has no key at path, so the caller
// must add it.
func keepScalar(
	ed *editor, srcRoot, fromRoot *yaml.Node, path string, wanted map[string]*yaml.Node,
) (bool, error) {
	have, err := scalarAt(srcRoot, path)
	if err != nil {
		return false, err
	}

	want, err := scalarAt(fromRoot, path)
	if err != nil {
		return false, err
	}

	switch {
	case !want.set() && !have.set():
		return false, nil
	case !want.set():
		return false, fmt.Errorf("%w: %s", ErrKeptValueMismatch, path)
	}

	wanted[path] = want.node

	switch {
	case have.node == nil:
		return true, nil
	case sameScalar(have.node, want.node):
		return false, nil
	case have.node.Tag == nullTag:
		return false, fmt.Errorf("%w: %s on line %d has no value to replace",
			ErrUnsupportedLayout, path, have.node.Line)
	}

	err = ed.replaceKept(have, want.node)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}

	return false, nil
}

// sameScalar reports whether a and b hold the same value: the same text
// and the same type.
func sameScalar(a, b *yaml.Node) bool {
	return a.Value == b.Value && a.Tag == b.Tag
}

// replaceKept queues on e the edit that replaces the scalar have with the
// value of want: a string in have's quoting, anything else plain.
func (e *editor) replaceKept(have scalar, want *yaml.Node) error {
	if want.Tag == strTag {
		return e.replaceScalar(have.node, have.flow, want.Value)
	}

	return e.replacePlain(have.node, have.flow, want)
}

// replacePlain queues on e the edit that replaces the scalar node, in a
// flow mapping when flow is set, with want written plain, as the current
// file has it, so a value that is not a string (an unquoted 0123) keeps
// its type. A value that is not a plain scalar, such as a tagged one, is
// ErrUnsupportedLayout.
func (e *editor) replacePlain(node *yaml.Node, flow bool, want *yaml.Node) error {
	if want.Style != 0 || node.Anchor != "" {
		return fmt.Errorf("%w: the value on line %d is neither a string nor a plain scalar",
			ErrUnsupportedLayout, want.Line)
	}

	start, err := e.offset(node.Line, node.Column)
	if err != nil {
		return err
	}

	end, err := e.scalarEnd(node, start, flow)
	if err != nil {
		return err
	}

	e.edits = append(e.edits, edit{start: start, end: end, text: want.Value})

	return nil
}

// additions are the keys a rollback adds to a site file, grouped by their
// parent key: parents in the order of the paths, the keys under each parent
// in the same order, and the value of each key.
type additions struct {
	parents []string
	keys    map[string][]string
	values  map[string]map[string]string
}

// groupAdditions groups paths, two-level dot-separated paths, by their
// parent key, with their values from wanted. A path of another depth is
// ErrUnsupportedLayout.
func groupAdditions(paths []string, wanted map[string]*yaml.Node) (additions, error) {
	add := additions{parents: nil, keys: map[string][]string{}, values: map[string]map[string]string{}}

	for _, path := range paths {
		parent, key, ok := strings.Cut(path, ".")
		if !ok || strings.Contains(key, ".") {
			return add, fmt.Errorf("%w: only a key one level down can be added, not %s", ErrUnsupportedLayout, path)
		}

		if _, seen := add.keys[parent]; !seen {
			add.parents = append(add.parents, parent)
			add.values[parent] = map[string]string{}
		}

		add.keys[parent] = append(add.keys[parent], key)
		add.values[parent][key] = wanted[path].Value
	}

	return add, nil
}

// addScalars queues on ed the edits that add the keys at paths, which root
// does not have, with their values from wanted. Each key goes under its
// parent key when root has that as a block mapping or an empty value, and
// the parents root does not have are appended at the end of the file, in
// the order of paths. Every value is written as a string, so one that is
// not a string fails checkScalars rather than change its type.
func (e *editor) addScalars(root *yaml.Node, paths []string, wanted map[string]*yaml.Node) error {
	if len(paths) == 0 {
		return nil
	}

	add, err := groupAdditions(paths, wanted)
	if err != nil {
		return err
	}

	indent := defaultIndent
	if root != nil {
		indent = indentUnit(root)
	}

	var appended []string

	for _, parent := range add.parents {
		var key, value *yaml.Node
		if root != nil {
			key, value = mappingValue(root, parent)
		}

		if value == nil {
			appended = append(appended, parent)

			continue
		}

		err = e.addUnder(key, value, indent, add.keys[parent], add.values[parent])
		if err != nil {
			return err
		}
	}

	return e.appendBlocks(appended, indent, add.keys, add.values)
}

// addUnder queues on e the edit that adds keys, with their values, under
// the parent key whose value is value: an empty value gets them one indent
// deeper than key, and a block mapping gets them in the column of its first
// key. Anything else is ErrUnsupportedLayout.
func (e *editor) addUnder(key, value *yaml.Node, indent int, keys []string, values map[string]string) error {
	switch {
	case value.Kind == yaml.ScalarNode && value.Tag == nullTag && value.Value == "":
		return e.insertAfter(key, key.Column-1+indent, values, keys)
	case value.Kind == yaml.MappingNode && value.Style&yaml.FlowStyle == 0 && len(value.Content) > 0:
		return e.insertAfter(key, value.Content[0].Column-1, values, keys)
	default:
		return fmt.Errorf("%w: %s on line %d is not a block mapping to add %s to",
			ErrUnsupportedLayout, key.Value, key.Line, strings.Join(keys, ", "))
	}
}

// appendBlocks queues on e one edit that appends a block for each of
// parents at the end of the file, with its keys and their values. It goes
// first in e's edits, so that apply puts a key inserted after the file's
// last line before these blocks rather than after them.
func (e *editor) appendBlocks(
	parents []string, indent int, keys map[string][]string, values map[string]map[string]string,
) error {
	if len(parents) == 0 {
		return nil
	}

	var b strings.Builder

	if len(e.src) > 0 && e.src[len(e.src)-1] != '\n' {
		b.WriteString("\n")
	}

	for _, parent := range parents {
		b.WriteString(parent + ":\n")

		for _, k := range keys[parent] {
			text, err := formatScalar(0, values[parent][k])
			if err != nil {
				return err
			}

			b.WriteString(strings.Repeat(" ", indent) + k + ": " + text + "\n")
		}
	}

	e.edits = slices.Insert(e.edits, 0, edit{start: len(e.src), end: len(e.src), text: b.String()})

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
// wanted, with the same text and type, so an edit that went wrong is never
// written.
func checkScalars(out []byte, wanted map[string]*yaml.Node) error {
	root, _, err := parseRoot(out)
	if err != nil {
		return fmt.Errorf("the edited file does not parse: %w", err)
	}

	for path, value := range wanted {
		got, err := scalarAt(root, path)
		if err != nil {
			return err
		}

		if !got.set() || !sameScalar(got.node, value) {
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
