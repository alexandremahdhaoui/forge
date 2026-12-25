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
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func (c *checker) checkForms(node *yaml.Node, at position) {
	if message := cmp.Or(c.wrongTagMessage(node), oldMeaningMessage(node), c.noJSONNumberMessage(node)); message != "" {
		c.reportForm(node, at, documenttypes.RuleWrongType, message)
	}

	switch node.Kind {
	case yaml.SequenceNode:
		for i, entry := range node.Content {
			c.checkForms(entry, position{keyAbove: at.keyAbove, field: fmt.Sprintf("%s[%d]", at.field, i)})
		}
	case yaml.MappingNode:
		present := map[string]bool{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			c.checkEntryForms(node.Content[i], node.Content[i+1], present, at)
		}
	}
}

func (c *checker) checkEntryForms(key, value *yaml.Node, present map[string]bool, at position) {
	above := position{keyAbove: at.keyAbove, field: at.field}

	if message := c.wrongTagMessage(key); message != "" {
		c.reportForm(key, above, documenttypes.RuleWrongType, message)
	}

	key = followed(key)
	if key.Kind != yaml.ScalarNode {
		c.reportForm(key, above, documenttypes.RuleWrongType, c.wrongTypeMessage(key, "string"))
		return
	}

	inner := position{keyAbove: c.markOf(key, at), hasKey: true, field: joined(at.field, key.Value)}

	if present[key.Value] {
		c.reportForm(key, inner, documenttypes.RuleDuplicateKey, duplicateKeyMessage(key.Value))
	}

	present[key.Value] = true

	if key.Style == 0 && key.Value == "<<" {
		c.reportForm(key, inner, documenttypes.RuleUnknownKey, mergeKeyMessage)
		return
	}

	c.checkForms(value, inner)
}

func (c *checker) reportForm(node *yaml.Node, at position, rule documenttypes.Rule, message string) {
	mark := c.markOf(node, at)

	if !slices.ContainsFunc(c.answers.findings, func(known documenttypes.Finding) bool {
		return known.Path == c.path && known.Line == mark.line && known.Column == mark.column
	}) {
		c.report(mark, rule, at.field, message)
	}
}

func (c *checker) noJSONNumberMessage(node *yaml.Node) string {
	if !c.forJSON || node.Kind != yaml.ScalarNode || scalarOf(node).Kind != documenttypes.Number {
		return ""
	}

	if number := nearestFloat(node.Value); !math.IsInf(number, 0) && !math.IsNaN(number) {
		return ""
	}

	return fmt.Sprintf("%s does not fit into JSON, write a smaller number or add quotes", node.Value)
}

func oldMeaningMessage(scalar *yaml.Node) string {
	if scalar.Kind != yaml.ScalarNode || scalar.Style != 0 {
		return ""
	}

	old, differs := readByYAML11(scalar.Value)
	if !differs {
		return ""
	}

	now := "a string"
	if plainKind(scalar.Value) == documenttypes.Integer {
		now = decimal(scalar.Value)
	}

	return fmt.Sprintf(`ambiguous value %s, it means %s in YAML 1.1 but %s in YAML 1.2, write %s or "%s"`, scalar.Value, old, now, old, scalar.Value)
}

func (t text) wrongTagMessage(node *yaml.Node) string {
	if node.Style&yaml.TaggedStyle == 0 {
		return ""
	}

	kind, known := kindsOfTags[node.Tag]

	switch {
	case !known:
		return "unsupported tag " + allowlist.TextWithoutLogin(node.Tag, "")
	case tagFits(kind, node):
		return ""
	case kind == "null":
		return "expected no value after !!null but found " + t.found(node, hasQuotes(node))
	default:
		return t.expectedMessage(node, kind, hasQuotes(node))
	}
}

var (
	booleansOfYAML11 = map[string]string{
		"y": "true", "Y": "true", "yes": "true", "Yes": "true", "YES": "true", "on": "true", "On": "true", "ON": "true",
		"n": "false", "N": "false", "no": "false", "No": "false", "NO": "false", "off": "false", "Off": "false", "OFF": "false",
	}
	startOfNumber = regexp.MustCompile(`^[-+]?[.0-9]`)
)

func readByYAML11(value string) (string, bool) {
	if old, ok := booleansOfYAML11[value]; ok {
		return old, true
	}

	if !startOfNumber.MatchString(value) {
		return "", false
	}

	digits := strings.ReplaceAll(value, "_", "")

	if whole, err := strconv.ParseInt(digits, 0, 64); err == nil {
		old := strconv.FormatInt(whole, 10)
		return old, plainKind(value) != documenttypes.Integer || decimal(value) != old
	}

	return digits, digits != value && plainKind(digits) == documenttypes.Number
}
