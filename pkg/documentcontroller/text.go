// Copyright 2026 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package documentcontroller

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

type place struct {
	line, column, end int
}

type text struct {
	path  string
	lines [][]rune
}

var lineBreak = regexp.MustCompile(`\r\n|\r|\n`)

func newText(path, content string) text {
	lines := lineBreak.Split(strings.TrimPrefix(content, "\uFEFF"), -1)
	split := text{path: path, lines: make([][]rune, len(lines))}

	for i, line := range lines {
		split.lines[i] = []rune(line)
	}

	return split
}

func (t text) finding(at place, rule documenttypes.Rule, field, message string) documenttypes.Finding {
	return documenttypes.Finding{
		Path: t.path, Line: at.line, Column: at.column, EndColumn: at.end,
		Rule: rule, Field: field, Message: message,
	}
}

func (t text) placeOf(node *yaml.Node) (place, bool) {
	isEmpty := node.Style&^yaml.TaggedStyle == 0 && node.Value == ""
	if node.Kind != yaml.ScalarNode || isEmpty || node.Line < 1 || node.Line > len(t.lines) {
		return place{}, false
	}

	number, start := t.startOfValue(node)

	length := writtenLength(t.lines[number-1][start:], node)
	if length == 0 {
		return place{}, false
	}

	return place{line: number, column: start + 1, end: start + 1 + length}, true
}

func (t text) startOfValue(node *yaml.Node) (number, start int) {
	number, start = node.Line, afterProperties(t.lines[node.Line-1], node.Column-1)

	for number < len(t.lines) && isBlankOrComment(t.lines[number-1][start:]) {
		start = afterProperties(t.lines[number], 0)
		number++
	}

	return number, start
}

func isBlankOrComment(rest []rune) bool {
	return len(rest) == 0 || rest[0] == '#'
}

func (t text) firstPlaceIn(node *yaml.Node) (place, bool) {
	if at, ok := t.placeOf(node); ok {
		return at, true
	}

	for _, inner := range node.Content {
		if at, ok := t.firstPlaceIn(inner); ok {
			return at, true
		}
	}

	return place{}, false
}

func afterProperties(line []rune, start int) int {
	start = afterBlanks(line, min(max(start, 0), len(line)))

	for start < len(line) && (line[start] == '&' || line[start] == '!') {
		for start < len(line) && !isBlank(line[start]) {
			start++
		}

		start = afterBlanks(line, start)
	}

	return start
}

func afterBlanks(line []rune, start int) int {
	for start < len(line) && isBlank(line[start]) {
		start++
	}

	return start
}

func isBlank(letter rune) bool {
	return letter == ' ' || letter == '\t'
}

func writtenLength(rest []rune, node *yaml.Node) int {
	switch {
	case node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return 0
	case node.Style&yaml.DoubleQuotedStyle != 0:
		for i := 1; i < len(rest); i++ {
			switch rest[i] {
			case '\\':
				i++
			case '"':
				return i + 1
			}
		}

		return 0
	case node.Style&yaml.SingleQuotedStyle != 0:
		for i := 1; i < len(rest); i++ {
			if rest[i] != '\'' {
				continue
			}

			if i+1 == len(rest) || rest[i+1] != '\'' {
				return i + 1
			}

			i++
		}

		return 0
	default:
		if !strings.HasPrefix(string(rest), node.Value) {
			return 0
		}

		return len([]rune(node.Value))
	}
}

var lineOfError = regexp.MustCompile(`^yaml: line (\d+): `)

func readYAML(path, content string) (text, []*yaml.Node, []documenttypes.Finding) {
	written := newText(path, content)
	if broken := written.oldLineBreaks(); broken != nil {
		return written, nil, broken
	}

	decoder := yaml.NewDecoder(bytes.NewBufferString(content))
	tree := &treeReader{text: written, sizes: map[*yaml.Node]int{}}

	var roots []*yaml.Node

	for {
		var document yaml.Node

		err := decoder.Decode(&document)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return written, nil, []documenttypes.Finding{written.syntaxFinding(err.Error(), lineOfTheMistake(content, err.Error()))}
		}

		if _, err := tree.read(&document); err != nil {
			return written, nil, []documenttypes.Finding{written.syntaxFinding(err.Error(), lineIn(err.Error()))}
		}

		if document.Kind == yaml.DocumentNode && len(document.Content) == 1 && scalarOf(document.Content[0]).Kind != documenttypes.Null {
			roots = append(roots, document.Content[0])
		}
	}

	if len(roots) == 0 {
		roots = []*yaml.Node{{Kind: yaml.MappingNode, Line: 1, Column: 1}}
	}

	return written, roots, nil
}

func (t text) syntaxFinding(message string, line int) documenttypes.Finding {
	return t.finding(place{line: line, column: 1, end: 1}, documenttypes.RuleSyntax, "", withLine(message, line))
}

func lineIn(message string) int {
	if found := lineOfError.FindStringSubmatch(message); found != nil {
		if number, err := strconv.Atoi(found[1]); err == nil {
			return number
		}
	}

	return 1
}

func withLine(message string, line int) string {
	return lineOfError.ReplaceAllString(message, fmt.Sprintf("yaml: line %d: ", line))
}

func lineOfTheMistake(content, message string) int {
	breaks := lineBreak.FindAllStringIndex(content, -1)
	isInTheFirst := func(lines int) bool {
		return lines > len(breaks) || withLine(firstMistake(content[:breaks[lines-1][1]]), 0) == withLine(message, 0)
	}

	start := lineIn(message)
	if start > 1 && isInTheFirst(start-1) && isInTheFirst(start) {
		start = 1
	}

	return start + sort.Search(len(breaks)+1-start, func(more int) bool { return isInTheFirst(start + more) })
}

func firstMistake(content string) string {
	for decoder := yaml.NewDecoder(strings.NewReader(content)); ; {
		switch err := decoder.Decode(new(yaml.Node)); {
		case errors.Is(err, io.EOF):
			return ""
		case err != nil:
			return err.Error()
		}
	}
}

func (t text) oldLineBreaks() []documenttypes.Finding {
	for i, line := range t.lines {
		for j, letter := range line {
			if letter == '\u0085' || letter == '\u2028' || letter == '\u2029' {
				message := fmt.Sprintf(`the character U+%04X is a line break in YAML 1.1 but not in YAML 1.2, remove it or write "\u%04X" in double quotes`, letter, letter)
				return []documenttypes.Finding{t.finding(place{line: i + 1, column: j + 1, end: j + 2}, documenttypes.RuleSyntax, "", message)}
			}
		}
	}

	return nil
}

const (
	mostCopiedValues = 100_000
	mostLevels       = 128
	sizeWhileReading = 0
)

type treeReader struct {
	text
	sizes  map[*yaml.Node]int
	copied int
	levels int
}

func (r *treeReader) read(node *yaml.Node) (int, error) {
	if size, started := r.sizes[node]; started {
		if size == sizeWhileReading {
			return 0, fmt.Errorf("yaml: line %d: anchor %q contains itself", node.Line, node.Anchor)
		}

		return size, nil
	}

	r.sizes[node] = sizeWhileReading

	size, err := r.readInside(node)
	r.sizes[node] = size

	return size, err
}

func (r *treeReader) readInside(node *yaml.Node) (int, error) {
	if node.Kind == yaml.AliasNode {
		return r.copy(node)
	}

	r.keepTagWithoutName(node)

	if node.Kind == yaml.MappingNode || node.Kind == yaml.SequenceNode {
		if r.levels == mostLevels {
			return 0, fmt.Errorf("yaml: line %d: objects and lists are nested too deeply, the maximum is %d levels", node.Line, mostLevels)
		}

		r.levels++
		defer func() { r.levels-- }()
	}

	size := 1

	for i, inner := range node.Content {
		if node.Kind == yaml.MappingNode && i%2 == 0 && hasNoText(inner) {
			return 0, fmt.Errorf("yaml: line %d: missing key before the colon", inner.Line)
		}

		below, err := r.read(inner)
		if err != nil {
			return 0, err
		}

		size += below
	}

	return size, nil
}

func (r *treeReader) copy(alias *yaml.Node) (int, error) {
	size, err := r.read(alias.Alias)
	if err != nil {
		return 0, err
	}

	r.copied += size
	if r.copied > mostCopiedValues {
		return 0, fmt.Errorf("yaml: line %d: the aliases in this file expand to more than %d values", alias.Line, mostCopiedValues)
	}

	return size, nil
}

func (r *treeReader) keepTagWithoutName(node *yaml.Node) {
	if node.Line < 1 || node.Line > len(r.lines) || node.Style&yaml.TaggedStyle != 0 {
		return
	}

	line := r.lines[node.Line-1]
	start := min(max(node.Column-1, 0), len(line))
	properties := strings.Fields(string(line[start:afterProperties(line, start)]))

	if slices.Contains(properties, "!") {
		node.Tag = "!"
		node.Style |= yaml.TaggedStyle
	}
}

func hasNoText(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Style == 0 && node.Value == ""
}

func followed(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode {
		node = node.Alias
	}

	return node
}

var (
	coreInteger = regexp.MustCompile(`^([-+]?[0-9]+|0o[0-7]+|0x[0-9a-fA-F]+)$`)
	coreNumber  = regexp.MustCompile(`^([-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?|[-+]?\.(inf|Inf|INF)|\.(nan|NaN|NAN))$`)
)

func scalarOf(node *yaml.Node) documenttypes.Scalar {
	scalar := documenttypes.Scalar{Kind: documenttypes.String, Text: node.Value}

	switch {
	case node.Kind != yaml.ScalarNode:
		scalar.Kind = ""
	case node.Style&yaml.TaggedStyle != 0:
		if kind, known := kindsOfTags[node.Tag]; known && tagFits(kind, node) {
			scalar.Kind = documenttypes.ScalarKind(kind)
		}
	case node.Style == 0:
		scalar.Kind = plainKind(node.Value)
	}

	return scalar
}

var kindsOfTags = map[string]string{
	"!!null": "null", "!!bool": "boolean", "!!int": "integer", "!!float": "number", "!!str": "string",
	"!!map": "object", "!!seq": "array",
}

func tagFits(kind string, node *yaml.Node) bool {
	if node.Kind != yaml.ScalarNode || kind == "object" || kind == "array" {
		return node.Kind == yaml.MappingNode && kind == "object" || node.Kind == yaml.SequenceNode && kind == "array"
	}

	plain := string(plainKind(node.Value))

	return kind == "string" || kind == plain || kind == "number" && plain == "integer"
}

func plainKind(value string) documenttypes.ScalarKind {
	switch value {
	case "", "~", "null", "Null", "NULL":
		return documenttypes.Null
	case "true", "True", "TRUE", "false", "False", "FALSE":
		return documenttypes.Boolean
	}

	switch {
	case coreInteger.MatchString(value):
		return documenttypes.Integer
	case coreNumber.MatchString(value):
		return documenttypes.Number
	default:
		return documenttypes.String
	}
}
