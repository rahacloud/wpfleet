package values

import (
	"bytes"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// maxIndentIndicator is the largest indentation indicator a YAML block
// scalar header takes.
const maxIndentIndicator = 9

// Block is text of several lines, written as a YAML literal block (|) so
// that a person reads it in the site file as it is. The empty text is
// written as "".
func Block(text string) Scalar {
	if text == "" {
		return Text("")
	}

	return Scalar{kind: kindBlock, text: text, num: 0, flag: false, list: nil}
}

// Unset removes the setting's key from the site file with the full-line
// comments directly above it, and a mapping the removal leaves empty, so the release takes the value from the files
// before it or the chart's defaults. A key that is not there is left
// alone.
func Unset() Scalar {
	return Scalar{kind: kindUnset, text: "", num: 0, flag: false, list: nil}
}

// blockHeader is the header of a literal block holding text whose lines are
// indented by indent more than its key: | with an indentation indicator
// when the first line starts with a space or a tab, which would otherwise
// be read as indentation or refused as it, and - when the text does not end in a line break. Text that
// ends in a blank line is refused: a keeping block (|+) would swallow the
// blank lines after it in the file.
func blockHeader(text string, indent int) (string, error) {
	header := "|"

	if strings.HasPrefix(text, " ") || strings.HasPrefix(text, "\t") {
		if indent > maxIndentIndicator {
			return "", fmt.Errorf("%w: an indentation of %d is too deep for a block", ErrUnsupportedLayout, indent)
		}

		header += strconv.Itoa(indent)
	}

	switch {
	case strings.HasSuffix(text, "\n\n"):
		return "", fmt.Errorf("%w: a block cannot end in a blank line", ErrUnsupportedLayout)
	case !strings.HasSuffix(text, "\n"):
		header += "-"
	}

	return header, nil
}

// blockBody writes the lines of text indented by column, each ending in a
// line break; an empty line stays empty.
func blockBody(text string, column int) string {
	var b strings.Builder

	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		if line != "" {
			b.WriteString(strings.Repeat(" ", column) + line)
		}

		b.WriteString("\n")
	}

	return b.String()
}

// replaceWithBlock records the edits that write a block over the value node
// of key: the header after the colon, or over the old value on the key's
// line, and the body in place of the old block's lines below it. Whatever
// follows the old value on the key's line, such as a comment, stays after
// the header.
func (e *editor) replaceWithBlock(key, node *yaml.Node, flow bool, indent int, value Scalar) error {
	if flow {
		return fmt.Errorf("%w: a block cannot sit in the flow mapping on line %d", ErrUnsupportedLayout, key.Line)
	}

	header, err := blockHeader(value.text, indent)
	if err != nil {
		return err
	}

	keyStart, err := e.offset(key.Line, 1)
	if err != nil {
		return err
	}

	lineEnd := e.lineEnd(keyStart)

	bodyEnd, err := e.writeBlockHeader(key, node, lineEnd, header)
	if err != nil {
		return err
	}

	body := blockBody(value.text, key.Column-1+indent)
	if lineEnd == len(e.src) && (lineEnd == 0 || e.src[lineEnd-1] != '\n') {
		body = "\n" + body
	}

	e.edits = append(e.edits, edit{start: lineEnd, end: bodyEnd, text: body})

	return nil
}

// writeBlockHeader records the edit that writes header as the value of key,
// whose line ends at lineEnd, and returns where the old value's lines below
// the key end: lineEnd, unless the old value is a block.
func (e *editor) writeBlockHeader(key, node *yaml.Node, lineEnd int, header string) (int, error) {
	switch {
	case isEmptyNull(node):
		return lineEnd, e.afterColonText(key, " "+header)
	case node.Kind == yaml.ScalarNode && node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return e.subtreeEnd(lineEnd, key.Column-1), e.replaceBlockHeader(node, header)
	default:
		return lineEnd, e.replaceScalarText(node, false, header)
	}
}

// replaceBlockHeader records the edit that writes header over the header of
// the block scalar node: its | or >, and the indicators after it.
func (e *editor) replaceBlockHeader(node *yaml.Node, header string) error {
	if node.Anchor != "" || node.Tag != "!!str" {
		return fmt.Errorf("%w: the block on line %d has an anchor or a tag", ErrUnsupportedLayout, node.Line)
	}

	start, err := e.offset(node.Line, node.Column)
	if err != nil {
		return err
	}

	end := start + 1
	for end < len(e.src) && strings.IndexByte("0123456789+-", e.src[end]) >= 0 {
		end++
	}

	e.edits = append(e.edits, edit{start: start, end: end, text: header})

	return nil
}

// subtreeEnd is the end of the last line, from the one at from, that is
// indented deeper than column: the lines of a value below its key. Blank
// lines after the value stay outside it.
func (e *editor) subtreeEnd(from, column int) int {
	end := from

	for at := from; at < len(e.src); {
		next := e.lineEnd(at)
		line := e.src[at:next]

		trimmed := bytes.TrimLeft(line, " ")
		if len(bytes.TrimSpace(trimmed)) > 0 {
			if len(line)-len(trimmed) <= column {
				break
			}

			end = next
		}

		at = next
	}

	return end
}

// unset removes the key at keys from src, and each mapping above it the
// removal leaves empty; src unchanged when the key is not there.
func unset(src []byte, keys []string) ([]byte, error) {
	root, ok, err := parseRoot(src)
	if err != nil || !ok {
		return src, err
	}

	chain := mappings(root, keys)
	if chain == nil {
		return src, nil
	}

	// Remove the highest mapping that holds nothing but the path: one key
	// and its value.
	at := len(keys) - 1
	for at > 0 && len(chain[at].Content) == 2 {
		at--
	}

	if chain[at].Style&yaml.FlowStyle != 0 {
		return nil, fmt.Errorf("%w: %s is in a flow mapping", ErrUnsupportedLayout, keys[at])
	}

	key, _ := mappingValue(chain[at], keys[at])
	ed := newEditor(src)

	start, err := ed.offset(key.Line, 1)
	if err != nil {
		return nil, err
	}

	if len(bytes.TrimLeft(ed.src[start:start+key.Column-1], " ")) > 0 {
		return nil, fmt.Errorf("%w: the key on line %d does not start its line", ErrUnsupportedLayout, key.Line)
	}

	end := ed.subtreeEnd(ed.lineEnd(start), key.Column-1)
	start = ed.commentsAbove(start, key.Column-1)
	start = ed.blankAbove(start, end)
	ed.edits = append(ed.edits, edit{start: start, end: end, text: ""})

	return ed.apply(), nil
}

// prevLine is the start of the line before the one that starts at start;
// -1 at the first line.
func (e *editor) prevLine(start int) int {
	if start == 0 {
		return -1
	}

	return bytes.LastIndexByte(e.src[:start-1], '\n') + 1
}

// commentsAbove is the start of the full-line comments directly above the
// line at start that sit at column, which say something about its key and
// go with it; start when there are none.
func (e *editor) commentsAbove(start, column int) int {
	for prev := e.prevLine(start); prev >= 0; prev = e.prevLine(start) {
		line := e.src[prev:start]

		trimmed := bytes.TrimLeft(line, " ")
		if len(line)-len(trimmed) != column || !bytes.HasPrefix(trimmed, []byte("#")) {
			break
		}

		start = prev
	}

	return start
}

// blankAbove is the start of the blank lines directly above the line at
// start when what follows end is a blank line or the end of the file, so a
// removal between two blank lines does not leave two in a row, or one at the
// end; start otherwise.
func (e *editor) blankAbove(start, end int) int {
	if end < len(e.src) && !isBlank(e.src[end:e.lineEnd(end)]) {
		return start
	}

	for prev := e.prevLine(start); prev >= 0 && isBlank(e.src[prev:start]); prev = e.prevLine(start) {
		start = prev
	}

	return start
}

// isBlank reports whether a line holds only white space.
func isBlank(line []byte) bool {
	return len(bytes.TrimSpace(line)) == 0
}

// mappings are the mappings that hold each key of keys, from root down; nil
// when the path is not there.
func mappings(root *yaml.Node, keys []string) []*yaml.Node {
	chain := make([]*yaml.Node, 0, len(keys))
	mapping := root

	for i, k := range keys {
		_, value := mappingValue(mapping, k)
		if value == nil || (i < len(keys)-1 && value.Kind != yaml.MappingNode) {
			return nil
		}

		chain = append(chain, mapping)
		mapping = value
	}

	return chain
}

// without is tree with the value at keys removed, and each mapping above it
// that is left empty, as unset leaves the file.
func without(tree Tree, keys []string) Tree {
	out := maps.Clone(tree)

	if len(keys) == 1 {
		delete(out, keys[0])

		return out
	}

	sub, ok := out[keys[0]].(Tree)
	if !ok {
		return out
	}

	sub = without(sub, keys[1:])
	if len(sub) == 0 {
		delete(out, keys[0])
	} else {
		out[keys[0]] = sub
	}

	return out
}
