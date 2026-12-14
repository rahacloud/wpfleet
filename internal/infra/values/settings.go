package values

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ErrEmptyPath is returned for a Setting without a path.
var ErrEmptyPath = errors.New("a setting needs a path")

// Setting is one value to write into a site file: a string, a block of
// text, a whole number, a boolean or a list of strings, at a dot-separated
// path; or the removal of the key there.
type Setting struct {
	// Path is the dot-separated key, e.g. php.memoryLimit.
	Path string
	// Value is what it becomes; make it with Text, Block, Number, Flag, List
	// or Unset.
	Value Scalar
}

// Scalar is the value of a Setting. Its zero value is the empty string.
type Scalar struct {
	kind scalarKind
	text string
	num  int
	flag bool
	list []string
}

// scalarKind is the YAML type a Scalar is written as.
type scalarKind int

const (
	kindText scalarKind = iota
	kindNumber
	kindFlag
	kindList
	kindBlock
	kindUnset
)

// Text is a string value.
func Text(s string) Scalar {
	return Scalar{kind: kindText, text: s, num: 0, flag: false, list: nil}
}

// Number is a whole number.
func Number(n int) Scalar {
	return Scalar{kind: kindNumber, text: "", num: n, flag: false, list: nil}
}

// Flag is a boolean.
func Flag(b bool) Scalar {
	return Scalar{kind: kindFlag, text: "", num: 0, flag: b, list: nil}
}

// List is a list of strings, written in flow style ([a, b]).
func List(items []string) Scalar {
	return Scalar{kind: kindList, text: "", num: 0, flag: false, list: append([]string{}, items...)}
}

// Decoded is the value as yaml.Unmarshal into a Tree gives it back, for the
// check that an edit changed only what it should and for merging it into
// a site's values.
func (s Scalar) Decoded() any {
	switch s.kind {
	case kindNumber:
		return s.num
	case kindFlag:
		return s.flag
	case kindList:
		out := make([]any, 0, len(s.list))
		for _, item := range s.list {
			out = append(out, item)
		}

		return out
	case kindText, kindBlock:
		return s.text
	case kindUnset:
		return nil
	default:
		return s.text
	}
}

// format writes the value as YAML text; a string keeps the quoting style of
// the scalar it replaces.
func (s Scalar) format(style yaml.Style) (string, error) {
	switch s.kind {
	case kindNumber:
		return strconv.Itoa(s.num), nil
	case kindFlag:
		return strconv.FormatBool(s.flag), nil
	case kindList:
		items := make([]string, 0, len(s.list))

		for _, item := range s.list {
			text, err := formatScalar(0, item)
			if err != nil {
				return "", err
			}

			items = append(items, text)
		}

		return "[" + strings.Join(items, ", ") + "]", nil
	case kindText:
		return formatScalar(style, s.text)
	case kindBlock, kindUnset:
		return "", fmt.Errorf("%w: a block or a removal is not one line", ErrUnsupportedLayout)
	default:
		return formatScalar(style, s.text)
	}
}

// SettingsEdit is the edit SetSettings makes to one site file, computed but
// not yet written. Write refuses with ErrChangedOnDisk a file that changed
// since it was read.
type SettingsEdit ImageEdit

// Changed reports whether the edit changes the file.
func (e SettingsEdit) Changed() bool {
	return ImageEdit(e).Changed()
}

// Write writes the edited file, unless the edit changes nothing.
func (e SettingsEdit) Write() error {
	return ImageEdit(e).Write()
}

// PlanSettings reads the site file at path and computes the edit that sets
// every setting, in order. Like PlanImage, only the bytes of the values it
// changes move: comments, key order, quoting and every other line stay. A
// missing key is added as the first key of its mapping, a missing mapping is
// appended at the end of the file, and a list is written in flow style on
// its key's line. A Block is written as a literal block below its key,
// replacing a one-line value or a block; Unset removes the key's lines and a
// mapping it leaves empty. A layout it cannot edit that way (an anchor, a
// flow mapping without the key, a comment between list items) is refused
// with ErrUnsupportedLayout. It writes nothing.
func PlanSettings(path string, settings []Setting) (SettingsEdit, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the caller names the site file to edit
	if err != nil {
		return SettingsEdit{}, fmt.Errorf("reading site file: %w", err)
	}

	out, err := setSettings(data, settings)
	if err != nil {
		return SettingsEdit{}, fmt.Errorf("%s: %w", path, err)
	}

	return SettingsEdit{Path: path, Before: data, After: out}, nil
}

// setSettings is PlanSettings on bytes: each setting is applied to the
// result of the one before, and the whole is verified at the end.
func setSettings(src []byte, settings []Setting) ([]byte, error) {
	out := src

	for _, s := range settings {
		if s.Path == "" {
			return nil, ErrEmptyPath
		}

		var err error

		if s.Value.kind == kindUnset {
			out, err = unset(out, strings.Split(s.Path, "."))
		} else {
			out, err = setOne(out, strings.Split(s.Path, "."), s.Value)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Path, err)
		}
	}

	return verifySettings(src, out, settings)
}

// setOne writes one value at keys.
func setOne(src []byte, keys []string, value Scalar) ([]byte, error) {
	root, ok, err := parseRoot(src)
	if err != nil {
		return nil, err
	}

	if !ok {
		return appendBlock(src, 0, defaultIndent, keys, value)
	}

	indent := indentUnit(root)
	ed := newEditor(src)

	at := descend(root, keys)

	switch {
	case at.key == nil:
		return appendBlock(src, 0, indent, at.rest, value)
	case len(at.rest) == 0 && value.kind == kindBlock:
		err = ed.replaceWithBlock(at.key, at.node, at.parent.Style&yaml.FlowStyle != 0, indent, value)
	case len(at.rest) == 0:
		err = ed.replaceValue(at.key, at.node, at.parent.Style&yaml.FlowStyle != 0, value)
	case at.node.Kind == yaml.MappingNode, isEmptyNull(at.node):
		err = ed.insertBlock(at.key, at.node, indent, at.rest, value)
	default:
		return nil, fmt.Errorf("%w: %s on line %d is not a mapping", ErrUnsupportedLayout, at.key.Value, at.key.Line)
	}

	if err != nil {
		return nil, err
	}

	return ed.apply(), nil
}

// position is where a path ends in a document: the deepest key of the path
// that exists, its value node, the mapping that holds the key, and the keys
// still missing below it.
type position struct {
	parent, key, node *yaml.Node
	rest              []string
}

// descend follows keys down from root as far as they exist. Its key is nil
// when even the first key is missing. A value with keys left over is where
// the rest is inserted; with none left, the whole path exists.
func descend(root *yaml.Node, keys []string) position {
	at := position{parent: root, key: nil, node: nil, rest: keys}
	mapping := root

	for i, k := range keys {
		key, value := mappingValue(mapping, k)
		if value == nil {
			return at
		}

		at = position{parent: mapping, key: key, node: value, rest: keys[i+1:]}

		if value.Kind != yaml.MappingNode {
			return at
		}

		mapping = value
	}

	return at
}

// isEmptyNull reports whether a value node is an empty null, as in "php:"
// with nothing after it.
func isEmptyNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null" && n.Value == ""
}

// replaceValue records the edit that writes value over the value node of
// key.
func (e *editor) replaceValue(key, node *yaml.Node, flow bool, value Scalar) error {
	switch {
	case value.kind == kindList && node.Kind == yaml.SequenceNode:
		return e.replaceSequence(key, node, value)
	case isEmptyNull(node):
		return e.afterColon(key, value)
	case node.Kind == yaml.ScalarNode && value.kind != kindList:
		text, err := value.format(node.Style)
		if err != nil {
			return err
		}

		return e.replaceScalarText(node, flow, text)
	default:
		return fmt.Errorf("%w: the value on line %d is not of the setting's type", ErrUnsupportedLayout, node.Line)
	}
}

// replaceScalarText records an edit that writes text, already formatted,
// over the scalar node.
func (e *editor) replaceScalarText(node *yaml.Node, flow bool, text string) error {
	if node.Kind != yaml.ScalarNode || node.Anchor != "" {
		return fmt.Errorf("%w: line %d is not a plain or quoted scalar", ErrUnsupportedLayout, node.Line)
	}

	start, err := e.offset(node.Line, node.Column)
	if err != nil {
		return err
	}

	end, err := e.scalarEnd(node, start, flow)
	if err != nil {
		return err
	}

	e.edits = append(e.edits, edit{start: start, end: end, text: text})

	return nil
}

// replaceSequence records the edit that writes a list over a sequence: a
// flow sequence on one line is replaced in place; a block sequence is
// replaced by a flow sequence after its key's colon, its item lines removed.
func (e *editor) replaceSequence(key, node *yaml.Node, value Scalar) error {
	text, err := value.format(0)
	if err != nil {
		return err
	}

	if node.Anchor != "" {
		return fmt.Errorf("%w: the list on line %d has an anchor", ErrUnsupportedLayout, node.Line)
	}

	if node.Style&yaml.FlowStyle != 0 {
		return e.replaceFlowSequence(node, text)
	}

	start, end, err := e.blockItems(node)
	if err != nil {
		return err
	}

	err = e.afterColonText(key, " "+text)
	if err != nil {
		return err
	}

	e.edits = append(e.edits, edit{start: start, end: end, text: ""})

	return nil
}

// blockItems gives the bytes of a block sequence's item lines, from the
// start of the first to the end of the last, refusing items longer than a
// line and lines between them that are not items.
func (e *editor) blockItems(node *yaml.Node) (int, int, error) {
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode || item.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			return 0, 0, fmt.Errorf("%w: the list on line %d holds more than one-line items",
				ErrUnsupportedLayout, node.Line)
		}
	}

	start, err := e.offset(node.Content[0].Line, 1)
	if err != nil {
		return 0, 0, err
	}

	lastStart, err := e.offset(node.Content[len(node.Content)-1].Line, 1)
	if err != nil {
		return 0, 0, err
	}

	end := e.lineEnd(lastStart)

	for line := range bytes.Lines(e.src[start:end]) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 && trimmed[0] != '-' {
			return 0, 0, fmt.Errorf("%w: the list on line %d has comments or other lines between its items",
				ErrUnsupportedLayout, node.Line)
		}
	}

	return start, end, nil
}

// replaceFlowSequence replaces a flow sequence that sits on one line.
func (e *editor) replaceFlowSequence(node *yaml.Node, text string) error {
	start, err := e.offset(node.Line, node.Column)
	if err != nil {
		return err
	}

	line := e.src[start:e.lineEnd(start)]

	// The first ] ends a list of plain names; anything trickier (a ] in a
	// quoted item, a nested list) fails the check of the whole edit.
	end := bytes.IndexByte(line, ']')
	if end < 0 {
		return fmt.Errorf("%w: the list on line %d must sit on one line", ErrUnsupportedLayout, node.Line)
	}

	e.edits = append(e.edits, edit{start: start, end: start + end + 1, text: text})

	return nil
}

// afterColon records the edit that writes value right after key's colon,
// for a key whose value is empty.
func (e *editor) afterColon(key *yaml.Node, value Scalar) error {
	text, err := value.format(0)
	if err != nil {
		return err
	}

	return e.afterColonText(key, " "+text)
}

// afterColonText records an insertion of text right after key's colon.
func (e *editor) afterColonText(key *yaml.Node, text string) error {
	if key.Kind != yaml.ScalarNode || key.Style != 0 {
		return fmt.Errorf("%w: the key on line %d must be plain", ErrUnsupportedLayout, key.Line)
	}

	start, err := e.offset(key.Line, key.Column)
	if err != nil {
		return err
	}

	at := start + len(key.Value)
	for at < len(e.src) && e.src[at] == ' ' {
		at++
	}

	if at >= len(e.src) || e.src[at] != ':' {
		return fmt.Errorf("%w: no colon after the key on line %d", ErrUnsupportedLayout, key.Line)
	}

	e.edits = append(e.edits, edit{start: at + 1, end: at + 1, text: text})

	return nil
}

// insertBlock records new lines for keys right after the line of key, whose
// value node is mapping (a block mapping, or an empty null): the first key
// becomes the mapping's first, at its children's column.
func (e *editor) insertBlock(key, mapping *yaml.Node, indent int, keys []string, value Scalar) error {
	column := key.Column - 1 + indent

	switch {
	case mapping.Kind == yaml.MappingNode && mapping.Style&yaml.FlowStyle != 0:
		return fmt.Errorf("%w: %s on line %d is a flow mapping", ErrUnsupportedLayout, key.Value, key.Line)
	case mapping.Kind == yaml.MappingNode && len(mapping.Content) > 0:
		column = mapping.Content[0].Column - 1
	}

	start, err := e.offset(key.Line, 1)
	if err != nil {
		return err
	}

	at := e.lineEnd(start)

	text, err := blockLines(column, indent, keys, value)
	if err != nil {
		return err
	}

	if at == len(e.src) && (at == 0 || e.src[at-1] != '\n') {
		text = "\n" + text
	}

	e.edits = append(e.edits, edit{start: at, end: at, text: text})

	return nil
}

// appendBlock appends keys and the value at the end of the source.
func appendBlock(src []byte, column, indent int, keys []string, value Scalar) ([]byte, error) {
	text, err := blockLines(column, indent, keys, value)
	if err != nil {
		return nil, err
	}

	var b bytes.Buffer

	b.Write(src)

	if len(src) > 0 && src[len(src)-1] != '\n' {
		b.WriteString("\n")
	}

	b.WriteString(text)

	return b.Bytes(), nil
}

// blockLines writes nested keys, one per line, the last holding the value;
// a Block's lines follow its key, indented one step deeper.
func blockLines(column, indent int, keys []string, value Scalar) (string, error) {
	var (
		text string
		err  error
	)

	if value.kind == kindBlock {
		text, err = blockHeader(value.text, indent)
	} else {
		text, err = value.format(0)
	}

	if err != nil {
		return "", err
	}

	var b strings.Builder

	for i, k := range keys {
		b.WriteString(strings.Repeat(" ", column+i*indent) + k + ":")

		if i == len(keys)-1 {
			b.WriteString(" " + text)
		}

		b.WriteString("\n")
	}

	if value.kind == kindBlock {
		b.WriteString(blockBody(value.text, column+len(keys)*indent))
	}

	return b.String(), nil
}

// verifySettings checks that out decodes to the same tree as src with only
// the settings changed, the guard against an edit landing in the wrong place.
func verifySettings(src, out []byte, settings []Setting) ([]byte, error) {
	var before, after Tree

	err := yaml.Unmarshal(src, &before)
	if err != nil {
		return nil, fmt.Errorf("parsing: %w", err)
	}

	err = yaml.Unmarshal(out, &after)
	if err != nil {
		return nil, fmt.Errorf("%w: the edit does not parse: %w", ErrUnsupportedLayout, err)
	}

	want := before
	for _, s := range settings {
		keys := strings.Split(s.Path, ".")
		if s.Value.kind == kindUnset {
			want = without(want, keys)

			continue
		}

		want = Merge(want, nested(keys, s.Value.Decoded()))
	}

	if !reflect.DeepEqual(want, after) {
		return nil, fmt.Errorf("%w: the edit changed more than the settings", ErrUnsupportedLayout)
	}

	return out, nil
}

// nested is a tree holding value at keys.
func nested(keys []string, value any) Tree {
	if len(keys) == 1 {
		return Tree{keys[0]: value}
	}

	return Tree{keys[0]: nested(keys[1:], value)}
}
