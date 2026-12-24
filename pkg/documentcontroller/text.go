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
	"math"
	"math/big"
	"regexp"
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

func newText(path, content string) text {
	lines := strings.Split(content, "\n")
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
	if node.Kind != yaml.ScalarNode || node.Line < 1 || node.Line > len(t.lines) {
		return place{}, false
	}

	line := t.lines[node.Line-1]
	start := afterProperties(line, node.Column-1)

	length := writtenLength(line[start:], node)
	if length == 0 {
		return place{}, false
	}

	return place{line: node.Line, column: start + 1, end: start + 1 + length}, true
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
	start = min(max(start, 0), len(line))

	for start < len(line) && (line[start] == '&' || line[start] == '!') {
		for start < len(line) && line[start] != ' ' && line[start] != '\t' {
			start++
		}

		for start < len(line) && (line[start] == ' ' || line[start] == '\t') {
			start++
		}
	}

	return start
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

var lineOfError = regexp.MustCompile(`line (\d+)`)

func readYAML(path, content string) (text, []*yaml.Node, []documenttypes.Finding) {
	written := newText(path, content)
	decoder := yaml.NewDecoder(bytes.NewBufferString(content))

	var roots []*yaml.Node

	for {
		var document yaml.Node

		err := decoder.Decode(&document)
		if errors.Is(err, io.EOF) {
			break
		}

		if err == nil {
			err = refuseAnchorInsideItself(&document, map[*yaml.Node]bool{})
		}

		if err != nil {
			return written, nil, []documenttypes.Finding{written.syntaxFinding(err)}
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

func (t text) syntaxFinding(err error) documenttypes.Finding {
	line := 1

	if found := lineOfError.FindStringSubmatch(err.Error()); found != nil {
		if number, convErr := strconv.Atoi(found[1]); convErr == nil {
			line = number
		}
	}

	return t.finding(place{line: line, column: 1, end: 1}, documenttypes.RuleSyntax, "", err.Error())
}

func refuseAnchorInsideItself(node *yaml.Node, finished map[*yaml.Node]bool) error {
	if done, started := finished[node]; started {
		if done {
			return nil
		}

		return fmt.Errorf("yaml: line %d: anchor %q contains itself", node.Line, node.Anchor)
	}

	finished[node] = false

	inner := node.Content
	if node.Alias != nil {
		inner = []*yaml.Node{node.Alias}
	}

	for _, next := range inner {
		if err := refuseAnchorInsideItself(next, finished); err != nil {
			return err
		}
	}

	finished[node] = true

	return nil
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
		if kind := taggedKind(node.ShortTag()); tagFits(kind, node.Value) {
			scalar.Kind = kind
		}
	case node.Style == 0 || node.Style == yaml.FlowStyle:
		scalar.Kind = plainKind(node.Value)
	}

	return scalar
}

func taggedKind(tag string) documenttypes.ScalarKind {
	switch tag {
	case "!!null":
		return documenttypes.Null
	case "!!bool":
		return documenttypes.Boolean
	case "!!int":
		return documenttypes.Integer
	case "!!float":
		return documenttypes.Number
	default:
		return documenttypes.String
	}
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

func compareNumbers(left, right string) (int, bool) {
	a, aok := numberOf(left)
	b, bok := numberOf(right)

	if !aok || !bok {
		return 0, false
	}

	return a.Cmp(b), true
}

func numberOf(written string) (*big.Float, bool) {
	lower := strings.ToLower(written)
	if strings.HasSuffix(lower, ".inf") {
		return big.NewFloat(math.Inf(1 - 2*strings.Count(lower, "-"))), true
	}

	number, _, err := big.ParseFloat(lower, 0, 256, big.ToNearestEven)

	return number, err == nil
}
